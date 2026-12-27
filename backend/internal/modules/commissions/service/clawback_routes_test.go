package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	commissionstypes "github.com/LinearBits/linear-erp/internal/modules/commissions/types"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func ownedEntry(id, typ, status string, amount float64, extra map[string]any) map[string]any {
	row := entry(id, typ, status, amount, map[string]any{"tenant_id": "t1", "company_id": "c1", "commission_base": 100.0})
	for k, v := range extra {
		row[k] = v
	}
	return row
}

func entriesOfType(f *fakeCRUD, typ string) []map[string]any {
	var out []map[string]any
	for _, row := range f.created {
		if row["entry_type"] == typ {
			out = append(out, row)
		}
	}
	return out
}

// The commission table is asked with the type of the rule that covers the
// salesperson and with what was sold through which channel.
func TestCommissionTableIsAskedTheKindAndTheSource(t *testing.T) {
	percent := rule("r", map[string]any{"rate_percent": 5.0, "earn_on": "issued"})
	for _, tc := range []struct {
		name  string
		rules []map[string]any
		in    commissionCalcInput
		want  map[string]any
	}{
		{"a till sale", []map[string]any{percent}, commissionCalcInput{SaleID: "s1", SalesChannel: "pos"},
			map[string]any{"commission_type": "percentage", "sales_channel": "pos", "sale_id": "s1", "invoice_id": ""}},
		{"an invoice", []map[string]any{rule("t", map[string]any{"commission_type": "tiered", "earn_on": "paid"})}, commissionCalcInput{InvoiceID: "i1", SalesChannel: "invoice"},
			map[string]any{"commission_type": "tiered", "sales_channel": "invoice", "sale_id": "", "invoice_id": "i1"}},
		{"nobody covered", nil, commissionCalcInput{SaleID: "s1", SalesChannel: "pos"},
			map[string]any{"commission_type": "", "sales_channel": "pos"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var asked map[string]any
			prev := resolveCommissionLogic
			resolveCommissionLogic = func(_ context.Context, _ string, input map[string]any) (logicinvoke.ResolveResult, bool) {
				asked = input
				return logicinvoke.ResolveResult{Output: map[string]any{"commission_amount": 7.0}, UsedLogic: true, Source: logicinvoke.SourceCompany}, true
			}
			t.Cleanup(func() { resolveCommissionLogic = prev })
			f := newFakeCRUD()
			f.rows[commissionstypes.EntityCommissionRule] = tc.rules
			tc.in.EmployeeID, tc.in.Base, tc.in.Decimals = "u1", 100, 2
			got, err := testService(f).calculate(scopedCtx(""), tc.in)
			if err != nil || got.Amount != 7 {
				t.Fatalf("calculate = %+v, %v; want the table's 7", got, err)
			}
			for field, value := range tc.want {
				if asked[field] != value {
					t.Errorf("%s = %v, want %v", field, asked[field], value)
				}
			}
		})
	}
}

func voidedSale(t *testing.T, rows ...map[string]any) (*fakeCRUD, func()) {
	t.Helper()
	f := newFakeCRUD()
	f.rows["Sale"] = []map[string]any{{"id": "sale-1", "status": "voided", "sale_date": "2026-08-10T10:00:00Z", "voided_at": "2026-09-24T10:00:00Z"}}
	f.rows[commissionstypes.EntityCommissionEntry] = rows
	return f, func() {
		t.Helper()
		if err := testService(f).onSaleVoided(context.Background(), events.Event{
			Type: events.SaleVoided, TenantID: "t1", CompanyID: "c1", EntityID: "sale-1", Payload: map[string]any{"reason": "Rung up twice"},
		}); err != nil {
			t.Fatal(err)
		}
	}
}

// A voided sale asks the clawback rule: it may leave the commission, or take
// back a part of it.
func TestVoidedSaleAsksTheClawbackRule(t *testing.T) {
	paid := func() map[string]any { return ownedEntry("paid", "sale", "paid", 10, nil) }
	open := func() map[string]any {
		return ownedEntry("open", "sale", "pending", 4, map[string]any{"employee_id": "u2"})
	}

	t.Run("no rule", func(t *testing.T) {
		f, void := voidedSale(t, paid(), open())
		void()
		if len(f.created) != 1 || f.created[0]["commission_amount"] != -10.0 || f.updated["open"]["status"] != "voided" {
			t.Fatalf("created %v, updated %v; want all of it taken back", f.created, f.updated)
		}
	})
	t.Run("it stands", func(t *testing.T) {
		stub := answerClawbacks(t, false, 0, "the shop's mistake")
		f, void := voidedSale(t, paid(), open())
		void()
		if len(f.created) != 0 {
			t.Fatalf("clawbacks %v, want none", f.created)
		}
		for id, status := range map[string]string{"paid": "paid", "open": "pending"} {
			row, _ := f.Get(t.Context(), commissionstypes.EntityCommissionEntry, id)
			if row["status"] != status || row["adjustment_reason"] != "not taken back: sale voided: Rung up twice (the shop's mistake)" {
				t.Errorf("%s = %v / %v, want it to stand and say why", id, row["status"], row["adjustment_reason"])
			}
			if got := logicinvoke.DecisionsFromPayload(row["raw_payload"]); len(got) != 1 || got[0].Revision != 3 {
				t.Errorf("%s decided by %v, want the company's rule", id, got)
			}
		}
		asked := stub.asked[0]
		for field, value := range map[string]any{
			"cause": "sale_voided", "return_reason": "rung up twice", "days_since_sale": 45.0,
			"already_paid": true, "return_amount": 10.0, "returned_value": 100.0,
		} {
			if asked[field] != value {
				t.Errorf("%s = %v, want %v", field, asked[field], value)
			}
		}
	})
	t.Run("half of it", func(t *testing.T) {
		answerClawbacks(t, true, 50, "shared with the shop")
		returned := ownedEntry("r1", "return_clawback", "pending", -2, map[string]any{"source_entry_id": "paid", "return_id": "ret-0"})
		f, void := voidedSale(t, paid(), returned, open())
		void()
		void()
		amounts := map[any]any{}
		for _, row := range entriesOfType(f, "void_clawback") {
			amounts[row["source_entry_id"]] = row["commission_amount"]
			if row["adjustment_reason"] != "sale voided: Rung up twice (shared with the shop)" {
				t.Errorf("reason = %v", row["adjustment_reason"])
			}
		}
		if len(f.created) != 2 || amounts["paid"] != -4.0 || amounts["open"] != -2.0 {
			t.Fatalf("clawbacks %v, want half of the 8 and of the 4 left, once", amounts)
		}
		if len(f.updated) != 0 {
			t.Fatalf("entries changed %v, want them to stand", f.updated)
		}
	})
	t.Run("all of it", func(t *testing.T) {
		answerClawbacks(t, true, 100, "")
		f, void := voidedSale(t, paid(), open())
		void()
		if len(f.created) != 1 || f.created[0]["commission_amount"] != -10.0 || f.updated["open"]["status"] != "voided" {
			t.Fatalf("created %v, updated %v; want all of it taken back", f.created, f.updated)
		}
	})
	t.Run("the platform's own table is not named on the entry", func(t *testing.T) {
		stub := answerClawbacks(t, true, 100, "sale_undone")
		stub.source = "platform"
		f, void := voidedSale(t, paid())
		void()
		if len(f.created) != 1 || f.created[0]["adjustment_reason"] != "sale voided: Rung up twice" || f.created[0]["raw_payload"] != nil {
			t.Fatalf("clawback %v, want it as without a rule", f.created)
		}
	})
}

func completedReturnRow(fields map[string]any) map[string]any {
	row := map[string]any{
		"id": "ret-1", "tenant_id": "t1", "company_id": "c1", "sale_id": "sale-1", "status": "completed", "return_number": "R-1",
		"subtotal": 40.0, "return_date": "2026-09-20T10:00:00Z",
	}
	for k, v := range fields {
		row[k] = v
	}
	return row
}

// The clawback rule reads why the goods came back, and what they were worth,
// from the return itself.
func TestReturnTellsTheClawbackRuleItsReasonAndValue(t *testing.T) {
	line := func(reason string) map[string]any { return map[string]any{"product_id": "p1", "reason": reason} }
	for _, tc := range []struct {
		name string
		ret  map[string]any
		want string
	}{
		{"the return's own", map[string]any{"raw_payload": map[string]any{"reason": "Defective"}}, "defective"},
		{"the till's change of mind", map[string]any{"raw_payload": map[string]any{"reason": "Changed mind"}}, "change_of_mind"},
		{"the one its lines share", map[string]any{"items": []any{line("Damaged in transit"), line("damaged in transit")}}, "damaged in transit"},
		{"none when its lines differ", map[string]any{"items": []any{line("Defective"), line("Other")}}, "return r-1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := answerClawbacks(t, true, 100, "")
			f := newFakeCRUD()
			f.rows["Return"] = []map[string]any{completedReturnRow(tc.ret)}
			f.rows["Sale"] = []map[string]any{{"id": "sale-1", "sale_date": "2026-09-10T10:00:00Z"}}
			f.rows[commissionstypes.EntityCommissionEntry] = []map[string]any{ownedEntry("a", "sale", "paid", 10, nil)}
			if err := testService(f).onReturnCompleted(context.Background(), events.Event{Type: events.ReturnCompleted, TenantID: "t1", CompanyID: "c1", EntityID: "ret-1"}); err != nil {
				t.Fatal(err)
			}
			for field, value := range map[string]any{
				"cause": "return", "return_reason": tc.want, "days_since_sale": 10.0, "already_paid": true, "return_amount": 4.0, "returned_value": 40.0,
			} {
				if stub.asked[0][field] != value {
					t.Errorf("%s = %v, want %v", field, stub.asked[0][field], value)
				}
			}
		})
	}
}

// A return that completed before the sale's commission was booked is asked
// about like any other.
func TestEarlierReturnAsksTheClawbackRule(t *testing.T) {
	withLogic(t, logicinvoke.ResolveResult{}, false)
	answerClawbacks(t, false, 0, "faulty goods")
	f := newFakeCRUD()
	f.rows[commissionstypes.EntityCommissionRule] = []map[string]any{rule("r", map[string]any{"rate_percent": 10.0})}
	f.rows["Sale"] = []map[string]any{{"id": "sale-1", "status": "partially_refunded"}}
	f.rows["Return"] = []map[string]any{completedReturnRow(nil)}
	if err := testService(f).onSaleCreated(context.Background(), saleEvent(map[string]any{"employee_id": "u1", "net_amount": 100.0})); err != nil {
		t.Fatal(err)
	}
	if len(f.created) != 1 || f.created[0]["commission_amount"] != 10.0 || f.created[0]["adjustment_reason"] != "not taken back: return R-1 (faulty goods)" {
		t.Fatalf("entries %v, want the commission alone, saying why it stands", f.created)
	}
}

func invoiceOf(f *fakeCRUD, invoice map[string]any) *invoiceReconciliation {
	svc := testService(f)
	svc.financePost = &fakeFinance{}
	scope := tenant.Scope{TenantID: "t1", CompanyID: "c1"}
	doc := map[string]any{
		"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "invoice_type": "sales", "status": "paid",
		"sales_rep_id": "u1", "total": 100.0, "tax": 0.0, "invoice_date": "2026-08-11", "paid_at": "2026-08-12",
	}
	for k, v := range invoice {
		doc[k] = v
	}
	return &invoiceReconciliation{
		s: svc, scope: scope, invoice: doc, id: "inv-1", rows: f.rows[commissionstypes.EntityCommissionEntry],
		loc: time.UTC, now: svc.deps.Now(context.Background()), decimals: 2, gifts: newGiftCardProducts(f, scope, 2),
	}
}

func invoiceEntry(status string) map[string]any {
	return map[string]any{
		"id": "e1", "tenant_id": "t1", "company_id": "c1", "entry_type": "invoice", "invoice_id": "inv-1", "status": status,
		"employee_id": "u1", "commission_amount": 10.0, "commission_base": 100.0, "earn_on": "paid",
	}
}

// A cancelled invoice, and one whose payment is taken back, ask the clawback
// rule before the salesperson's commission is undone.
func TestInvoiceTakeBackAsksTheClawbackRule(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	for _, tc := range []struct {
		name    string
		invoice map[string]any
		cause   string
		days    float64
	}{
		{"cancelled", map[string]any{"status": "voided", "voided_at": "2026-09-10T08:00:00Z", "void_reason": "Wrong customer"}, "invoice_cancelled", 30},
		{"no longer paid", map[string]any{"status": "sent"}, "invoice_unpaid", 45},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := answerClawbacks(t, false, 0, "already spent")
			f := newFakeCRUD()
			f.rows[commissionstypes.EntityCommissionEntry] = []map[string]any{invoiceEntry("approved")}
			if err := invoiceOf(f, tc.invoice).run(ctx); err != nil {
				t.Fatal(err)
			}
			row := f.rows[commissionstypes.EntityCommissionEntry][0]
			if len(f.created) != 0 || row["status"] != "approved" || row["adjustment_reason"] == nil {
				t.Fatalf("created %v, entry %v; want the commission to stand and say why", f.created, row)
			}
			for field, value := range map[string]any{
				"cause": tc.cause, "days_since_sale": tc.days, "already_paid": false, "return_amount": 10.0, "returned_value": 100.0,
			} {
				if stub.asked[0][field] != value {
					t.Errorf("%s = %v, want %v", field, stub.asked[0][field], value)
				}
			}
			runnerOff(t)
			if err := invoiceOf(f, tc.invoice).run(ctx); err != nil {
				t.Fatal(err)
			}
			if row["status"] != "voided" {
				t.Fatalf("without a rule the entry is %v, want voided", row["status"])
			}
		})
	}
}

// A salesperson who kept half of an invoice's commission earns only the other
// half when it is paid again, and a credit note for all of it takes both back.
func TestInvoicePaidAgainAfterAPartWasTakenBack(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	withLogic(t, logicinvoke.ResolveResult{}, false)
	answerClawbacks(t, true, 50, "")
	f := newFakeCRUD()
	f.rows[commissionstypes.EntityCommissionRule] = []map[string]any{rule("r", map[string]any{"rate_percent": 10.0, "earn_on": "paid"})}
	f.rows[commissionstypes.EntityCommissionEntry] = []map[string]any{invoiceEntry("paid")}
	total := func() float64 {
		return invoiceOf(f, nil).held()
	}
	unpaid := map[string]any{"status": "sent"}
	for range 2 {
		if err := invoiceOf(f, unpaid).run(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if total() != 5 || len(f.created) != 1 {
		t.Fatalf("after the payment was taken back: %v in %v, want half taken back, once", total(), f.created)
	}
	for range 2 {
		if err := invoiceOf(f, nil).run(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if total() != 10 || len(f.created) != 2 || f.created[1]["commission_amount"] != 5.0 {
		t.Fatalf("paid again: %v in %v, want 5 more", total(), f.created)
	}
	runnerOff(t)
	f.rows[entityInvoice] = []map[string]any{{
		"id": "cn-1", "tenant_id": "t1", "company_id": "c1", "invoice_type": "credit_note", "credited_invoice_id": "inv-1", "status": "paid",
		"invoice_number": "CN-1", "total": 100.0, "tax": 0.0, "invoice_date": "2026-09-20", "created_at": "2026-09-20T10:00:00Z",
	}}
	if err := invoiceOf(f, nil).run(ctx); err != nil {
		t.Fatal(err)
	}
	if total() != 0 {
		t.Fatalf("credited in full: %v left of %v, want 0", total(), f.created)
	}
}

// An entry voided by hand takes the part a voided sale took back with it.
func TestVoidSaleEntryVoidsThePartTakenBack(t *testing.T) {
	f := newFakeCRUD()
	f.rows["Employee"] = employees()
	sale := scopedEntry("e1", "sale", "approved", 100, map[string]any{"approved_at": "2026-09-24T10:00:00Z"})
	part := scopedEntry("v1", "void_clawback", "pending", -50, map[string]any{"source_entry_id": "e1"})
	f.rows[commissionstypes.EntityCommissionEntry] = []map[string]any{sale, part}
	out, err := actionService(f, &fakeFinance{}, true).VoidCommissionEntries(scopedCtx("mgr"), VoidCommissionEntriesInput{IDs: []string{"e1"}, Reason: "wrong rep"})
	if err != nil || !out.Results[0].OK || part["status"] != "voided" {
		t.Fatalf("void = %+v, %v; clawback %v, want both voided", out, err, part["status"])
	}
}
