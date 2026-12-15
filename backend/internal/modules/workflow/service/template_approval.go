package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

func platformLogicTemplateSnapshot(t *types.PlatformLogicTemplate) map[string]any {
	return map[string]any{
		"logicKey":       t.LogicKey,
		"variantKey":     t.VariantKey,
		"name":           t.Name,
		"description":    t.Description,
		"tags":           t.Tags,
		"representation": t.Representation,
		"tableContent":   t.TableContent,
		"graphData":      t.GraphData,
		"inputSchema":    t.InputSchema,
		"outputSchema":   t.OutputSchema,
	}
}

// revisionBelongs refuses a revision of another template as not found: the
// path names a revision this template does not have.
func revisionBelongs(rev *coderevision.Revision, resourceType, id, revisionID string) error {
	if rev.ResourceType != resourceType || rev.ResourceID != id {
		return apperr.NotFoundMsg(fmt.Sprintf("revision %s not found for template %s", revisionID, id))
	}
	return nil
}

// withRevisionAccess runs fn in a span. writeResource names the platform
// template type being changed ("" for reads); writes need that type's
// platform grant.
func withRevisionAccess[T any](ts *TemplateService, ctx context.Context, spanName, writeResource string, fn func(context.Context) (T, error)) (T, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.TemplateService."+spanName)
	defer span.End()
	if writeResource != "" {
		if err := checkPlatformTemplateWrite(ctx, writeResource); err != nil {
			var zero T
			return zero, err
		}
	}
	return fn(ctx)
}

func submitPlatformTemplate[T any](
	ts *TemplateService,
	ctx context.Context,
	spanName, resourceType, id, summary, defaultSummary string,
	get func(context.Context, string) (T, error),
	snapshot func(T) map[string]any,
) (*coderevision.Revision, error) {
	return withRevisionAccess(ts, ctx, spanName, resourceType, func(ctx context.Context) (*coderevision.Revision, error) {
		item, err := get(ctx, id)
		if err != nil {
			return nil, err
		}
		if summary == "" {
			summary = defaultSummary
		}
		return ts.revs.SubmitForApproval(ctx, resourceType, id, snapshot(item), summary)
	})
}

func actOnTemplateRevision(
	ts *TemplateService,
	ctx context.Context,
	spanName, resourceType, id, revisionID string,
	act func(context.Context) (*coderevision.Revision, error),
) (*coderevision.Revision, error) {
	return withRevisionAccess(ts, ctx, spanName, resourceType, func(ctx context.Context) (*coderevision.Revision, error) {
		rev, err := ts.revs.Get(ctx, revisionID)
		if err != nil {
			return nil, err
		}
		if err := revisionBelongs(rev, resourceType, id, revisionID); err != nil {
			return nil, err
		}
		return act(ctx)
	})
}

func approveTemplateRevision[T any](
	ts *TemplateService,
	ctx context.Context,
	spanName, resourceType, id, revisionID string,
	get func(context.Context, string) (T, error),
	apply func(T, json.RawMessage) error,
	publish func(T),
	upsert func(context.Context, T) error,
) (T, error) {
	return withRevisionAccess(ts, ctx, spanName, resourceType, func(ctx context.Context) (T, error) {
		var zero T
		rev, err := ts.revs.Get(ctx, revisionID)
		if err != nil {
			return zero, err
		}
		if err := revisionBelongs(rev, resourceType, id, revisionID); err != nil {
			return zero, err
		}
		var item T
		if err := ts.revs.RunInTx(ctx, func(txCtx context.Context) error {
			approved, err := ts.revs.Approve(txCtx, revisionID)
			if err != nil {
				return err
			}
			item, err = get(txCtx, id)
			if err != nil {
				return err
			}
			if err := apply(item, approved.Content); err != nil {
				return err
			}
			publish(item)
			return upsert(txCtx, item)
		}); err != nil {
			return zero, err
		}
		return item, nil
	})
}

func applyNonEmpty(dst *string, src string) {
	if src != "" {
		*dst = src
	}
}

// applyPresent writes a field the source carried, so an empty value clears
// dst; a field the source left out (nil) keeps it.
func applyPresent(dst *string, src *string) {
	if src != nil {
		*dst = *src
	}
}

func applyNonEmptyTags(dst *[]string, src []string) {
	if len(src) > 0 {
		*dst = src
	}
}

func applyNonEmptyRaw(dst *json.RawMessage, src json.RawMessage) {
	if len(src) > 0 {
		*dst = src
	}
}

func publishedStatus(status string) string {
	if status == "" {
		return "published"
	}
	return status
}

func bumpTemplateRevision(version *int, updatedAt *time.Time) {
	*version++
	*updatedAt = time.Now()
}

func platformWorkflowTemplateSnapshot(t *types.PlatformWorkflowTemplate) map[string]any {
	return map[string]any{
		"templateKey": t.TemplateKey,
		"name":        t.Name,
		"description": t.Description,
		"icon":        t.Icon,
		"tags":        t.Tags,
		"trigger":     t.Trigger,
		"category":    t.Category,
		"data":        t.Data,
	}
}

func applyPlatformLogicTemplateSnapshot(t *types.PlatformLogicTemplate, raw json.RawMessage) error {
	var snap struct {
		LogicKey       string          `json:"logicKey"`
		VariantKey     string          `json:"variantKey"`
		Name           string          `json:"name"`
		Description    string          `json:"description"`
		Tags           []string        `json:"tags"`
		Representation string          `json:"representation"`
		TableContent   json.RawMessage `json:"tableContent"`
		GraphData      json.RawMessage `json:"graphData"`
		InputSchema    json.RawMessage `json:"inputSchema"`
		OutputSchema   json.RawMessage `json:"outputSchema"`
	}
	if err := json.Unmarshal(raw, &snap); err != nil {
		return err
	}
	applyNonEmpty(&t.Name, snap.Name)
	applyNonEmpty(&t.Description, snap.Description)
	applyNonEmptyTags(&t.Tags, snap.Tags)
	applyNonEmpty(&t.Representation, snap.Representation)
	applyNonEmptyRaw(&t.TableContent, snap.TableContent)
	applyNonEmptyRaw(&t.GraphData, snap.GraphData)
	applyNonEmptyRaw(&t.InputSchema, snap.InputSchema)
	applyNonEmptyRaw(&t.OutputSchema, snap.OutputSchema)
	return nil
}

func applyPlatformWorkflowTemplateSnapshot(t *types.PlatformWorkflowTemplate, raw json.RawMessage) error {
	// A snapshot records the description and the trigger also when the
	// template has none, and that is what was approved: the row's own value
	// may be a later edit nobody approved yet.
	var snap struct {
		Name        string          `json:"name"`
		Description *string         `json:"description"`
		Icon        string          `json:"icon"`
		Tags        []string        `json:"tags"`
		Trigger     *string         `json:"trigger"`
		Category    string          `json:"category"`
		Data        json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &snap); err != nil {
		return err
	}
	applyNonEmpty(&t.Name, snap.Name)
	applyPresent(&t.Description, snap.Description)
	applyNonEmpty(&t.Icon, snap.Icon)
	applyNonEmptyTags(&t.Tags, snap.Tags)
	applyPresent(&t.Trigger, snap.Trigger)
	applyNonEmpty(&t.Category, snap.Category)
	applyNonEmptyRaw(&t.Data, snap.Data)
	return nil
}

// ApplyPublishedLogicTemplateContent overlays revision content onto a template (runtime resolution).
func (ts *TemplateService) ApplyPublishedLogicTemplateContent(t *types.PlatformLogicTemplate, raw json.RawMessage) error {
	return applyPlatformLogicTemplateSnapshot(t, raw)
}

// ApplyPublishedWorkflowTemplateContent overlays revision content onto a template (runtime resolution).
func (ts *TemplateService) ApplyPublishedWorkflowTemplateContent(t *types.PlatformWorkflowTemplate, raw json.RawMessage) error {
	return applyPlatformWorkflowTemplateSnapshot(t, raw)
}

// SubmitPlatformLogicTemplate submits the current template draft for approval.
func (ts *TemplateService) SubmitPlatformLogicTemplate(ctx context.Context, id, summary string) (*coderevision.Revision, error) {
	return submitPlatformTemplate(ts, ctx, "SubmitPlatformLogicTemplate", coderevision.ResourcePlatformLogicTemplate, id, summary, "Submit platform logic template for approval", func(ctx context.Context, id string) (*types.PlatformLogicTemplate, error) {
		return ts.repo.GetPlatformLogicTemplate(ctx, id)
	}, platformLogicTemplateSnapshot)
}

// ApprovePlatformLogicTemplateRevision approves and applies a pending platform logic template revision.
// Both the approval status write (revs.Approve) and the template content write
// (repo.UpdatePlatformLogicTemplate) execute inside a single transaction so that
// a crash between the two cannot leave the revision marked approved while the
// template row still holds stale content.
func (ts *TemplateService) ApprovePlatformLogicTemplateRevision(ctx context.Context, id, revisionID string) (*types.PlatformLogicTemplate, error) {
	return approveTemplateRevision(ts, ctx, "ApprovePlatformLogicTemplateRevision", coderevision.ResourcePlatformLogicTemplate, id, revisionID, func(ctx context.Context, id string) (*types.PlatformLogicTemplate, error) {
		return ts.repo.GetPlatformLogicTemplate(ctx, id)
	}, applyPlatformLogicTemplateSnapshot, func(t *types.PlatformLogicTemplate) {
		t.Status = "published"
		t.Version++
	}, func(ctx context.Context, t *types.PlatformLogicTemplate) error {
		return ts.repo.UpdatePlatformLogicTemplate(ctx, t)
	})
}

// RejectPlatformLogicTemplateRevision rejects a pending revision for the given platform logic template.
func (ts *TemplateService) RejectPlatformLogicTemplateRevision(ctx context.Context, id, revisionID, reason string) (*coderevision.Revision, error) {
	return actOnTemplateRevision(ts, ctx, "RejectPlatformLogicTemplateRevision", coderevision.ResourcePlatformLogicTemplate, id, revisionID, func(ctx context.Context) (*coderevision.Revision, error) {
		return ts.revs.Reject(ctx, revisionID, reason)
	})
}

// ListPlatformLogicTemplateRevisions lists revisions for the given platform logic template.
func (ts *TemplateService) ListPlatformLogicTemplateRevisions(ctx context.Context, id string) ([]coderevision.Revision, error) {
	return withRevisionAccess(ts, ctx, "ListPlatformLogicTemplateRevisions", "", func(ctx context.Context) ([]coderevision.Revision, error) {
		return ts.revs.List(ctx, coderevision.ResourcePlatformLogicTemplate, id, 50)
	})
}

// RequestPlatformLogicTemplateLiveRestore requests a live restore of a specific revision for the given platform logic template.
func (ts *TemplateService) RequestPlatformLogicTemplateLiveRestore(ctx context.Context, id, revisionID, summary string) (*coderevision.Revision, error) {
	return actOnTemplateRevision(ts, ctx, "RequestPlatformLogicTemplateLiveRestore", coderevision.ResourcePlatformLogicTemplate, id, revisionID, func(ctx context.Context) (*coderevision.Revision, error) {
		return ts.revs.RequestLiveRestore(ctx, revisionID, summary)
	})
}

func (ts *TemplateService) SubmitPlatformWorkflowTemplate(ctx context.Context, id, summary string) (*coderevision.Revision, error) {
	return submitPlatformTemplate(ts, ctx, "SubmitPlatformWorkflowTemplate", coderevision.ResourcePlatformWorkflowTemplate, id, summary, "Submit platform workflow template for approval", func(ctx context.Context, id string) (*types.PlatformWorkflowTemplate, error) {
		return ts.repo.GetPlatformWorkflowTemplate(ctx, id)
	}, platformWorkflowTemplateSnapshot)
}

// ApprovePlatformWorkflowTemplateRevision approves and applies a pending platform workflow template revision.
// Both the approval status write (revs.Approve) and the template content write
// (repo.UpsertPlatformWorkflowTemplate) execute inside a single transaction so that
// a crash between the two cannot leave the revision marked approved while the
// template row still holds stale content.
func (ts *TemplateService) ApprovePlatformWorkflowTemplateRevision(ctx context.Context, id, revisionID string) (*types.PlatformWorkflowTemplate, error) {
	return approveTemplateRevision(ts, ctx, "ApprovePlatformWorkflowTemplateRevision", coderevision.ResourcePlatformWorkflowTemplate, id, revisionID, func(ctx context.Context, id string) (*types.PlatformWorkflowTemplate, error) {
		return ts.repo.GetPlatformWorkflowTemplate(ctx, id)
	}, applyPlatformWorkflowTemplateSnapshot, func(t *types.PlatformWorkflowTemplate) {
		t.Status = "published"
		t.Version++
	}, func(ctx context.Context, t *types.PlatformWorkflowTemplate) error {
		return ts.repo.UpsertPlatformWorkflowTemplate(ctx, t)
	})
}

// RejectPlatformWorkflowTemplateRevision rejects a pending revision for the given platform workflow template.
func (ts *TemplateService) RejectPlatformWorkflowTemplateRevision(ctx context.Context, id, revisionID, reason string) (*coderevision.Revision, error) {
	return actOnTemplateRevision(ts, ctx, "RejectPlatformWorkflowTemplateRevision", coderevision.ResourcePlatformWorkflowTemplate, id, revisionID, func(ctx context.Context) (*coderevision.Revision, error) {
		return ts.revs.Reject(ctx, revisionID, reason)
	})
}

// ListPlatformWorkflowTemplateRevisions lists revisions for the given platform workflow template.
func (ts *TemplateService) ListPlatformWorkflowTemplateRevisions(ctx context.Context, id string) ([]coderevision.Revision, error) {
	return withRevisionAccess(ts, ctx, "ListPlatformWorkflowTemplateRevisions", "", func(ctx context.Context) ([]coderevision.Revision, error) {
		return ts.revs.List(ctx, coderevision.ResourcePlatformWorkflowTemplate, id, 50)
	})
}

// RequestPlatformWorkflowTemplateLiveRestore requests a live restore of a specific revision for the given platform workflow template.
func (ts *TemplateService) RequestPlatformWorkflowTemplateLiveRestore(ctx context.Context, id, revisionID, summary string) (*coderevision.Revision, error) {
	return actOnTemplateRevision(ts, ctx, "RequestPlatformWorkflowTemplateLiveRestore", coderevision.ResourcePlatformWorkflowTemplate, id, revisionID, func(ctx context.Context) (*coderevision.Revision, error) {
		return ts.revs.RequestLiveRestore(ctx, revisionID, summary)
	})
}
