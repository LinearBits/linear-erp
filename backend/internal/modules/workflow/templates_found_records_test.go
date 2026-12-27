package workflow

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/internal/frontendtest"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

type recordsByType map[string][]map[string]any

// foundCRUD looks records up the way the ERP does: a list holds only the rows
// that pass every filter, and a record that is not there is an error.
type foundCRUD struct {
	templateRunCRUD
	filters []map[string]any
	rows    recordsByType
}

func (c *foundCRUD) Get(_ context.Context, entityType, id string) (map[string]any, error) {
	for _, row := range c.rows[entityType] {
		if row["id"] == id {
			return maps.Clone(row), nil
		}
	}
	return nil, fmt.Errorf("%s %q not found", entityType, id)
}

func (c *foundCRUD) List(ctx context.Context, entityType string, filters map[string]any, limit, offset int) ([]map[string]any, int, error) {
	if entityType == "UserRole" {
		return c.templateRunCRUD.List(ctx, entityType, filters, limit, offset)
	}
	c.filters = append(c.filters, maps.Clone(filters))
	var found []map[string]any
	for _, row := range c.rows[entityType] {
		if passesFilters(row, filters) {
			found = append(found, maps.Clone(row))
		}
	}
	return found, len(found), nil
}

func passesFilters(row, filters map[string]any) bool {
	for field, want := range filters {
		operators, ok := want.(map[string]any)
		if !ok {
			operators = map[string]any{"$eq": want}
		}
		got := fmt.Sprint(row[field])
		for operator, value := range operators {
			passes := false
			switch operator {
			case "$eq":
				passes = got == fmt.Sprint(value)
			case "$in":
				values, _ := value.([]any)
				passes = slices.ContainsFunc(values, func(v any) bool { return got == fmt.Sprint(v) })
			case "$gte": // calendar days sort as text
				passes = row[field] != nil && got >= fmt.Sprint(value)
			case "$lte":
				passes = row[field] != nil && got <= fmt.Sprint(value)
			}
			if !passes {
				return false
			}
		}
	}
	return true
}

// rowsAfterTheWait are the records as they stand when nothing happened while
// the flow waited: the order is still confirmed, the invoice still unpaid.
func rowsAfterTheWait(sample frontendtest.TriggerSample) recordsByType {
	id := sample.Trigger.EntityID
	soon := time.Now().UTC().AddDate(0, 0, 2).Format(time.DateOnly)
	customer := func(id any) map[string]any {
		return map[string]any{"id": id, "full_name": "Mona Adel", "email": "mona@example.invalid", "status": "active"}
	}
	unpaid := func(id any) map[string]any {
		return map[string]any{"id": id, "invoice_type": "sales", "status": "overdue", "balance_due": 100.0}
	}
	rows := recordsByType{
		"SalesOrder":     {{"id": id, "status": "confirmed"}},
		"Promotion":      {{"id": id, "status": "active"}},
		"RmaRequest":     {{"id": id, "status": "approved"}},
		"StockTransfer":  {{"id": id, "status": "in_transit"}},
		"PurchaseOrder":  {{"id": id, "status": "sent"}},
		"Quotation":      {{"id": id, "status": "sent"}},
		"Task":           {{"id": id, "status": "todo"}},
		"Employee":       {{"id": id, "employment_status": "probation"}},
		"VendorContract": {{"id": "vc-1", "name": "Cleaning", "status": "active", "end_date": soon}},
		"B2bContract":    {{"id": "bc-1", "contract_number": "C-1", "status": "active", "end_date": soon}},
		"Customer":       {customer(id)},
		"Invoice":        {unpaid(id), {"id": "bill-1", "invoice_type": "purchase", "status": "sent", "balance_due": 80.0, "due_at": soon}},
	}
	if customerID := sample.Trigger.Payload["customer_id"]; customerID != nil {
		rows["Customer"] = append(rows["Customer"], customer(customerID))
	}
	if invoiceID := sample.Trigger.Payload["reference_id"]; invoiceID != nil {
		rows["Invoice"] = append(rows["Invoice"], unpaid(invoiceID))
	}
	return rows
}

func builtinSpec(t *testing.T, id string) builtinTemplateSpec {
	t.Helper()
	for _, spec := range builtinTemplateSpecs() {
		if spec.ID == id {
			return spec
		}
	}
	t.Fatalf("no template %s", id)
	return builtinTemplateSpec{}
}

// runWith runs a template past its waits on its sample event with some
// fields changed (nil takes a field out), against rows.
func runWith(t *testing.T, id, answer, actorID string, changed map[string]any, rows recordsByType) *foundCRUD {
	t.Helper()
	spec := builtinSpec(t, id)
	sample, ok := sampleOfTemplate(spec, frontendtest.TriggerSamples(t)[sampleEventOfTemplate(spec)])
	if !ok {
		t.Fatal("no sample")
	}
	for field, value := range changed {
		if value == nil {
			delete(sample.Trigger.Payload, field)
			continue
		}
		sample.Trigger.Payload[field] = value
	}
	if rows == nil {
		rows = rowsAfterTheWait(sample)
	}
	trigger := sampleTrigger(sample)
	trigger.ActorID, trigger.Payload["actor_id"] = actorID, actorID
	crud := &foundCRUD{rows: rows}
	env := nodes.Env{CRUD: crud, Functions: templateRunFunctions{}, Email: &templateRunMail{}, ERPTrigger: trigger, TestRun: true}
	tpl := pruneUnreached(afterTheWait(materializeTemplate(spec), answer))
	exec, err := NewExecutor(nodes.Default, env).Execute(templateTestContext(), &wftypes.Workflow{ID: spec.ID, Name: spec.Name, Nodes: tpl.Nodes, Edges: tpl.Edges})
	if err != nil {
		t.Fatal(err)
	}
	if exec.Status != wftypes.StatusCompleted {
		t.Fatalf("status = %s (%s); steps: %s", exec.Status, exec.Error, describeSteps(exec))
	}
	return crud
}

func TestPassesFilters(t *testing.T) {
	row := map[string]any{"status": "probation", "end_date": "2026-05-10"}
	for name, tc := range map[string]struct {
		filters map[string]any
		want    bool
	}{
		"equal":             {map[string]any{"status": "probation"}, true},
		"other value":       {map[string]any{"status": "active"}, false},
		"in the list":       {map[string]any{"status": map[string]any{"$in": []any{"active", "probation"}}}, true},
		"not in the list":   {map[string]any{"status": map[string]any{"$in": []any{"active"}}}, false},
		"inside the days":   {map[string]any{"end_date": map[string]any{"$gte": "2026-05-01", "$lte": "2026-05-31"}}, true},
		"after the days":    {map[string]any{"end_date": map[string]any{"$lte": "2026-05-09"}}, false},
		"no such field":     {map[string]any{"due_at": map[string]any{"$lte": "2026-05-31"}}, false},
		"unknown operator":  {map[string]any{"status": map[string]any{"$like": "prob"}}, false},
		"one of two passes": {map[string]any{"status": "probation", "end_date": "2026-01-01"}, false},
	} {
		if got := passesFilters(row, tc.filters); got != tc.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

func TestStockWriteOffTemplate_ActsOnStockTakenOff(t *testing.T) {
	for _, tc := range []struct {
		kind     string
		quantity float64
		want     string
	}{
		{"damaged", 4, "Notification,Task"},
		{"stolen", 3, "Notification,Task"},
		{"write_off", 12, "Notification,Task"},
		{"remove", 5, "Notification,Task"},
		{"damaged", 2, ""},
		{"found", 40, ""},
		{"receive", 40, ""},
	} {
		crud := runWith(t, "erp-stock-write-off-check", "", "u1", map[string]any{"adjustment_type": tc.kind, "quantity": tc.quantity}, nil)
		if got := strings.Join(crud.createdOf(), ","); got != tc.want {
			t.Errorf("%v %s: wrote %q, want %q", tc.quantity, tc.kind, got, tc.want)
		}
	}
}

func TestCashPaidOutTemplate_ActsOnCashPaidOut(t *testing.T) {
	for kind, want := range map[string]string{"expense": "Notification,Task", "tip_payout": "Notification,Task", "drop": "", "cash_in": ""} {
		crud := runWith(t, "erp-cash-paid-out-check", "", "u1", map[string]any{"movement_type": kind, "amount": 900.0}, nil)
		if got := strings.Join(crud.createdOf(), ","); got != want {
			t.Errorf("%s: wrote %q, want %q", kind, got, want)
		}
	}
}

func TestProbationTemplate_RemindsForEveryoneStillHere(t *testing.T) {
	for status, want := range map[string]string{
		"probation": "Task,Notification", "active": "Task,Notification", "on_leave": "Task,Notification",
		"resigned": "", "terminated": "", "inactive": "",
	} {
		rows := recordsByType{"Employee": {{"id": "sample-emp-0007", "employment_status": status}}}
		crud := runWith(t, "erp-probation-review", "", "u1", nil, rows)
		if got := strings.Join(crud.createdOf(), ","); got != want {
			t.Errorf("%s: wrote %q, want %q", status, got, want)
		}
	}
}

func TestFailedPaymentTemplate_AsksTheInvoice(t *testing.T) {
	invoice := func(status string, due float64) recordsByType {
		return recordsByType{
			// The payment that failed stays failed whatever happened since.
			"Payment": {{"id": "sample-pay-7783", "status": "failed"}},
			"Invoice": {{"id": "sample-inv-5501", "status": status, "balance_due": due}},
		}
	}
	for name, tc := range map[string]struct {
		changed map[string]any
		rows    recordsByType
		want    string
	}{
		"still unpaid":          {nil, invoice("overdue", 4560), "Task,Notification"},
		"partly paid":           {nil, invoice("partially_paid", 60), "Task,Notification"},
		"paid with another try": {nil, invoice("paid", 0), "Task"},
		"cancelled":             {nil, invoice("cancelled", 4560), "Task"},
		"no invoice":            {map[string]any{"reference_type": "", "reference_id": "", "reference_number": ""}, invoice("overdue", 4560), "Task,Task"},
		"invoice is gone":       {nil, recordsByType{}, "Task,Task"},
	} {
		crud := runWith(t, "erp-failed-payment-follow-up", "", "u1", tc.changed, tc.rows)
		if got := strings.Join(crud.createdOf(), ","); got != tc.want {
			t.Errorf("%s: wrote %q, want %q", name, got, tc.want)
		}
	}
}

func TestExpiredQuotationTemplate_TellsTheSupervisorsAboutASmallOne(t *testing.T) {
	crud := runWith(t, "erp-expired-quotation-win-back", "", "", map[string]any{"total": 100.0}, nil)
	if got := strings.Join(crud.createdOf(), ","); got != "Notification" {
		t.Fatalf("wrote %q, want one notification", got)
	}
	if text := fmt.Sprint(crud.created[0]); !strings.Contains(text, "holder-1") {
		t.Fatalf("the notification names nobody who holds the role: %s", text)
	}
}

func TestPurchaseRequestTemplate_AsksForTheVariantThatRanLow(t *testing.T) {
	line := func(changed map[string]any) map[string]any {
		crud := runWith(t, "erp-low-stock-purchase-request", "approved", "u1", changed, nil)
		items, _ := crud.created[0]["items"].([]any)
		if len(items) != 1 {
			t.Fatalf("items = %v", crud.created[0]["items"])
		}
		row, _ := items[0].(map[string]any)
		return row
	}
	if got := line(map[string]any{"variant_id": "var-red-m"}); got["product_variant_id"] != "var-red-m" {
		t.Errorf("line = %v, want the variant", got)
	}
	if got := line(nil); got["product_variant_id"] != nil && got["product_variant_id"] != "" {
		t.Errorf("line = %v, want no variant for a product without variants", got)
	}
}

func TestVipTemplate_KnowsHowTheFormMarksThem(t *testing.T) {
	for name, tc := range map[string]struct {
		changed map[string]any
		want    string
	}{
		"vip status":        {map[string]any{"status": "vip", "customer_type": "individual"}, "Task,Notification"},
		"business type":     {map[string]any{"status": "active", "customer_type": "business"}, "Task,Notification"},
		"wholesale, import": {map[string]any{"status": "active", "customer_type": "wholesale"}, "Task,Notification"},
		"everyone else":     {map[string]any{"status": "active", "customer_type": "individual"}, "Notification"},
		"type left out":     {map[string]any{"status": "active", "customer_type": nil}, "Notification"},
	} {
		crud := runWith(t, "erp-vip-customer-welcome", "", "u1", tc.changed, nil)
		if got := strings.Join(crud.createdOf(), ","); got != tc.want {
			t.Errorf("%s: wrote %q, want %q", name, got, tc.want)
		}
	}
}

func TestOverdueTaskTemplate_LeavesAClosedTaskAlone(t *testing.T) {
	for status, want := range map[string]string{
		"todo": "Notification,Notification", "in_progress": "Notification,Notification",
		"completed": "Notification", "resolved": "Notification", "closed": "Notification",
	} {
		rows := recordsByType{"Task": {{"id": "sample-task-0311", "status": status}}}
		crud := runWith(t, "erp-task-overdue-escalation", "", "", nil, rows)
		if got := strings.Join(crud.createdOf(), ","); got != want {
			t.Errorf("%s: wrote %q, want %q", status, got, want)
		}
	}
}

// The summary covers the day it is sent on: sent in the morning it would
// report that nothing was sold.
func TestDailySalesTemplate_IsNotSentInTheMorning(t *testing.T) {
	source := builtinSource("erp-daily-sales-summary")
	for hour, ok := range map[string]bool{"0": false, "7": false, "11": false, "12": true, "21": true, "23": true, "24": false} {
		_, err := installedBuiltin(source, wftypes.InstantiateTemplateRequest{Settings: map[string]string{"hour": hour}})
		if (err == nil) != ok {
			t.Errorf("hour %s: err = %v", hour, err)
		}
	}
}
