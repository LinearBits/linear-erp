package workflowsvc

import (
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// A logic rule's draft row shares the workflows table with the automations.
// The automation paths of this service neither turn one into the other nor
// run a rule as an automation: a rule is evaluated by the logic engine,
// against its published revision.

var (
	errKindChange = apperr.BadRequest("a workflow cannot be turned into a logic rule, or a logic rule into a workflow")
	errRunLogic   = apperr.BadRequest("this document is a logic rule: simulate it in the logic editor instead of running it as a workflow")
	// errLogicRuleChange refuses a change of a logic rule's row when no host
	// rule (Config.MayChange) can say whether the caller may make it.
	errLogicRuleChange = apperr.Forbidden("changing a logic rule requires the logic edit permission")
)

// changesKind reports whether requested would move a row of kind current
// between the automations and the logic rules. An empty request keeps the kind.
func changesKind(current, requested string) bool {
	return requested != "" && isAutomationKind(current) != isAutomationKind(requested)
}

// runnable refuses to run a row that is not an automation.
func runnable(wf *wftypes.Workflow) error {
	if wf != nil && !isAutomationKind(wf.Kind) {
		return errRunLogic
	}
	return nil
}
