package service

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	commissionstypes "github.com/LinearBits/linear-erp/internal/modules/commissions/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

type fakeFinance struct {
	plugincaps.FinancePostPort
	posted []plugincaps.JournalEntryRequest
	refuse bool
}

func (f *fakeFinance) PostJournalEntry(_ context.Context, req plugincaps.JournalEntryRequest) (plugincaps.JournalPostResult, error) {
	if f.refuse {
		return plugincaps.JournalPostResult{Posted: false, ValidationErrors: []string{"period closed"}}, nil
	}
	f.posted = append(f.posted, req)
	return plugincaps.JournalPostResult{Posted: true, EntryID: "je-" + req.DedupeKey}, nil
}

type fakeAuthz struct {
	authztest.DenyAll
	manager bool
}

func (a fakeAuthz) CheckPermissionWithLimits(context.Context, string, string) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{CanApproveOrders: a.manager}, nil
}

func actionService(f *fakeCRUD, fin *fakeFinance, manager bool) *Service {
	svc := testService(f)
	svc.financePost = fin
	svc.authz = fakeAuthz{manager: manager}
	return svc
}

func scopedEntry(id, typ, status string, amount float64, extra map[string]any) map[string]any {
	extra2 := map[string]any{"tenant_id": "t1", "company_id": "c1", "employee_id": "emp-2"}
	for k, v := range extra {
		extra2[k] = v
	}
	return entry(id, typ, status, amount, extra2)
}

func employees() []map[string]any {
	return []map[string]any{{"id": "emp-1", "user_id": "mgr"}, {"id": "emp-2", "user_id": "u2"}}
}

type wantLine struct {
	account       string
	debit, credit float64
}

func assertJournal(t *testing.T, j plugincaps.JournalEntryRequest, dedupe string, lines ...wantLine) {
	t.Helper()
	if j.DedupeKey != dedupe || j.CompanyID != "c1" {
		t.Fatalf("journal dedupe/company = %q/%q, want %q/c1", j.DedupeKey, j.CompanyID, dedupe)
	}
	if len(j.Lines) != len(lines) {
		t.Fatalf("lines = %+v, want %+v", j.Lines, lines)
	}
	for i, l := range lines {
		got := j.Lines[i]
		if got.AccountID != l.account || got.Debit != l.debit || got.Credit != l.credit {
			t.Fatalf("line %d = %+v, want %+v", i, got, l)
		}
	}
}

func TestApproveCommissionEntries(t *testing.T) {
	cases := []struct {
		name       string
		row        map[string]any
		refuse     bool
		wantOK     bool
		wantDone   bool
		wantErr    string
		wantLines  []wantLine
		wantStatus string
	}{
		{"positive entry accrues expense to payable", scopedEntry("e1", "sale", "pending", 10, nil), false, true, false, "",
			[]wantLine{{acctCommissionExpense, 10, 0}, {acctCommissionsPayable, 0, 10}}, "approved"},
		{"negative clawback posts the reverse", scopedEntry("e1", "return_clawback", "pending", -4, nil), false, true, false, "",
			[]wantLine{{acctCommissionsPayable, 4, 0}, {acctCommissionExpense, 0, 4}}, "approved"},
		{"non-pending status cannot be approved", scopedEntry("e1", "", "active", 3, nil), false, false, false, "only a pending", nil, "active"},
		{"own commission by user id is refused", scopedEntry("e1", "sale", "pending", 10, map[string]any{"employee_id": "mgr"}), false, false, false, "own commission", nil, "pending"},
		{"own commission via employee record is refused", scopedEntry("e1", "sale", "pending", 10, map[string]any{"employee_id": "emp-1"}), false, false, false, "own commission", nil, "pending"},
		{"manual adjustment by its author is refused", scopedEntry("e1", "manual", "pending", 10, map[string]any{"created_by_id": "mgr"}), false, false, false, "author", nil, "pending"},
		{"replay on approved is a no-op", scopedEntry("e1", "sale", "approved", 10, map[string]any{"approved_at": "2026-09-24T10:00:00Z"}), false, true, true, "", nil, "approved"},
		{"paid entry cannot be approved", scopedEntry("e1", "sale", "paid", 10, nil), false, false, false, "only a pending", nil, "paid"},
		{"journal refusal fails the entry", scopedEntry("e1", "sale", "pending", 10, nil), true, false, false, "period closed", nil, "pending"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeCRUD()
			f.rows["Employee"] = employees()
			f.rows[commissionstypes.EntityCommissionEntry] = []map[string]any{tc.row}
			fin := &fakeFinance{refuse: tc.refuse}
			out, err := actionService(f, fin, true).ApproveCommissionEntries(scopedCtx("mgr"), CommissionEntriesInput{IDs: []string{"e1", " e1 "}})
			if err != nil {
				t.Fatal(err)
			}
			if len(out.Results) != 1 {
				t.Fatalf("ids not deduped: %+v", out.Results)
			}
			res := out.Results[0]
			if res.OK != tc.wantOK || res.AlreadyDone != tc.wantDone || !strings.Contains(res.Error, tc.wantErr) {
				t.Fatalf("result %+v, want ok=%v done=%v err~%q", res, tc.wantOK, tc.wantDone, tc.wantErr)
			}
			if tc.row["status"] != tc.wantStatus {
				t.Fatalf("status = %v, want %v", tc.row["status"], tc.wantStatus)
			}
			if tc.wantLines == nil {
				if len(fin.posted) != 0 {
					t.Fatalf("unexpected journal %+v", fin.posted)
				}
				return
			}
			if len(fin.posted) != 1 {
				t.Fatalf("posted %+v", fin.posted)
			}
			assertJournal(t, fin.posted[0], "commission-approve:e1", tc.wantLines...)
			if tc.row["approved_by"] != "mgr" || tc.row["approved_at"] == nil {
				t.Fatalf("approval not recorded: %+v", tc.row)
			}
		})
	}
}

func TestApproveRefusesSessionEmployeeAndNonManager(t *testing.T) {
	f := newFakeCRUD()
	f.rows[commissionstypes.EntityCommissionEntry] = []map[string]any{scopedEntry("e1", "sale", "pending", 10, nil)}
	fin := &fakeFinance{}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "mgr", EmployeeID: "emp-2"})
	out, err := actionService(f, fin, true).ApproveCommissionEntries(ctx, CommissionEntriesInput{IDs: []string{"e1"}})
	if err != nil || out.Failed != 1 || !strings.Contains(out.Results[0].Error, "own commission") {
		t.Fatalf("session employee approving own entry: %+v %v", out, err)
	}
	for _, fn := range []func(*Service) error{
		func(s *Service) error {
			_, err := s.ApproveCommissionEntries(scopedCtx("cashier"), CommissionEntriesInput{IDs: []string{"e1"}})
			return err
		},
		func(s *Service) error {
			_, err := s.MarkCommissionEntriesPaid(scopedCtx("cashier"), MarkCommissionEntriesPaidInput{IDs: []string{"e1"}, PaymentMethod: "cash"})
			return err
		},
		func(s *Service) error {
			_, err := s.VoidCommissionEntries(scopedCtx("cashier"), VoidCommissionEntriesInput{IDs: []string{"e1"}, Reason: "x"})
			return err
		},
	} {
		if err := fn(actionService(f, fin, false)); err == nil || !strings.Contains(err.Error(), "manager") {
			t.Fatalf("non-manager must be refused, got %v", err)
		}
	}
	if len(fin.posted) != 0 || f.rows[commissionstypes.EntityCommissionEntry][0]["status"] != "pending" {
		t.Fatal("refused action changed state")
	}
}

func TestMarkCommissionEntriesPaid(t *testing.T) {
	approvedAt := map[string]any{"approved_at": "2026-09-24T10:00:00Z"}
	cases := []struct {
		name     string
		row      map[string]any
		method   string
		wantOK   bool
		wantDone bool
		journals map[string][]wantLine
	}{
		{"cash pays from the drawer", scopedEntry("e1", "sale", "approved", 10, approvedAt), "cash", true, false, map[string][]wantLine{
			"commission-pay:e1": {{acctCommissionsPayable, 10, 0}, {acctPOSCash, 0, 10}},
		}},
		{"bank pays from the bank", scopedEntry("e1", "sale", "approved", 10, approvedAt), "Bank", true, false, map[string][]wantLine{
			"commission-pay:e1": {{acctCommissionsPayable, 10, 0}, {acctBank, 0, 10}},
		}},
		{"negative entry recovers into cash", scopedEntry("e1", "void_clawback", "approved", -6, approvedAt), "cash", true, false, map[string][]wantLine{
			"commission-pay:e1": {{acctPOSCash, 6, 0}, {acctCommissionsPayable, 0, 6}},
		}},
		{"replay on paid is a no-op", scopedEntry("e1", "sale", "paid", 10, approvedAt), "cash", true, true, nil},
		{"pending must be approved first", scopedEntry("e1", "sale", "pending", 10, nil), "cash", false, false, nil},
		{"own commission cannot be paid", scopedEntry("e1", "sale", "approved", 10, map[string]any{"employee_id": "emp-1", "approved_at": "x"}), "cash", false, false, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeCRUD()
			f.rows["Employee"] = employees()
			f.rows[commissionstypes.EntityCommissionEntry] = []map[string]any{tc.row}
			fin := &fakeFinance{}
			out, err := actionService(f, fin, true).MarkCommissionEntriesPaid(scopedCtx("mgr"),
				MarkCommissionEntriesPaidInput{IDs: []string{"e1"}, PaymentMethod: tc.method, Reference: "TRX-9"})
			if err != nil {
				t.Fatal(err)
			}
			res := out.Results[0]
			if res.OK != tc.wantOK || res.AlreadyDone != tc.wantDone {
				t.Fatalf("result %+v", res)
			}
			if len(fin.posted) != len(tc.journals) {
				t.Fatalf("posted %+v, want %d journals", fin.posted, len(tc.journals))
			}
			for _, j := range fin.posted {
				assertJournal(t, j, j.DedupeKey, tc.journals[j.DedupeKey]...)
			}
			if tc.wantOK && !tc.wantDone {
				if fin.posted[len(fin.posted)-1].DedupeKey != "commission-pay:e1" {
					t.Fatal("accrual must be posted before the payment")
				}
				if tc.row["status"] != "paid" || tc.row["paid_by"] != "mgr" || tc.row["payment_method"] != strings.ToLower(tc.method) || tc.row["payment_reference"] != "TRX-9" {
					t.Fatalf("payment not recorded: %+v", tc.row)
				}
			}
		})
	}
	if _, err := actionService(newFakeCRUD(), &fakeFinance{}, true).MarkCommissionEntriesPaid(scopedCtx("mgr"),
		MarkCommissionEntriesPaidInput{IDs: []string{"e1"}, PaymentMethod: "card"}); err == nil {
		t.Fatal("unknown payment method must be rejected")
	}
}

// A negative manual adjustment is paid in the same payout as commission that
// covers it, whatever order the request names them in. Paid alone, or with
// too little, it would book money coming back from the employee: it is
// refused and waits, approved, for a later payout.
func TestPayNegativeAdjustmentWithTheCommissionItComesOff(t *testing.T) {
	approvedAt := map[string]any{"approved_at": "2026-09-24T10:00:00Z"}
	pay := func(rows []map[string]any, ids ...string) (CommissionEntriesActionResult, *fakeFinance) {
		t.Helper()
		f := newFakeCRUD()
		f.rows["Employee"] = employees()
		f.rows[commissionstypes.EntityCommissionEntry] = rows
		fin := &fakeFinance{}
		out, err := actionService(f, fin, true).MarkCommissionEntriesPaid(scopedCtx("mgr"),
			MarkCommissionEntriesPaidInput{IDs: ids, PaymentMethod: "cash"})
		if err != nil {
			t.Fatal(err)
		}
		return out, fin
	}

	// Alone, even with approved commission left unpaid; or with too little.
	for _, ids := range [][]string{{"adj"}, {"adj", "small"}} {
		adj := scopedEntry("adj", "manual", "approved", -15, approvedAt)
		sale := scopedEntry("sale", "sale", "approved", 100, approvedAt)
		small := scopedEntry("small", "sale", "approved", 10, approvedAt)
		out, fin := pay([]map[string]any{adj, sale, small}, ids...)
		if res := out.Results[0]; res.ID != "adj" || res.OK || adj["status"] != "approved" {
			t.Fatalf("%v: adjustment result %+v, status %v; want refused and left approved", ids, res, adj["status"])
		}
		for _, j := range fin.posted {
			if j.DedupeKey == "commission-pay:adj" {
				t.Fatalf("%v: the refused adjustment posted a journal", ids)
			}
		}
	}

	// With commission that covers it, named before or after it.
	for _, ids := range [][]string{{"sale", "adj"}, {"adj", "sale"}} {
		adj := scopedEntry("adj", "manual", "approved", -15, approvedAt)
		sale := scopedEntry("sale", "sale", "approved", 100, approvedAt)
		out, fin := pay([]map[string]any{sale, adj}, ids...)
		if out.Failed != 0 || adj["status"] != "paid" || out.Results[0].ID != ids[0] {
			t.Fatalf("%v: results %+v, adjustment %v", ids, out.Results, adj["status"])
		}
		for _, j := range fin.posted {
			if j.DedupeKey == "commission-pay:adj" {
				assertJournal(t, j, j.DedupeKey, wantLine{acctPOSCash, 15, 0}, wantLine{acctCommissionsPayable, 0, 15})
			}
		}
	}

	// Another employee's commission does not cover it.
	adj := scopedEntry("adj", "manual", "approved", -15, approvedAt)
	others := scopedEntry("other", "sale", "approved", 100, map[string]any{"employee_id": "emp-3", "approved_at": "x"})
	if out, _ := pay([]map[string]any{adj, others}, "other", "adj"); out.Results[1].OK {
		t.Fatalf("adjustment covered by another employee's commission: %+v", out.Results)
	}
}

func TestVoidCommissionEntries(t *testing.T) {
	cases := []struct {
		name      string
		row       map[string]any
		wantOK    bool
		wantLines []wantLine
	}{
		{"approved entry reverses its accrual", scopedEntry("e1", "sale", "approved", 10, map[string]any{"approved_at": "2026-09-24T10:00:00Z"}), true,
			[]wantLine{{acctCommissionsPayable, 10, 0}, {acctCommissionExpense, 0, 10}}},
		{"approved clawback reverses the other way", scopedEntry("e1", "return_clawback", "approved", -4, map[string]any{"approved_at": "2026-09-24T10:00:00Z"}), true,
			[]wantLine{{acctCommissionExpense, 4, 0}, {acctCommissionsPayable, 0, 4}}},
		{"pending entry posts nothing", scopedEntry("e1", "sale", "pending", 10, nil), true, nil},
		{"paid entry is refused", scopedEntry("e1", "sale", "paid", 10, nil), false, nil},
		{"an entry payroll is paying is refused", scopedEntry("e1", "sale", "approved", 10, map[string]any{"payroll_item_id": "p1"}), false, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeCRUD()
			f.rows["Employee"] = employees()
			f.rows[commissionstypes.EntityCommissionEntry] = []map[string]any{tc.row}
			fin := &fakeFinance{}
			svc := actionService(f, fin, true)
			out, err := svc.VoidCommissionEntries(scopedCtx("mgr"), VoidCommissionEntriesInput{IDs: []string{"e1"}, Reason: "wrong rep"})
			if err != nil {
				t.Fatal(err)
			}
			if out.Results[0].OK != tc.wantOK {
				t.Fatalf("result %+v", out.Results[0])
			}
			if len(tc.wantLines) == 0 {
				if len(fin.posted) != 0 {
					t.Fatalf("unexpected journal %+v", fin.posted)
				}
			} else {
				if len(fin.posted) != 1 {
					t.Fatalf("posted %+v", fin.posted)
				}
				assertJournal(t, fin.posted[0], "commission-void:e1", tc.wantLines...)
			}
			if tc.wantOK && (tc.row["status"] != "voided" || tc.row["void_reason"] != "wrong rep") {
				t.Fatalf("not voided: %+v", tc.row)
			}
			// Replay is a no-op.
			if tc.wantOK {
				before := len(fin.posted)
				out, _ = svc.VoidCommissionEntries(scopedCtx("mgr"), VoidCommissionEntriesInput{IDs: []string{"e1"}, Reason: "again"})
				if !out.Results[0].AlreadyDone || len(fin.posted) != before {
					t.Fatalf("replay not a no-op: %+v", out.Results[0])
				}
			}
		})
	}
	if _, err := actionService(newFakeCRUD(), &fakeFinance{}, true).VoidCommissionEntries(scopedCtx("mgr"), VoidCommissionEntriesInput{IDs: []string{"e1"}}); err == nil {
		t.Fatal("reason is required")
	}
}

func TestSaleVoidReversesApprovedAccrual(t *testing.T) {
	f := newFakeCRUD()
	f.rows[commissionstypes.EntityCommissionEntry] = []map[string]any{
		scopedEntry("appr", "sale", "approved", 10, map[string]any{"approved_at": "2026-09-24T10:00:00Z"}),
		scopedEntry("pend", "sale", "pending", 4, map[string]any{"employee_id": "u3"}),
	}
	fin := &fakeFinance{}
	evt := events.Event{Type: events.SaleVoided, TenantID: "t1", CompanyID: "c1", EntityID: "sale-1"}
	if err := actionService(f, fin, false).onSaleVoided(context.Background(), evt); err != nil {
		t.Fatal(err)
	}
	if len(fin.posted) != 1 {
		t.Fatalf("posted %+v", fin.posted)
	}
	assertJournal(t, fin.posted[0], "commission-void:appr", wantLine{acctCommissionsPayable, 10, 0}, wantLine{acctCommissionExpense, 0, 10})
	if f.updated["appr"]["status"] != "voided" || f.updated["pend"]["status"] != "voided" {
		t.Fatalf("entries not voided: %+v", f.updated)
	}
	// A journal refusal fails the event so the outbox redelivers.
	f.rows[commissionstypes.EntityCommissionEntry][0]["status"] = "approved"
	f.rows[commissionstypes.EntityCommissionEntry][0]["voided"] = false
	if err := actionService(f, &fakeFinance{refuse: true}, false).onSaleVoided(context.Background(), evt); err == nil {
		t.Fatal("refused reversal must fail the void")
	}
}

func TestGiftCardLinesExcludedFromBase(t *testing.T) {
	withLogic(t, logicinvoke.ResolveResult{}, false)
	cases := []struct {
		name      string
		items     []map[string]any
		wantBase  float64
		wantEntry bool
	}{
		{"gift card lines by product type and flag are excluded", []map[string]any{
			{"id": "i1", "product_id": "p-shirt", "line_total": 100.0},
			{"id": "i2", "product_id": "p-gift", "line_total": 30.0},
			{"id": "i3", "product_id": "p-other", "line_total": 20.0, "raw_payload": map[string]any{"is_gift_card": true}},
		}, 100, true},
		{"gift card only sale earns nothing", []map[string]any{
			{"id": "i2", "product_id": "p-gift", "line_total": 150.0},
		}, 0, false},
		{"no gift cards keeps the full base", []map[string]any{
			{"id": "i1", "product_id": "p-shirt", "line_total": 150.0},
		}, 150, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeCRUD()
			f.rows[commissionstypes.EntityCommissionRule] = []map[string]any{rule("r", map[string]any{"rate_percent": 10.0})}
			f.rows["Product"] = []map[string]any{
				{"id": "p-shirt", "tenant_id": "t1", "company_id": "c1", "product_type": "standard"},
				{"id": "p-gift", "tenant_id": "t1", "company_id": "c1", "product_type": "gift_card", "sku": "SYS-GIFT-CARD"},
				{"id": "p-other", "tenant_id": "t1", "company_id": "c1", "product_type": "standard"},
			}
			for _, it := range tc.items {
				it["tenant_id"], it["company_id"], it["sale_id"] = "t1", "c1", "sale-1"
				f.rows["SaleItem"] = append(f.rows["SaleItem"], it)
			}
			err := testService(f).onSaleCreated(context.Background(), saleEvent(map[string]any{"employee_id": "u1", "net_amount": 150.0}))
			if err != nil {
				t.Fatal(err)
			}
			if !tc.wantEntry {
				if len(f.created) != 0 {
					t.Fatalf("gift card sale created %+v", f.created)
				}
				return
			}
			if len(f.created) != 1 || f.created[0]["commission_base"] != tc.wantBase || f.created[0]["commission_amount"] != tc.wantBase/10 {
				t.Fatalf("created %+v, want base %v", f.created, tc.wantBase)
			}
		})
	}
}

func TestReturnClawbackIgnoresGiftCardLines(t *testing.T) {
	f := newFakeCRUD()
	f.rows["Product"] = []map[string]any{
		{"id": "p-shirt", "tenant_id": "t1", "company_id": "c1", "product_type": "standard"},
		{"id": "p-gift", "tenant_id": "t1", "company_id": "c1", "product_type": "gift_card"},
	}
	f.rows["Return"] = []map[string]any{
		{"id": "ret-1", "tenant_id": "t1", "company_id": "c1", "sale_id": "sale-1", "subtotal": 80.0, "items": []any{
			map[string]any{"product_id": "p-shirt", "subtotal": 50.0},
			map[string]any{"product_id": "p-gift", "subtotal": 30.0},
		}},
		{"id": "ret-2", "tenant_id": "t1", "company_id": "c1", "sale_id": "sale-1", "subtotal": 30.0, "items": []any{
			map[string]any{"product_id": "p-gift", "subtotal": 30.0},
		}},
	}
	f.rows[commissionstypes.EntityCommissionEntry] = []map[string]any{
		scopedEntry("a", "sale", "paid", 10, map[string]any{"commission_base": 100.0}),
	}
	svc := testService(f)
	for _, id := range []string{"ret-1", "ret-2"} {
		evt := events.Event{Type: events.ReturnCompleted, TenantID: "t1", CompanyID: "c1", EntityID: id}
		if err := svc.onReturnCompleted(context.Background(), evt); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.created) != 1 || f.created[0]["commission_amount"] != -5.0 || f.created[0]["return_id"] != "ret-1" {
		t.Fatalf("clawbacks %+v, want one of -5 for ret-1", f.created)
	}
}

func TestGenericUpdateCannotDriveLifecycle(t *testing.T) {
	approved := scopedEntry("e1", "sale", "approved", 10, map[string]any{"approved_at": "2026-09-24T10:00:00Z", "approved_by": "mgr"})
	pending := scopedEntry("e2", "manual", "pending", 10, nil)
	cases := []struct {
		name     string
		existing map[string]any
		patch    map[string]any
		wantErr  bool
	}{
		{"pending to approved is refused", pending, map[string]any{"status": "approved"}, true},
		{"pending to paid is refused", pending, map[string]any{"status": "paid"}, true},
		{"approved back to pending is refused", approved, map[string]any{"status": "pending"}, true},
		{"approved to voided is refused (reversal needed)", approved, map[string]any{"status": "voided"}, true},
		{"approved entry employee is locked", approved, map[string]any{"employee_id": "emp-9"}, true},
		{"pending to voided is refused", pending, map[string]any{"status": "voided"}, true},
		{"approved entry description is editable", approved, map[string]any{"description": "note"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeCRUD()
			f.rows["Employee"] = employees()
			doc := map[string]any{}
			for k, v := range tc.existing {
				doc[k] = v
			}
			for k, v := range tc.patch {
				doc[k] = v
			}
			doc["approved_by"] = "forged"
			err := testService(f).checkEntryUpdate(scopedCtx("mgr"), tc.existing, doc)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if doc["approved_by"] != tc.existing["approved_by"] {
				t.Fatalf("approved_by not pinned: %v", doc["approved_by"])
			}
		})
	}
	data := map[string]any{"employee_id": "emp-2", "commission_amount": 5.0, "adjustment_reason": "bonus", "paid_at": "2026-01-01", "approved_by": "x"}
	if err := testService(newFakeCRUD()).PrepareManualEntryCreate(scopedCtx("mgr"), data); err != nil {
		t.Fatal(err)
	}
	if _, ok := data["paid_at"]; ok {
		t.Fatalf("lifecycle fields not stripped on create: %+v", data)
	}
}

func TestGuardEntryDelete(t *testing.T) {
	f := newFakeCRUD()
	f.rows[commissionstypes.EntityCommissionEntry] = []map[string]any{
		scopedEntry("p", "manual", "pending", 1, nil),
		scopedEntry("a", "sale", "approved", 1, nil),
		scopedEntry("d", "sale", "paid", 1, nil),
	}
	svc := testService(f)
	for id, wantErr := range map[string]bool{"p": false, "a": true, "d": true} {
		if err := svc.GuardEntryDelete(scopedCtx("mgr"), id); (err != nil) != wantErr {
			t.Fatalf("%s: err = %v, wantErr %v", id, err, wantErr)
		}
	}
}

// A refused entry reports the refusal itself, not the transaction wrapping.
func TestEntryActionErrorMessageIsTheRefusal(t *testing.T) {
	wrapped := fmt.Errorf("transaction failed: %w", apperr.Forbidden("a manual commission adjustment must be approved by someone other than its author"))
	if got := errorMessage(wrapped); got != "a manual commission adjustment must be approved by someone other than its author" {
		t.Fatalf("errorMessage = %q", got)
	}
}
