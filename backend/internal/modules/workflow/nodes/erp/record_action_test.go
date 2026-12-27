package erp

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
)

func runRecordAction(t *testing.T, env nodes.Env, inputs map[string]any) nodes.NodeResult {
	t.Helper()
	res, err := RecordActionNode{}.Execute(nodes.NodeContext{Ctx: context.Background(), Env: env, Inputs: inputs})
	if err != nil {
		t.Fatalf("unexpected Go error: %v", err)
	}
	return res
}

// The verbs come from the ERP's lifecycle functions, each run with the
// payload its module declared (functions.Lifecycle), never as a plain update.
func TestRecordActionRunsTheERPFunctionThatOwnsTheTransition(t *testing.T) {
	cases := []struct {
		name         string
		inputs       map[string]any
		wantFunction string
		wantPayload  map[string]any
	}{
		{
			name:         "approve a purchase order",
			inputs:       map[string]any{"entityType": "PurchaseOrder", "entityId": "po-1", "action": "Approve"},
			wantFunction: "approvePurchaseOrder",
			wantPayload:  map[string]any{"purchase_order_id": "po-1", "action": "approve"},
		},
		{
			name:         "close a purchase order with a comment",
			inputs:       map[string]any{"entityType": "purchase_order", "entityId": "po-1", "action": "close", "reason": "received in full"},
			wantFunction: "approvePurchaseOrder",
			wantPayload:  map[string]any{"purchase_order_id": "po-1", "action": "close", "comments": "received in full"},
		},
		{
			name:         "submit an expense",
			inputs:       map[string]any{"entityType": "Expense", "entityId": "ex-1", "action": "submit", "reason": "ignored: the function takes none"},
			wantFunction: "submitExpenseForApproval",
			wantPayload:  map[string]any{"expense_id": "ex-1"},
		},
		{
			name:         "reject an expense with its reason",
			inputs:       map[string]any{"entityType": "Expense", "entityId": "ex-1", "action": "reject", "reason": "no receipt"},
			wantFunction: "rejectExpense",
			wantPayload:  map[string]any{"expense_id": "ex-1", "reason": "no receipt"},
		},
		{
			name:         "approve leave filed before approval requests",
			inputs:       map[string]any{"entityType": "LeaveRequest", "entityId": "lv-1", "action": "approve"},
			wantFunction: "approveLeaveRequest",
			wantPayload:  map[string]any{"id": "lv-1"},
		},
		{
			name:         "convert a quotation",
			inputs:       map[string]any{"entityType": "Quotation", "entityId": "q-1", "action": "convert"},
			wantFunction: "convertQuotation",
			wantPayload:  map[string]any{"quotation_id": "q-1"},
		},
		{
			name:         "approve a timesheet no chain covers",
			inputs:       map[string]any{"entityType": "Timesheet", "entityId": "ts-1", "action": "approve"},
			wantFunction: "approveTimesheet",
			wantPayload:  map[string]any{"id": "ts-1"},
		},
		{
			name:         "post a journal entry",
			inputs:       map[string]any{"entityType": "JournalEntry", "entityId": "j-1", "action": "post"},
			wantFunction: "postJournal",
			wantPayload:  map[string]any{"journal_id": "j-1"},
		},
		{
			name:         "cancel a booking with the guest's reason",
			inputs:       map[string]any{"entityType": "Appointment", "entityId": "ap-1", "action": "cancel_booking", "reason": "guest asked"},
			wantFunction: "cancelBooking",
			wantPayload:  map[string]any{"id": "ap-1", "reason": "guest asked"},
		},
		{
			name:         "launch a promotion",
			inputs:       map[string]any{"entityType": "Promotion", "entityId": "pr-1", "action": "launch"},
			wantFunction: "launchPromotion",
			wantPayload:  map[string]any{"id": "pr-1"},
		},
		{
			name:         "resolve a ticket with its resolution",
			inputs:       map[string]any{"entityType": "Ticket", "entityId": "t-1", "action": "resolve", "reason": "replaced the part"},
			wantFunction: "resolveTicket",
			wantPayload:  map[string]any{"id": "t-1", "resolution": "replaced the part"},
		},
		{
			name:         "pay a payroll run",
			inputs:       map[string]any{"entityType": "PayrollRun", "entityId": "pr-1", "action": "pay"},
			wantFunction: "payPayrollRun",
			wantPayload:  map[string]any{"payroll_run_id": "pr-1"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			crud := &stubCRUD{getRecord: map[string]any{"id": tc.inputs["entityId"], "status": "after"}}
			fn := &stubFunctions{results: map[string]any{tc.wantFunction: map[string]any{"success": true}}}
			res := runRecordAction(t, nodes.Env{CRUD: crud, Functions: fn}, tc.inputs)
			if res.Error != "" {
				t.Fatalf("unexpected error: %s", res.Error)
			}
			if !reflect.DeepEqual(fn.calls[tc.wantFunction], tc.wantPayload) {
				t.Fatalf("payload of %s = %#v, want %#v", tc.wantFunction, fn.calls[tc.wantFunction], tc.wantPayload)
			}
			if crud.updated != nil {
				t.Fatalf("a lifecycle transition must not be written as a plain update, got %#v", crud.updated)
			}
			if res.Outputs["status"] != "after" || res.Outputs["action"] != strings.ToLower(tc.inputs["action"].(string)) {
				t.Fatalf("outputs must carry the record as read back after the action, got %#v", res.Outputs)
			}
		})
	}
}

func TestRecordActionUsesAPlainEditWhereTheERPDoes(t *testing.T) {
	crud := &stubCRUD{}
	fn := &stubFunctions{}
	res := runRecordAction(t, nodes.Env{CRUD: crud, Functions: fn}, map[string]any{"entityType": "Task", "entityId": "t-1", "action": "complete"})
	if res.Error != "" {
		t.Fatalf("unexpected error: %s", res.Error)
	}
	if crud.updated["entityType"] != "Task" || crud.updated["id"] != "t-1" || !reflect.DeepEqual(crud.updated["data"], map[string]any{"status": "completed"}) {
		t.Fatalf("completing a task is a status edit, got %#v", crud.updated)
	}
	if len(fn.calls) != 0 {
		t.Fatalf("no ERP function owns this transition, yet one was called: %v", fn.calls)
	}
}

func TestRecordActionFailsClearly(t *testing.T) {
	denied := errors.New("workflow owner: not allowed to run approveExpense (needs expense:approve)")
	cases := []struct {
		name   string
		env    nodes.Env
		inputs map[string]any
		want   string
	}{
		{"unknown entity type", nodes.Env{CRUD: &stubCRUD{}}, map[string]any{"entityType": "Unicorn", "entityId": "u1", "action": "post"}, "not available to workflows"},
		{"entity without actions", nodes.Env{CRUD: &stubCRUD{}}, map[string]any{"entityType": "Product", "entityId": "p1", "action": "approve"}, "has no workflow actions"},
		{"unknown action", nodes.Env{CRUD: &stubCRUD{}}, map[string]any{"entityType": "Expense", "entityId": "e1", "action": "pay"}, "use one of: approve, cancel, reimburse, reject, submit"},
		{"customer invoices have no approve: the verb names the supplier bill", nodes.Env{CRUD: &stubCRUD{}}, map[string]any{"entityType": "Invoice", "entityId": "i1", "action": "approve"}, "use one of: approve_bill, cancel, make_e_invoice, reject_bill, send"},
		{"missing id", nodes.Env{CRUD: &stubCRUD{}}, map[string]any{"entityType": "Expense", "action": "approve"}, "entityId is required"},
		{"a rejection needs its reason", nodes.Env{CRUD: &stubCRUD{}, Functions: &stubFunctions{}}, map[string]any{"entityType": "Timesheet", "entityId": "ts1", "action": "reject"}, "a reason is required to reject a Timesheet"},
		{"functions port missing", nodes.Env{CRUD: &stubCRUD{}}, map[string]any{"entityType": "Expense", "entityId": "e1", "action": "approve"}, "not configured"},
		{"permission denied by the ERP", nodes.Env{CRUD: &stubCRUD{}, Functions: &stubFunctions{err: denied}}, map[string]any{"entityType": "Expense", "entityId": "e1", "action": "approve"}, "needs expense:approve"},
	}
	for _, tc := range cases {
		if res := runRecordAction(t, tc.env, tc.inputs); !strings.Contains(res.Error, tc.want) || len(res.Outputs) != 0 {
			t.Fatalf("%s: want error containing %q and no outputs, got %q %#v", tc.name, tc.want, res.Error, res.Outputs)
		}
	}
}

// The record is read before anything else: a record the user may not see
// cannot be acted on.
func TestRecordActionChecksTheRecordIsVisibleFirst(t *testing.T) {
	fn := &stubFunctions{results: map[string]any{"approveExpense": map[string]any{}}}
	crud := &refusingCRUD{err: errors.New("record outside data scope")}
	res := runRecordAction(t, nodes.Env{CRUD: crud, Functions: fn}, map[string]any{"entityType": "Expense", "entityId": "e1", "action": "approve"})
	if res.Error != "record outside data scope" || len(fn.calls) != 0 {
		t.Fatalf("an invisible record must stop the action before the ERP function runs, got %q calls %v", res.Error, fn.calls)
	}
}

type refusingCRUD struct {
	stubCRUD
	err error
}

func (r *refusingCRUD) Get(context.Context, string, string) (map[string]any, error) {
	return nil, r.err
}

// Every lifecycle function of the catalog is a verb of its entity, every
// approval record type has its decision verbs, and each spec is well formed.
func TestRecordActionsAreGeneratedFromTheCatalog(t *testing.T) {
	if len(erpLifecycles) < 30 {
		t.Fatalf("the catalog lists %d lifecycle functions; regenerate erp_catalog.gen.go", len(erpLifecycles))
	}
	for _, lifecycle := range erpLifecycles {
		entityType := canonicalEntityType(lifecycle.Entity)
		if entityType == "" {
			t.Errorf("lifecycle %s names entity %s, which the catalog does not have", lifecycle.Function, lifecycle.Entity)
			continue
		}
		verbs := lifecycle.Actions
		if lifecycle.ActionKey == "" {
			verbs = []string{lifecycle.Verb}
		}
		for _, verb := range verbs {
			spec, ok := recordActions[entityType][verb]
			if !ok {
				t.Errorf("%s has no verb %q for %s", entityType, verb, lifecycle.Function)
				continue
			}
			if spec.function != lifecycle.Function || spec.idKey != lifecycle.IDKey || spec.reasonKey != lifecycle.ReasonKey {
				t.Errorf("%s.%s = %+v, does not run %s as declared", entityType, verb, spec, lifecycle.Function)
			}
			if lifecycle.ActionKey != "" && spec.fixed[lifecycle.ActionKey] != verb {
				t.Errorf("%s.%s must send %s=%s, sends %v", entityType, verb, lifecycle.ActionKey, verb, spec.fixed)
			}
		}
	}
	for _, decision := range approvalDecisions {
		if !slices.Contains(approvalchain.RecordTypes, decision.record) {
			t.Errorf("%s decides approval requests of unknown record type %q", decision.entity, decision.record)
		}
		for verb, outcome := range map[string]string{decision.approve: approvalchain.StatusApproved, decision.reject: approvalchain.StatusRejected} {
			spec, ok := recordActions[decision.entity][verb]
			if !ok || spec.approvalRecord != decision.record || spec.decision != outcome || spec.status != "" {
				t.Errorf("%s.%s must decide %s requests as %s, got %+v", decision.entity, verb, decision.record, outcome, spec)
			}
		}
	}
	for entityType, actions := range recordActions {
		if _, ok := entityTypes[entityType]; !ok {
			t.Errorf("%s has actions but entity nodes do not accept it", entityType)
		}
		for name, spec := range actions {
			if spec.decision == "" && (spec.function == "") == (spec.status == "") {
				t.Errorf("%s.%s must be either an ERP function or a status edit", entityType, name)
			}
			if spec.function != "" && spec.idKey == "" {
				t.Errorf("%s.%s names no payload field for the record id", entityType, name)
			}
			if spec.status != "" && !entityTypes[entityType].update {
				t.Errorf("%s.%s is a status edit of an entity that entity nodes may not update", entityType, name)
			}
		}
	}
	narrowed := recordActionType.ConfigSchema["actionsByEntityType"].(map[string]any)
	if got := narrowed["LeaveRequest"]; !reflect.DeepEqual(got, []any{"approve", "cancel", "reject"}) {
		t.Fatalf("the schema must list each entity's actions, LeaveRequest = %v", got)
	}
}

// RecordActions says which verbs record a reason and which refuse to act
// without one, so the studio asks for it exactly where the ERP reads it.
func TestRecordActionsReportTheReasonEachVerbTakes(t *testing.T) {
	offered := RecordActions()
	reason := func(entityType, verb string) string {
		for _, info := range offered[entityType] {
			if info.Action == verb {
				return info.Reason
			}
		}
		t.Fatalf("%s has no verb %s", entityType, verb)
		return ""
	}
	cases := []struct{ entityType, verb, want string }{
		{"Expense", "reject", "required"},
		{"Expense", "approve", "optional"},
		{"Expense", "submit", ""},
		{"Timesheet", "reject", "required"},
		{"LeaveRequest", "cancel", ""},
		{"Appointment", "cancel_booking", "optional"},
		{"Ticket", "resolve", "optional"},
		{"Ticket", "escalate", ""},
		{"Quotation", "reject", ""},
		{"Quotation", "convert", ""},
		{"PurchaseOrder", "reject", "required"},
		{"PurchaseOrder", "send", "optional"},
		{"Invoice", "reject_bill", "required"},
		{"Invoice", "send", ""},
		{"StockAdjustment", "approve", "optional"},
		{"Customer", "reject_credit_limit", "required"},
		{"JournalEntry", "reverse", "optional"},
	}
	for _, tc := range cases {
		if got := reason(tc.entityType, tc.verb); got != tc.want {
			t.Errorf("%s.%s reason = %q, want %q", tc.entityType, tc.verb, got, tc.want)
		}
	}
	for entityType, actions := range offered {
		if !slices.IsSortedFunc(actions, func(a, b RecordActionInfo) int { return strings.Compare(a.Action, b.Action) }) {
			t.Errorf("%s actions are not sorted: %v", entityType, actions)
		}
	}
}

// Functions() is what the composition-root contract test checks against the
// ERP's function registry, so it must name every function a node calls.
func TestFunctionsListsEveryERPFunctionANodeCalls(t *testing.T) {
	listed := Functions()
	if !slices.IsSorted(listed) || len(slices.Compact(slices.Clone(listed))) != len(listed) {
		t.Fatalf("Functions() must be sorted without duplicates, got %v", listed)
	}
	for entityType, actions := range recordActions {
		for name, spec := range actions {
			if spec.function != "" && !slices.Contains(listed, spec.function) {
				t.Errorf("%s.%s calls %s, which Functions() does not list", entityType, name, spec.function)
			}
		}
	}
	// The report and receipt nodes; the tests of those nodes assert the calls.
	for _, function := range []string{"getSalesAnalytics", "getLowStockItems", "getInventoryValuation", "emailSaleReceipt", fnDecideApproval} {
		if !slices.Contains(listed, function) {
			t.Errorf("Functions() does not list %s", function)
		}
	}
}

// pendingRequest is a CRUD whose record waits for approval request ap-1.
func pendingRequest(t *testing.T, wantRecordType, wantID string) *stubCRUD {
	return &stubCRUD{
		getRecord: map[string]any{"id": wantID, "status": "pending"},
		listFn: func(_ context.Context, entity string, filters map[string]any, _, _ int) ([]map[string]any, int, error) {
			if entity != approvalchain.RequestEntity || filters["entity_type"] != wantRecordType ||
				filters["entity_id"] != wantID || filters["status"] != "pending" {
				t.Fatalf("looked up the wrong approval request: %s %v", entity, filters)
			}
			return []map[string]any{{"id": "ap-1"}}, 1, nil
		},
	}
}

// A record that waits in the Approvals inbox is decided there, through its
// approval request, never by the record's own approve or reject function.
// The verb names the request it decides: a supplier bill among invoices, a
// supplier payment among payments, a customer's credit limit.
func TestRecordActionDecidesThePendingApprovalRequest(t *testing.T) {
	cases := []struct {
		entityType, action, recordType, decision string
	}{
		{"LeaveRequest", "approve", approvalchain.RecordLeaveRequest, "approved"},
		{"LeaveRequest", "reject", approvalchain.RecordLeaveRequest, "rejected"},
		{"PurchaseOrder", "approve", approvalchain.RecordPurchaseOrder, "approved"},
		{"Expense", "reject", approvalchain.RecordExpense, "rejected"},
		{"PayrollRun", "approve", approvalchain.RecordPayrollRun, "approved"},
		{"StockAdjustment", "reject", approvalchain.RecordStockAdjustment, "rejected"},
		{"StockCount", "approve", approvalchain.RecordStockCount, "approved"},
		{"Timesheet", "approve", approvalchain.RecordTimesheet, "approved"},
		{"SalesOrder", "reject", approvalchain.RecordSalesOrder, "rejected"},
		{"JournalEntry", "approve", approvalchain.RecordJournalEntry, "approved"},
		{"Budget", "reject", approvalchain.RecordBudget, "rejected"},
		{"Customer", "approve_credit_limit", approvalchain.RecordCustomerCreditLimit, "approved"},
		{"Invoice", "approve_bill", approvalchain.RecordSupplierBill, "approved"},
		{"Payment", "reject_supplier_payment", approvalchain.RecordSupplierPayment, "rejected"},
	}
	for _, tc := range cases {
		t.Run(tc.entityType+" "+tc.action, func(t *testing.T) {
			crud := pendingRequest(t, tc.recordType, "r-1")
			fn := &stubFunctions{results: map[string]any{fnDecideApproval: map[string]any{"id": "ap-1"}}}
			res := runRecordAction(t, nodes.Env{CRUD: crud, Functions: fn}, map[string]any{
				"entityType": tc.entityType, "entityId": "r-1", "action": tc.action, "reason": "checked",
			})
			if res.Error != "" {
				t.Fatalf("unexpected error: %s", res.Error)
			}
			want := map[string]any{"approval_id": "ap-1", "decision": tc.decision, "reason": "checked"}
			if len(fn.calls) != 1 || !reflect.DeepEqual(fn.calls[fnDecideApproval], want) {
				t.Fatalf("calls = %#v, want only %s %#v", fn.calls, fnDecideApproval, want)
			}
		})
	}
}

func TestRecordActionWithoutPendingRequest(t *testing.T) {
	fn := &stubFunctions{results: map[string]any{"approvePayrollRun": map[string]any{}}}
	res := runRecordAction(t, nodes.Env{CRUD: &stubCRUD{}, Functions: fn}, map[string]any{"entityType": "PayrollRun", "entityId": "pr-1", "action": "approve"})
	if res.Error != "" || !reflect.DeepEqual(fn.calls["approvePayrollRun"], map[string]any{"payroll_run_id": "pr-1"}) {
		t.Fatalf("a run with no approval request is approved directly, got %q %#v", res.Error, fn.calls)
	}
	fn = &stubFunctions{}
	res = runRecordAction(t, nodes.Env{CRUD: &stubCRUD{}, Functions: fn}, map[string]any{"entityType": "StockAdjustment", "entityId": "sa-1", "action": "approve"})
	if !strings.Contains(res.Error, "no pending approval request") || len(fn.calls) != 0 {
		t.Fatalf("an adjustment with no approval request has nothing to approve, got %q %#v", res.Error, fn.calls)
	}
	fn = &stubFunctions{}
	res = runRecordAction(t, nodes.Env{CRUD: &stubCRUD{}, Functions: fn}, map[string]any{"entityType": "Invoice", "entityId": "inv-1", "action": "approve_bill"})
	if !strings.Contains(res.Error, "no pending approval request") || len(fn.calls) != 0 {
		t.Fatalf("a bill with no approval request has nothing to approve, got %q %#v", res.Error, fn.calls)
	}
}
