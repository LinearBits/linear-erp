package logic

import (
	"fmt"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// guardDecisionFields names, per guard rule, the table output that carries the
// decision. A guard fails closed: when the table result lacks the field (no
// row matched, the matched row left it blank, or a collect table returned a
// list) the evaluation is an error and the caller applies its built-in
// policy, instead of the rule answering "allowed".
var guardDecisionFields = map[string][]string{
	"pos.checkout.validate":       {"valid"},
	"pos.return.policy":           {"allowed"},
	"pos.session.open":            {"allowed"},
	"pos.session.close":           {"variance_action"},
	"pos.overring.policy":         {"requires_manager_pin"},
	"sales.credit_check":          {"approved"},
	"sales.discount_approval":     {"auto_approve"},
	"loyalty.validate_redemption": {"valid"},
	"promotions.stack_policy":     {"allowed"},
	"finance.payment_terms":       {"due_days"},
	"pricing.min_price_guard":     {"allowed"},
	"promotions.gift_card.rules":  {"allowed"},
	"hr.leave.policy":               {"allowed"},
	"inventory.reorder.policy":      {"reorder"},
	"finance.payment_allocation":    {"strategy"},
	"budgeting.overage_policy":      {"action"},
	"inventory.adjustment_policy":   {"allowed"},
	"scheduling.roster_policy":      {"max_weekly_hours"},
	"finance.expense_policy":        {"allowed"},
	"purchasing.po_policy":          {"allowed"},
	"timesheets.overtime_policy":    {"allowed"},
	"rma.eligibility_policy":        {"allowed"},
	"support.sla_policy":            {"resolution_hours"},
	"bookings.cancellation_policy":  {"allowed"},
	"subscriptions.dunning_policy":  {"action"},
	"receiving.variance_policy":     {"allowed"},
}

// DecisionFields returns the table outputs every evaluation of a guard rule
// must produce; nil for rules that are not guards.
func DecisionFields(logicKey string) []string {
	return guardDecisionFields[logicKey]
}

// olderAnswers are answers a rule still takes from its table under the name an
// earlier version of it used.
var olderAnswers = map[string][]string{
	"pricing.resolve":       {"final_price"},
	"commissions.calculate": {"amount"},
}

// OlderAnswers returns the names, beside those its table is said to answer,
// under which a rule reads an answer.
func OlderAnswers(logicKey string) []string { return olderAnswers[logicKey] }

func requireDecision(logicKey string, zenOut map[string]any) error {
	for _, field := range guardDecisionFields[logicKey] {
		if zenOut[field] == nil {
			return apperr.Validation(fmt.Sprintf(
				"no rule decided %q: the decision table matched no row or did not return a single result", field))
		}
	}
	return nil
}
