package logic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/rulecache"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// revisionListLimit bounds the revision history and pending lists.
const revisionListLimit = 50

// PublishResult is the outcome of a publish or an approval: the draft bundle
// with its publication state, and the revision that was created or published.
type PublishResult struct {
	Bundle   *workflowbundle.Bundle `json:"bundle"`
	Revision *coderevision.Revision `json:"revision,omitempty"`
}

// SubmitForApproval validates the company draft and stores it as a pending
// revision. Production is unaffected: it keeps executing the published
// revision until this one is approved.
func (s *Service) SubmitForApproval(ctx context.Context, logicKey, changeSummary string) (*coderevision.Revision, error) {
	if s.hooks.CatalogEntryByKey(logicKey) == nil {
		return nil, s.hooks.ErrNotFound()
	}
	if err := s.hooks.EnsureCompanyOverride(ctx, logicKey); err != nil {
		return nil, err
	}
	bundle, err := s.hooks.DraftBundle(ctx, logicKey)
	if err != nil {
		return nil, err
	}
	if err := s.hooks.ValidateForPublish(ctx, logicKey, bundle); err != nil {
		return nil, err
	}
	if changeSummary == "" {
		changeSummary = "Submit logic bundle for approval"
	}
	return s.hooks.Revisions.SubmitForApproval(ctx, coderevision.ResourceLogic, logicKey, workflowbundle.Snapshot(bundle), changeSummary)
}

// Publish submits the company draft as a revision. With the tenant's approval
// gate on the revision waits for a reviewer; without it the submitter
// publishes it at once.
func (s *Service) Publish(ctx context.Context, logicKey, changeSummary string) (*PublishResult, error) {
	rev, err := s.SubmitForApproval(ctx, logicKey, changeSummary)
	if err != nil {
		return nil, err
	}
	if s.hooks.ApprovalGateEnabled(ctx) {
		return s.publishResult(ctx, logicKey, rev)
	}

	published, err := s.publishRevision(ctx, rev, s.hooks.Revisions.PublishOwn)
	if err != nil {
		// Nobody approves revisions without the gate, so a revision left
		// pending would block every later publish of this rule.
		s.withdrawUnpublished(ctx, logicKey, rev.ID, "publish", err)
		return nil, err
	}
	return s.publishResult(ctx, logicKey, published)
}

// Approve publishes a pending revision as a second approver.
func (s *Service) Approve(ctx context.Context, logicKey, revisionID string) (*PublishResult, error) {
	ctx, rev, err := s.revisionOf(ctx, logicKey, revisionID)
	if err != nil {
		return nil, err
	}
	published, err := s.publishRevision(ctx, rev, s.hooks.Revisions.Approve)
	if err != nil {
		return nil, err
	}
	return s.publishResult(ctx, logicKey, published)
}

// publishRevision makes a pending revision the one production executes. The
// revision is published exactly as submitted; the draft rows are not rewritten,
// so edits made after the submit stay in the draft as unpublished changes.
// ctx acts in the scope the revision belongs to.
func (s *Service) publishRevision(
	ctx context.Context,
	rev *coderevision.Revision,
	publish func(context.Context, string) (*coderevision.Revision, error),
) (*coderevision.Revision, error) {
	var published *coderevision.Revision
	if err := s.hooks.Revisions.RunInTx(ctx, func(txCtx context.Context) error {
		var err error
		published, err = publish(txCtx, rev.ID)
		if err != nil {
			return err
		}
		if s.hooks.WentLive != nil {
			if err := s.hooks.WentLive(txCtx, rev.ResourceID); err != nil {
				return err
			}
		}
		return s.flagDraftTablesPublished(txCtx, published)
	}); err != nil {
		return nil, err
	}
	// An evaluation later in this operation reads the new revision.
	rulecache.Forget(ctx)
	return published, nil
}

// publishResult pairs a revision with the rule's bundle as it is now. The
// revision's state is already committed, so a bundle that cannot be read is
// reported as that and never undoes the publish.
func (s *Service) publishResult(ctx context.Context, logicKey string, rev *coderevision.Revision) (*PublishResult, error) {
	bundle, err := s.EditorBundle(ctx, logicKey)
	if err != nil {
		return nil, fmt.Errorf("read logic %q after revision %d was stored: %w", logicKey, rev.RevisionNumber, err)
	}
	return &PublishResult{Bundle: bundle, Revision: rev}, nil
}

// flagDraftTablesPublished marks the draft tables that still equal their copy
// in rev. ctx acts in the scope the revision belongs to.
func (s *Service) flagDraftTablesPublished(ctx context.Context, rev *coderevision.Revision) error {
	var content workflowbundle.RevisionContent
	if err := json.Unmarshal(rev.Content, &content); err != nil {
		return fmt.Errorf("unmarshal revision: %w", err)
	}
	if len(content.Tables) == 0 {
		return nil
	}
	contentByID := make(map[string]json.RawMessage, len(content.Tables))
	for _, table := range content.Tables {
		contentByID[table.ID] = table.Content
	}
	return s.hooks.Drafts.MarkDecisionTablesPublished(ctx, rev.ID, contentByID)
}

// revisionOf returns a revision of logicKey the caller may act on, and the
// context to act on it in: the tenant and company the revision belongs to.
// For a company user that is their own scope, since no other revision is
// admitted. A super or setup admin spans companies and acts where the
// revision lives, never in the company they happen to have selected.
func (s *Service) revisionOf(ctx context.Context, logicKey, revisionID string) (context.Context, *coderevision.Revision, error) {
	rev, err := s.hooks.Revisions.GetScoped(ctx, revisionID)
	if err != nil {
		return ctx, nil, err
	}
	if rev.ResourceType != coderevision.ResourceLogic || rev.ResourceID != logicKey {
		return ctx, nil, s.hooks.ErrNotFound()
	}
	scope := tenant.FromContext(ctx)
	scope.TenantID, scope.CompanyID = rev.TenantID, rev.CompanyID
	return tenant.WithScope(ctx, scope), rev, nil
}

// Reject rejects a pending revision; production and the draft are unchanged.
func (s *Service) Reject(ctx context.Context, logicKey, revisionID, reason string) (*coderevision.Revision, error) {
	ctx, rev, err := s.revisionOf(ctx, logicKey, revisionID)
	if err != nil {
		return nil, err
	}
	return s.hooks.Revisions.Reject(ctx, rev.ID, reason)
}

// Withdraw lets the submitter take back their own pending revision.
func (s *Service) Withdraw(ctx context.Context, logicKey, revisionID, reason string) (*coderevision.Revision, error) {
	ctx, rev, err := s.revisionOf(ctx, logicKey, revisionID)
	if err != nil {
		return nil, err
	}
	return s.hooks.Revisions.Withdraw(ctx, rev.ID, reason)
}

// RequestLiveRestore makes a historical revision the live one again, for the
// company that revision belongs to: its content is submitted as a new
// revision. With the tenant's approval gate on that revision waits for a
// reviewer, as a publish does. Without the gate nobody reviews revisions, so
// the restore goes live at once: left pending, it could only be approved by a
// second user (a shop with one administrator has none) and would block every
// later publish of the rule.
func (s *Service) RequestLiveRestore(ctx context.Context, logicKey, revisionID, summary string) (*coderevision.Revision, error) {
	ctx, rev, err := s.revisionOf(ctx, logicKey, revisionID)
	if err != nil {
		return nil, err
	}
	restore, err := s.hooks.Revisions.RequestLiveRestore(ctx, rev.ID, summary)
	if err != nil || s.hooks.ApprovalGateEnabled(ctx) {
		return restore, err
	}
	published, err := s.publishRevision(ctx, restore, s.hooks.Revisions.PublishOwn)
	if err != nil {
		s.withdrawUnpublished(ctx, logicKey, restore.ID, "restore", err)
		return nil, err
	}
	return published, nil
}

// withdrawUnpublished takes back the revision a direct publish (or restore)
// submitted and then failed to publish. It runs even when the request was
// cancelled, often the very reason the publish failed: a revision left pending
// would block the rule. The recorded reason is shown in the rule's history to
// everyone who reads it, so it carries a client error's message and never the
// text of a database error.
func (s *Service) withdrawUnpublished(ctx context.Context, logicKey, revisionID, action string, cause error) {
	reason := action + " failed"
	if apperr.IsClientStatus(cause) {
		if message := apperr.ClientMessage(cause); message != "" {
			reason += ": " + message
		}
	}
	if _, err := s.hooks.Revisions.Withdraw(context.WithoutCancel(ctx), revisionID, reason); err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "workflow.logic."+action+"_withdraw_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "workflow.logic.withdrawUnpublished"),
			slog.String("logic_key", logicKey),
			slog.String("revision_id", revisionID),
		)
	}
}

// ListRevisions returns the revisions of a logic key, newest first.
func (s *Service) ListRevisions(ctx context.Context, logicKey string) ([]coderevision.Revision, error) {
	if s.hooks.CatalogEntryByKey(logicKey) == nil {
		return nil, s.hooks.ErrNotFound()
	}
	return s.hooks.Revisions.List(ctx, coderevision.ResourceLogic, logicKey, revisionListLimit)
}

// ListPendingRevisions returns the logic revisions awaiting approval in scope.
func (s *Service) ListPendingRevisions(ctx context.Context) ([]coderevision.Revision, error) {
	return s.hooks.Revisions.ListPending(ctx, coderevision.ResourceLogic, revisionListLimit)
}

// RestoreDraft makes a company draft equal to a revision: its graph, its
// tables (bringing back tables deleted since) and nothing else (tables added
// since are removed). The draft restored is the one of the company the
// revision belongs to. Production is unaffected until the draft is published.
func (s *Service) RestoreDraft(ctx context.Context, logicKey, revisionID string) (*workflowbundle.Bundle, error) {
	entry := s.hooks.CatalogEntryByKey(logicKey)
	if entry == nil {
		return nil, s.hooks.ErrNotFound()
	}
	ctx, rev, err := s.revisionOf(ctx, logicKey, revisionID)
	if err != nil {
		return nil, err
	}
	var content workflowbundle.RevisionContent
	if err := json.Unmarshal(rev.Content, &content); err != nil {
		return nil, fmt.Errorf("unmarshal revision: %w", err)
	}
	tables, err := restoredTables(ctx, logicKey, content.Tables)
	if err != nil {
		return nil, err
	}

	if err := s.hooks.Revisions.RunInTx(ctx, func(txCtx context.Context) error {
		if err := s.restoreDraftGraph(txCtx, logicKey, entry.Title, content); err != nil {
			return err
		}
		if err := s.restoreDraftTables(txCtx, logicKey, tables); err != nil {
			return err
		}
		if rev.Status != coderevision.StatusPublished {
			return nil
		}
		return s.flagDraftTablesPublished(txCtx, rev)
	}); err != nil {
		return nil, err
	}
	return s.EditorBundle(ctx, logicKey)
}

// restoredTables turns snapshot tables into draft rows, refusing a snapshot
// whose table the engine can no longer load.
func restoredTables(ctx context.Context, logicKey string, snapshots []workflowbundle.RevisionTable) ([]*decisiontable.DecisionTable, error) {
	scope := tenant.FromContext(ctx)
	now := time.Now()
	tables := make([]*decisiontable.DecisionTable, 0, len(snapshots))
	for _, snap := range snapshots {
		if decisiontable.IsSyntheticTableID(snap.ID) {
			continue
		}
		content, err := decisiontable.MarshalDecisionTableContent(snap.Content)
		if err != nil {
			return nil, err
		}
		if err := decisiontable.ValidateJDM(content); err != nil {
			return nil, fmt.Errorf("table %q: %w", snap.ID, err)
		}
		tables = append(tables, &decisiontable.DecisionTable{
			ID:          snap.ID,
			LogicKey:    logicKey,
			Name:        snap.Name,
			Description: snap.Description,
			Content:     content,
			DraftStatus: "draft",
			TenantID:    scope.TenantID,
			CompanyID:   scope.CompanyID,
			CreatedAt:   now,
			UpdatedAt:   now,
		})
	}
	return tables, nil
}

// restoreDraftGraph writes the snapshot graph, or removes the draft graph when
// the snapshot has none (neither nodes nor entity tags).
func (s *Service) restoreDraftGraph(ctx context.Context, logicKey, title string, content workflowbundle.RevisionContent) error {
	if len(content.Graph.Nodes) > 0 || len(content.Graph.Tags) > 0 {
		_, err := s.hooks.Drafts.UpsertLogicWorkflow(ctx, logicKey, content.Graph, title)
		return err
	}
	if err := s.hooks.Drafts.DeleteLogicWorkflow(ctx, logicKey); err != nil && !errors.Is(err, s.hooks.ErrNotFound()) {
		return err
	}
	return nil
}

func (s *Service) restoreDraftTables(ctx context.Context, logicKey string, tables []*decisiontable.DecisionTable) error {
	current, err := s.hooks.Drafts.ListDecisionTables(ctx, logicKey)
	if err != nil {
		return err
	}
	restored := make(map[string]bool, len(tables))
	for _, table := range tables {
		if err := s.hooks.Drafts.RestoreDecisionTable(ctx, table); err != nil {
			return err
		}
		restored[table.ID] = true
	}
	for _, table := range current {
		if restored[table.ID] {
			continue
		}
		if err := s.hooks.Drafts.DeleteDecisionTable(ctx, table.ID); err != nil {
			return err
		}
	}
	return nil
}
