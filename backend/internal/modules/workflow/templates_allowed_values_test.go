package workflow

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/internal/frontendtest"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

// allowedValues are, by record type and field, the values the owning service
// writes and the database keeps. A step that waits for any other value never
// runs, so a template or a sample event that names one is wrong.
var allowedValues = map[string]map[string][]string{
	// purchasing: chk_purchase_orders_status.
	"PurchaseOrder": {"status": {"draft", "submitted", "approved", "rejected", "sent", "partially_received", "received", "cancelled", "closed"}},
	// sales/service/sales_documents.go; chk_quotations_status, sales_orders_status_check.
	"Quotation":  {"status": {"draft", "sent", "accepted", "rejected", "expired", "converted", "cancelled"}},
	"SalesOrder": {"status": {"pending", "pending_approval", "confirmed", "processing", "invoiced", "cancelled"}},
	// inventory/service/service_stock_mutation.go adjustmentTypeSigns; chk_stock_transfers_status.
	"StockAdjustment": {"adjustment_type": {
		"add", "opening", "receive", "return", "found",
		"remove", "damaged", "lost", "stolen", "expired", "write_off", "internal_use", "supplier_return",
	}},
	"StockTransfer": {"status": {"draft", "in_transit", "received", "cancelled"}},
	// pos/types/cash_movement_direction.go.
	"CashMovement": {"movement_type": {
		"cash_in", "pay_in", "overage", "drop", "refund", "expense", "tip_payout", "commission_payout", "shortage",
	}},
	// finance/service: genericPaymentTypes, deposits, invoice kinds; chk_payments_status, chk_invoices_status.
	"Payment": {
		"direction":    {"in", "out"},
		"status":       {"pending", "completed", "failed", "refunded", "cancelled", "voided"},
		"payment_type": {"receipt", "disbursement"},
	},
	"Invoice": {
		"invoice_type": {"sales", "credit_note", "purchase", "purchase_credit_note"},
		"status":       {"draft", "sent", "partially_paid", "paid", "overdue", "voided", "cancelled"},
	},
	// giftcards/service/service_issue.go: the only status kept in capitals.
	"GiftCard": {"status": {"ACTIVE", "EXHAUSTED", "EXPIRED", "CANCELLED"}},
	// payroll/service/run_port.go.
	"PayrollRun": {"status": {"processing", "calculated", "approved", "partially_paid", "paid", "cancelled", "error"}},
	// hr/service/employee_validation.go employmentTypes.
	"Employee": {
		"employment_status": entitypolicy.EmploymentStatuses,
		"employment_type":   {"full_time", "part_time", "contract", "intern"},
	},
	// customers/service/service_impl.go normalizeCustomerStatus. The type is
	// free text: the form writes the first two, and the credit check
	// (sales customerCreditRiskTier) reads the others.
	"Customer": {
		"status":        {"active", "inactive", "vip", "blocked"},
		"customer_type": {"individual", "business", "wholesale", "preferred", "high_risk", "delinquent"},
	},
	// promotions_status_check, rma_requests_status_check, b2b_contracts_status_check.
	"Promotion": {"status": {"draft", "active", "paused", "expired", "cancelled"}},
	"RmaRequest": {
		"status":   {"draft", "submitted", "approved", "rejected", "received", "closed"},
		"priority": {"low", "normal", "high", "urgent"},
	},
	// inventory/service/reorder_policy_logic.go sets priority from the reorder rule output.
	"Product":     {"priority": {"low", "normal", "high", "urgent"}},
	"B2bContract": {"status": {"draft", "active", "terminated"}},
	// platform/entitypolicy/lifecycle_status_rules.go.
	"VendorContract": {"status": {"draft", "active", "expired", "terminated"}},
	"Task":           {"status": {"todo", "in_progress", "review", "completed", "open", "resolved", "closed"}},
	// tickets/types/types.go Priorities.
	"Ticket": {"priority": {"low", "normal", "high", "urgent"}},
	// platform/authcore/rbac.go roleRegistry.
	"User": {"role": {
		"tenant_admin", "admin", "owner", "company_admin", "accountant", "inventory_manager", "manager", "supervisor",
		"cashier", "sales_rep", "inventory_staff", "inventory_clerk", "viewer", "employee", "customer",
	}},
}

var (
	comparedValue = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_.]*)\s*[=!]=\s*"([^"]+)"`)
	comparedList  = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_.]*)\s+in\s+\[([^\]]*)\]`)
	quotedValue   = regexp.MustCompile(`"([^"]*)"`)
)

// comparedValues lists the texts a condition compares each field with.
func comparedValues(expression string) map[string][]string {
	out := map[string][]string{}
	for _, match := range comparedValue.FindAllStringSubmatch(expression, -1) {
		field := strings.TrimPrefix(match[1], "input.")
		out[field] = append(out[field], match[2])
	}
	for _, match := range comparedList.FindAllStringSubmatch(expression, -1) {
		field := strings.TrimPrefix(match[1], "input.")
		for _, value := range quotedValue.FindAllStringSubmatch(match[2], -1) {
			out[field] = append(out[field], value[1])
		}
	}
	return out
}

// recordTypeOf is the type of the record a condition reads: the one a lookup
// feeds it, else the one the trigger's event is about.
func recordTypeOf(spec builtinTemplateSpec, nodeID string) string {
	byID := map[string]builtinNodeSpec{}
	for _, node := range spec.Nodes {
		byID[node.ID] = node
	}
	for _, edge := range spec.Edges {
		if source := byID[edge.Source]; edge.Target == nodeID && edge.TargetInput == "input" && source.Type == findEntityType {
			return fmt.Sprint(source.Set["entityType"])
		}
	}
	for _, node := range spec.Nodes {
		if node.Type != erpEventTriggerType {
			continue
		}
		if entityType, ok := node.Set["entityType"].(string); ok {
			return entityType
		}
		return wftypes.EventEntityType(fmt.Sprint(node.Set["eventName"]))
	}
	return ""
}

// filteredValues lists the texts a lookup asks each field for.
func filteredValues(filters map[string]any) map[string][]string {
	out := map[string][]string{}
	for field, want := range filters {
		values := []any{want}
		if operators, ok := want.(map[string]any); ok {
			values, _ = operators["$in"].([]any)
		}
		for _, value := range values {
			if text, ok := value.(string); ok && !strings.Contains(text, "{{") {
				out[field] = append(out[field], text)
			}
		}
	}
	return out
}

func impossibleValues(entityType string, asked map[string][]string) []string {
	var problems []string
	for field, values := range asked {
		allowed, known := allowedValues[entityType][field]
		if !known {
			problems = append(problems, fmt.Sprintf("%s.%s has no entry in allowedValues: list what its service writes", entityType, field))
			continue
		}
		for _, value := range values {
			if !slices.Contains(allowed, value) {
				problems = append(problems, fmt.Sprintf("%s.%s is never %q, only %v", entityType, field, value, allowed))
			}
		}
	}
	slices.Sort(problems)
	return problems
}

func TestBuiltinTemplates_AskForValuesThatExist(t *testing.T) {
	checked := 0
	for _, spec := range builtinTemplateSpecs() {
		for _, node := range spec.Nodes {
			entityType, asked := "", map[string][]string{}
			switch node.Type {
			case conditionType:
				entityType, asked = recordTypeOf(spec, node.ID), comparedValues(fmt.Sprint(node.Set["cel_expression"]))
			case findEntityType:
				filters, _ := node.Set["filters"].(map[string]any)
				entityType, asked = fmt.Sprint(node.Set["entityType"]), filteredValues(filters)
			}
			checked += len(asked)
			for _, problem := range impossibleValues(entityType, asked) {
				t.Errorf("%s: step %s: %s", spec.ID, node.ID, problem)
			}
		}
	}
	if checked < 15 {
		t.Fatalf("only %d compared fields were found: the expressions are no longer read", checked)
	}
}

func TestComparedValues(t *testing.T) {
	got := comparedValues(`has(input.kind) && (input.kind == "a" || kind != "b") && status in ["c", "d"] && total >= 5 && note != ""`)
	if fmt.Sprint(got) != fmt.Sprint(map[string][]string{"kind": {"a", "b"}, "status": {"c", "d"}}) {
		t.Fatalf("got %v", got)
	}
	if problems := impossibleValues("StockAdjustment", map[string][]string{"adjustment_type": {"damaged", "decrease"}}); len(problems) != 1 {
		t.Fatalf("problems = %v, want only the one about decrease", problems)
	}
}

// The samples stand in for real events in every template test, so a value no
// service writes would prove a template right that never runs.
func TestTriggerSamples_HoldValuesThatExist(t *testing.T) {
	checked := 0
	for event, list := range frontendtest.TriggerSamples(t) {
		for _, sample := range list {
			payload := sample.Trigger.Payload
			entityType, _ := payload["entity_type"].(string)
			statusField := "status"
			if entityType == "Employee" {
				statusField = "employment_status"
			}
			held := map[string][]string{}
			for field := range allowedValues[entityType] {
				if text, ok := payload[field].(string); ok {
					held[field] = append(held[field], text)
				}
			}
			for _, field := range []string{"old_status", "new_status"} {
				if text, ok := payload[field].(string); ok && allowedValues[entityType][statusField] != nil {
					held[statusField] = append(held[statusField], text)
				}
			}
			checked += len(held)
			for _, problem := range impossibleValues(entityType, held) {
				t.Errorf("%s/%s: %s", event, sample.ID, problem)
			}
			if quantity, ok := payload["quantity"].(float64); ok && event == "stock.adjusted" && quantity <= 0 {
				t.Errorf("%s/%s: quantity = %v; the type says which way the stock went, the quantity is always above zero", event, sample.ID, quantity)
			}
		}
	}
	if checked < 40 {
		t.Fatalf("only %d sample fields were checked", checked)
	}
}

// {{user.id}} is whoever caused the event. A schedule has nobody, nor does an
// event a background job publishes: such a step would tell the wrong person.
func TestBuiltinTemplates_NameNoActorWhereThereIsNone(t *testing.T) {
	publishedByJobs := []string{
		"quotation.expired", "invoice.became_overdue", "invoice.overdue", "task.overdue", "promotion.expired",
		"ticket.sla_breached", "support_case.sla_breached", "approval.reminded", "approval.escalated",
	}
	for _, spec := range builtinTemplateSpecs() {
		event := sampleEventOfTemplate(spec)
		if spec.Trigger != wftypes.TriggerScheduled && !slices.Contains(publishedByJobs, event) {
			continue
		}
		for _, node := range spec.Nodes {
			for input, value := range node.Set {
				if strings.Contains(fmt.Sprint(value), actingUser) {
					t.Errorf("%s: step %s sets %s to the person behind %s, which has none", spec.ID, node.ID, input, event)
				}
			}
		}
	}
}
