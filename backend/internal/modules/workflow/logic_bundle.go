package workflow

import (
	"context"
	"errors"
	"fmt"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	workflowlifecycle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/lifecycle"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/changenotify"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *Service) notifyLogicChange(ctx context.Context, logicKey string) {
	scope := tenant.FromContext(ctx)
	changenotify.Publish(ctx, s.repoPool(), changenotify.Event{
		Kind:      changenotify.KindLogic,
		TenantID:  scope.TenantID,
		CompanyID: scope.CompanyID,
		ID:        logicKey,
	})
}

// GetLogicBundle returns what the editor works on for a logic key: the company
// draft (or the inherited template) with its publication state.
func (s *Service) GetLogicBundle(ctx context.Context, logicKey string) (*workflowbundle.Bundle, error) {
	bundle, err := s.logic.EditorBundle(ctx, logicKey)
	if err != nil || !rulehooks.Is(logicKey) {
		return bundle, err
	}
	// A rule on a record or an action has no fixed input: it reads the fields
	// of the record it stands before.
	guide, err := s.RuleGuide(ctx, logicKey)
	if err != nil {
		return nil, err
	}
	bundle.InputSchema, bundle.OutputSchema, err = guide.Schemas()
	bundle.TableInputSchema, bundle.TableOutputSchema = bundle.InputSchema, bundle.OutputSchema
	return bundle, err
}

// draftLogicBundle resolves the company draft, else the tenant template, else
// the platform template.
func (s *Service) draftLogicBundle(ctx context.Context, logicKey string) (*workflowbundle.Bundle, error) {
	resolved, err := s.ResolveLogicBundle(ctx, logicKey)
	if err != nil {
		return nil, err
	}
	bundle, err := finishLogicBundle(resolved, logicKey)
	if err != nil {
		return nil, err
	}
	if bundle.Provenance.Source != wftypes.TemplateScopeCompany {
		return bundle, nil
	}
	bundle.GraphVersion, err = s.repo.LogicGraphVersion(ctx, logicKey)
	if err != nil {
		return nil, err
	}
	return bundle, nil
}

// inheritedLogicBundle resolves the tenant → platform template and ignores the
// company draft.
func (s *Service) inheritedLogicBundle(ctx context.Context, logicKey string) (*workflowbundle.Bundle, error) {
	resolved, err := s.ResolveInheritedLogicBundle(ctx, logicKey)
	if err != nil {
		return nil, err
	}
	return finishLogicBundle(resolved, logicKey)
}

// finishLogicBundle returns the bundle of a resolved rule. A resolution that
// carries no bundle is a failed lookup, not a rule with nothing to run.
func finishLogicBundle(resolved *ResolvedLogicBundle, logicKey string) (*workflowbundle.Bundle, error) {
	if resolved == nil || resolved.Bundle == nil {
		return nil, fmt.Errorf("logic bundle %q resolved without content", logicKey)
	}
	enrichLogicBundleTags(resolved.Bundle, logicKey)
	resolved.Bundle.Provenance = resolved.Provenance
	return resolved.Bundle, nil
}

// UpsertLogicGraph saves the draft graph of a logic rule. req.Version is the
// graph version the edit is based on; a stored graph that has moved on is a
// conflict. Production is unaffected until the rule is published.
func (s *Service) UpsertLogicGraph(ctx context.Context, logicKey string, req workflowbundle.UpsertGraphRequest) (*workflowbundle.Bundle, error) {
	entry := LogicCatalogOrCustomEntry(logicKey)
	if entry == nil {
		return nil, errNotFound
	}
	if len(req.Graph.Nodes) == 0 {
		return nil, apperr.Validation("graph must contain at least one node")
	}
	if err := s.writeLogicDraft(ctx, logicKey, func(txCtx context.Context, materialized bool) error {
		existing, err := s.companyLogicWorkflow(txCtx, logicKey)
		if err != nil {
			return err
		}
		var now wftypes.WorkflowGraph
		if existing != nil {
			now = existing.Graph()
		}
		graph, err := workflowlifecycle.CompleteSteps(logicKey, req.Graph, now)
		if err != nil {
			return err
		}
		if len(graph.Tags) == 0 {
			graph.Tags = now.Tags
		}
		_, _, err = s.repo.SaveLogicGraph(txCtx, logicKey, graph, entry.Title, graphSaveBase(req.Version, materialized))
		return err
	}); err != nil {
		return nil, err
	}
	s.notifyLogicChange(ctx, logicKey)
	return s.GetLogicBundle(ctx, logicKey)
}

// graphSaveBase returns the version a graph save is checked against. A save
// based on "no draft yet" stays valid when this very request created the draft
// from the inherited template.
func graphSaveBase(requested *string, materialized bool) *string {
	if materialized && requested != nil && *requested == "" {
		return nil
	}
	return requested
}

// writeLogicDraft runs write against the company draft of logicKey, creating
// the draft from the inherited template first when the company has none.
// Writers of one rule are serialized, so two first saves cannot both
// materialize or overwrite each other unseen.
func (s *Service) writeLogicDraft(ctx context.Context, logicKey string, write func(txCtx context.Context, materialized bool) error) error {
	return s.revs.RunInTx(ctx, func(txCtx context.Context) error {
		if err := s.revs.LockResource(txCtx, coderevision.ResourceLogic, logicKey); err != nil {
			return err
		}
		had, err := s.HasCompanyLogicOverride(txCtx, logicKey)
		if err != nil {
			return err
		}
		if err := s.EnsureCompanyLogicOverride(txCtx, logicKey); err != nil {
			return err
		}
		return write(txCtx, !had)
	})
}

// UpdateLogicEntityLinks persists entity:{Type} tags on the company logic workflow graph.
func (s *Service) UpdateLogicEntityLinks(ctx context.Context, logicKey string, entityTypes []string) (*workflowbundle.Bundle, error) {
	entry := LogicCatalogOrCustomEntry(logicKey)
	if entry == nil {
		return nil, errNotFound
	}
	if err := s.writeLogicDraft(ctx, logicKey, func(txCtx context.Context, _ bool) error {
		wf, err := s.companyLogicWorkflow(txCtx, logicKey)
		if err != nil {
			return err
		}
		graph := wftypes.WorkflowGraph{}
		if wf != nil {
			graph = wf.Graph()
		} else {
			// A table-only override has no graph row: the tags go onto the
			// graph its bundle resolves to.
			bundle, err := s.draftLogicBundle(txCtx, logicKey)
			if err != nil {
				return err
			}
			graph = bundle.Graph
		}
		graph.Tags = MergeLogicEntityTags(graph.Tags, entityTypes)
		_, err = s.repo.UpsertLogicWorkflow(txCtx, logicKey, graph, entry.Title)
		return err
	}); err != nil {
		return nil, err
	}
	s.notifyLogicChange(ctx, logicKey)
	return s.GetLogicBundle(ctx, logicKey)
}

func (s *Service) companyLogicWorkflow(ctx context.Context, logicKey string) (*wftypes.Workflow, error) {
	wf, err := s.repo.GetLogicWorkflow(ctx, logicKey)
	if errors.Is(err, errNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load company logic workflow: %w", err)
	}
	return wf, nil
}
