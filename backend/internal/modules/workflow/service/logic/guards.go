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
}

// DecisionFields returns the table outputs every evaluation of a guard rule
// must produce; nil for rules that are not guards.
func DecisionFields(logicKey string) []string {
	return guardDecisionFields[logicKey]
}

// MapsTableOutput reports whether a mapper adapts the table result of a rule
// to its output; without one the table columns are the output fields.
func MapsTableOutput(logicKey string) bool {
	_, mapped := outputMapperRegistry[logicKey]
	return mapped
}

func requireDecision(logicKey string, zenOut map[string]any) error {
	for _, field := range guardDecisionFields[logicKey] {
		if zenOut[field] == nil {
			return apperr.Validation(fmt.Sprintf(
				"no rule decided %q: the decision table matched no row or did not return a single result", field))
		}
	}
	return nil
}
