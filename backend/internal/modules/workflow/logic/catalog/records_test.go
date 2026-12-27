package catalog

import (
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
)

func TestADecisionNamesTheRecordItIsAbout(t *testing.T) {
	const id = "7d3f0c1e-0000-4000-8000-000000000001"
	for name, c := range map[string]struct {
		key    string
		input  map[string]any
		entity string
	}{
		"a leave request":            {"approval.route", map[string]any{"entity_type": "leave_request", "entity_id": id}, "LeaveRequest"},
		"a supplier bill":            {"approval.route", map[string]any{"entity_type": "supplier_bill", "entity_id": id}, "Invoice"},
		"a customer's credit limit":  {"approval.route", map[string]any{"entity_type": "customer_credit_limit", "entity_id": id}, "Customer"},
		"a kind nobody knows":        {"approval.route", map[string]any{"entity_type": "spaceship", "entity_id": id}, ""},
		"a preview":                  {"approval.route", map[string]any{"entity_type": "leave_request", "entity_id": ""}, ""},
		"a customer's credit":        {"sales.credit_check", map[string]any{"customer_id": id}, "Customer"},
		"a till session":             {"pos.session.close", map[string]any{"session_id": id}, "CashierSession"},
		"the commission on a sale":   {"commissions.calculate", map[string]any{"sale_id": id, "invoice_id": ""}, "Sale"},
		"that on an invoice":         {"commissions.calculate", map[string]any{"sale_id": "", "invoice_id": id}, "Invoice"},
		"a line of a cart":           {"pricing.resolve", map[string]any{"product_id": id, "customer_id": id}, ""},
		"the lowest price of a line": {"pricing.min_price_guard", map[string]any{"product_id": id}, ""},
		"a rule without a record":    {"pos.return.policy", map[string]any{"sale_age_days": 3}, ""},
	} {
		entity, found := EntryByKey(c.key).RecordOf(c.input)
		if entity != c.entity || (found == id) != (c.entity != "") {
			t.Errorf("%s: kept with %q %q, want %q", name, entity, found, c.entity)
		}
	}
	if entity, _ := (*Entry)(nil).RecordOf(map[string]any{"customer_id": id}); entity != "" {
		t.Errorf("a rule that does not exist has the record %q", entity)
	}
}

func TestRecordInputsAreInputsOfTheirRule(t *testing.T) {
	for key, records := range recordInputs {
		entry := EntryByKey(key)
		if entry == nil {
			t.Errorf("%s is no rule", key)
			continue
		}
		inputs := fieldsOf(t, entry.InputSchema)
		for _, record := range records {
			if _, ok := inputs[record.ID]; !ok {
				t.Errorf("%s is not told %s", key, record.ID)
			}
			if _, ok := inputs[record.Kind]; record.Kind != "" && !ok {
				t.Errorf("%s is not told %s", key, record.Kind)
			}
			if record.Kind == "" && !slices.Contains(DefaultEntityTypesForKey(key), record.Entity) && record.Entity != "Register" && record.Entity != "Employee" {
				t.Errorf("%s keeps its decisions with a %s, which is none of the records it is linked to", key, record.Entity)
			}
		}
	}
	for _, recordType := range approvalchain.RecordTypes {
		if entity := approvalchain.EntityOf(recordType); !slices.Contains(DefaultEntityTypesForKey("approval.route"), entity) {
			t.Errorf("%s stands for %q, which the approval rule is not linked to", recordType, entity)
		}
	}
}
