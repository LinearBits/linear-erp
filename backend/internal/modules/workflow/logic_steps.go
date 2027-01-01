package workflow

import (
	"context"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	workflowlifecycle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/lifecycle"
)

// describeRule fills in what people read about a rule beside its content.
func describeRule(ctx context.Context, bundle *workflowbundle.Bundle) {
	entry := LogicCatalogOrCustomEntry(bundle.Key)
	if entry == nil {
		return
	}
	bundle.Hook, bundle.Example, bundle.Switch = entry.Hook, entry.Example, ruleSwitch(ctx, bundle.Key)
	bundle.TableInputSchema, bundle.TableOutputSchema = bundle.InputSchema, bundle.OutputSchema
	if workflowcatalog.HasOwnTableSchemas(bundle.Key) {
		bundle.TableInputSchema, bundle.TableOutputSchema = entry.TableInputSchema, entry.TableOutputSchema
	}
	workflowlifecycle.DescribeSteps(bundle)
}

// ResetLogicSteps gives a rule of the company the ERP's own steps back, except
// the optional ones the caller leaves out. The table stays the company's, and
// production runs the steps it has until the rule is published.
func (s *Service) ResetLogicSteps(ctx context.Context, logicKey string, req workflowbundle.ResetStepsRequest) (*workflowbundle.Bundle, error) {
	entry := LogicCatalogOrCustomEntry(logicKey)
	if entry == nil {
		return nil, errNotFound
	}
	if err := s.writeLogicDraft(ctx, logicKey, func(txCtx context.Context, materialized bool) error {
		draft, err := s.draftLogicBundle(txCtx, logicKey)
		if err != nil {
			return err
		}
		tableID := workflowlifecycle.TableAsked(draft.Graph)
		if tableID == "" && len(draft.Tables) > 0 {
			tableID = draft.Tables[0].ID
		}
		graph, err := workflowlifecycle.StandardSteps(logicKey, tableID, req.LeaveOut)
		if err != nil {
			return err
		}
		graph.Tags = draft.Graph.Tags
		_, _, err = s.repo.SaveLogicGraph(txCtx, logicKey, graph, entry.Title, graphSaveBase(req.Version, materialized))
		return err
	}); err != nil {
		return nil, err
	}
	s.notifyLogicChange(ctx, logicKey)
	return s.GetLogicBundle(ctx, logicKey)
}
