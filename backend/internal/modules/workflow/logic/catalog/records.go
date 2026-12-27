package catalog

import (
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
)

// RecordInput is an input of a rule that holds the record a decision is about.
type RecordInput struct {
	// Entity is the type of the record.
	Entity string
	// Kind is the input that says the type instead, by the short name
	// approvals use, for a rule that is asked about many types.
	Kind string
	// ID is the input that holds the record's id.
	ID string
}

// recordInputs are the rules that are told which record they decide about. The
// others are told by the module that asks, if at all (runner.ForRecord).
var recordInputs = map[string][]RecordInput{
	"approval.route":              {{Kind: "entity_type", ID: "entity_id"}},
	"pos.session.open":            {{Entity: "Register", ID: "register_id"}},
	"pos.session.close":           {{Entity: "CashierSession", ID: "session_id"}},
	"sales.credit_check":          {{Entity: "Customer", ID: "customer_id"}},
	"loyalty.calculate":           {{Entity: "Customer", ID: "customer_id"}},
	"loyalty.validate_redemption": {{Entity: "Customer", ID: "customer_id"}},
	"finance.payment_terms":       {{Entity: "Customer", ID: "customer_id"}},
	"commissions.calculate":       {{Entity: "Sale", ID: "sale_id"}, {Entity: "Invoice", ID: "invoice_id"}},
	"hr.leave.policy":             {{Entity: "Employee", ID: "employee_id"}},
}

// RecordOf is the record a decision about input is kept with, empty when the
// input names none.
func (e *Entry) RecordOf(input map[string]any) (entity, id string) {
	if e == nil {
		return "", ""
	}
	for _, record := range e.Records {
		if id = conv.AsString(input[record.ID]); id == "" {
			continue
		}
		if entity = record.Entity; record.Kind != "" {
			entity = approvalchain.EntityOf(conv.AsString(input[record.Kind]))
		}
		if entity != "" {
			return entity, id
		}
	}
	return "", ""
}
