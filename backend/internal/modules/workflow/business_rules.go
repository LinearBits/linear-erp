package workflow

import (
	"context"
	"fmt"
	"strings"

	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/features"
)

// RunBusinessRule decides a business rule for a workflow's business-rule
// step the way the ERP does: never a rule the company switched off, and only
// rules that decide in one evaluation (a process rule runs through its own
// steps and waits). The decision is recorded with the rule's other
// executions.
func (s *Service) RunBusinessRule(ctx context.Context, ruleKey string, input map[string]any) (nodes.BusinessRuleDecision, error) {
	entry := workflowcatalog.EntryOrCustomByKey(ruleKey)
	switch {
	case entry == nil:
		return nodes.BusinessRuleDecision{}, apperr.BadRequest(fmt.Sprintf("%q is not a business rule", ruleKey))
	case strings.EqualFold(entry.Kind, "process") || strings.EqualFold(entry.Representation, "process"):
		return nodes.BusinessRuleDecision{}, apperr.BadRequest(fmt.Sprintf("%q is a process: it runs through its own steps and cannot be decided in one step", ruleKey))
	case entry.StandsBeforeAChange():
		return nodes.BusinessRuleDecision{}, apperr.BadRequest(hookRuleInStep(entry.Title))
	case !features.LogicKeyEnabled(ctx, ruleKey):
		return nodes.BusinessRuleDecision{}, apperr.Validation(fmt.Sprintf("%q is switched off for this company", ruleKey))
	}
	resp, err := s.ExecuteLogic(ctx, ruleKey, ExecuteLogicRequest{Input: input, RequirePublished: true})
	if err != nil {
		return nodes.BusinessRuleDecision{}, err
	}
	decision := nodes.BusinessRuleDecision{Output: resp.Output, Error: resp.Error}
	decision.Source, _ = resp.Trace["source"].(string)
	decision.Revision, _ = resp.Trace["revision"].(int)
	decision.RevisionID, _ = resp.Trace["revision_id"].(string)
	if path, ok := resp.Trace["decision_path"]; ok {
		decision.Path = path
	}
	return decision, nil
}

func hookRuleInStep(title string) string {
	return fmt.Sprintf("%q decides on its own when the change is made, so a workflow step cannot run it", title)
}

// RunBusinessRuleForTest is RunBusinessRule for workflow test runs: it runs
// the published rule first and falls back to the company draft when the rule
// (such as a newly created custom table) has not been published yet.
func (s *Service) RunBusinessRuleForTest(ctx context.Context, ruleKey string, input map[string]any) (nodes.BusinessRuleDecision, error) {
	decision, err := s.RunBusinessRule(ctx, ruleKey, input)
	if err == nil || !apperr.IsConflict(err) {
		return decision, err
	}
	resp, draftErr := s.ExecuteLogic(ctx, ruleKey, ExecuteLogicRequest{Input: input, RequirePublished: false})
	if draftErr != nil {
		return nodes.BusinessRuleDecision{}, err
	}
	out := nodes.BusinessRuleDecision{Output: resp.Output, Error: resp.Error, Source: "draft"}
	if path, ok := resp.Trace["decision_path"]; ok {
		out.Path = path
	}
	return out, nil
}
