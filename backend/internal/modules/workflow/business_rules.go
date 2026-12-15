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
	entry := workflowcatalog.EntryByKey(ruleKey)
	switch {
	case entry == nil:
		return nodes.BusinessRuleDecision{}, apperr.BadRequest(fmt.Sprintf("%q is not a business rule", ruleKey))
	case strings.EqualFold(entry.Kind, "process") || strings.EqualFold(entry.Representation, "process"):
		return nodes.BusinessRuleDecision{}, apperr.BadRequest(fmt.Sprintf("%q is a process: it runs through its own steps and cannot be decided in one step", ruleKey))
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
	if path, ok := resp.Trace["decision_path"]; ok {
		decision.Path = path
	}
	return decision, nil
}
