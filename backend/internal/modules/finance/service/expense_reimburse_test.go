package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// recordingPostPort stands in for the finance.post capability.
type recordingPostPort struct {
	plugincaps.FinancePostPort
	reqs   []plugincaps.JournalEntryRequest
	result *plugincaps.JournalPostResult
	err    error
}

func (p *recordingPostPort) PostJournalEntry(_ context.Context, req plugincaps.JournalEntryRequest) (plugincaps.JournalPostResult, error) {
	p.reqs = append(p.reqs, req)
	if p.err != nil {
		return plugincaps.JournalPostResult{}, p.err
	}
	if p.result != nil {
		return *p.result, nil
	}
	return plugincaps.JournalPostResult{Posted: true, EntryID: "je-pay"}, nil
}

func (p *recordingPostPort) GetAccount(context.Context, string, string) (map[string]any, error) {
	return nil, nil
}

// ledgerFinanceRepo also writes posted lines as TransactionLedger rows, as the
// real repository does.
type ledgerFinanceRepo struct {
	*stubFinanceRepo
	mock *testutil.MockEntityRepository
}

func (r *ledgerFinanceRepo) CreateJournalWithEntries(ctx context.Context, j *types.Journal, entries []types.TransactionLedger) error {
	for _, e := range entries {
		r.mock.Seed("TransactionLedger", map[string]any{
			"id": j.ID + "-" + e.AccountID, "tenant_id": j.TenantID, "company_id": j.CompanyID,
			"journal_id": j.ID, "account_id": e.AccountID, "debit": e.Debit, "credit": e.Credit,
		})
	}
	return r.stubFinanceRepo.CreateJournalWithEntries(ctx, j, entries)
}

func newReimburseTestService(t *testing.T, mock *testutil.MockEntityRepository, post plugincaps.FinancePostPort) (*DefaultService, *stubFinanceRepo, context.Context) {
	t.Helper()
	finance := accrualFinance()
	entityRepo := &stubEntityRepo{CRUDPort: crud.NewCRUDPort(mock), finance: finance}
	finance.entityRepo = entityRepo.CRUDPort
	reg := pluginkit.NewServiceRegistry()
	if post != nil {
		reg.Register(plugincaps.CapFinancePost, post)
	}
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: entityRepo, Registry: reg, EventBus: events.NewBus(), TxMgr: &stubFinanceTxManager{}}),
		&ledgerFinanceRepo{stubFinanceRepo: finance, mock: mock})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	return svc.(*DefaultService), finance, ctx
}

// approvedExpense seeds a pending expense and approves it, which accrues it
// (Dr acc-exp / Cr acc-acc).
func approvedExpense(t *testing.T, ctx context.Context, svc *DefaultService, mock *testutil.MockEntityRepository, id string, extra map[string]any) {
	t.Helper()
	row := map[string]any{"id": id, "tenant_id": "t1", "company_id": "c1", "amount": 40.0, "status": "pending"}
	for k, v := range extra {
		row[k] = v
	}
	mock.Seed("Expense", row)
	if _, err := svc.ApproveExpense(ctx, types.ApproveExpenseRequest{ExpenseID: id}); err != nil {
		t.Fatalf("approve %s: %v", id, err)
	}
}

func TestReimburseExpense_SettlesAccrualAndMarksPaid(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	post := &recordingPostPort{}
	svc, _, ctx := newReimburseTestService(t, mock, post)
	approvedExpense(t, ctx, svc, mock, "exp-1", nil)

	out, err := svc.ReimburseExpense(ctx, types.ReimburseExpenseRequest{ExpenseID: "exp-1", PaymentDate: "2026-06-15"})
	if err != nil {
		t.Fatalf("reimburse: %v", err)
	}
	if out["status"] != "paid" || out["journal_id"] != "je-pay" || out["amount"] != 40.0 {
		t.Fatalf("result = %+v", out)
	}
	if len(post.reqs) != 1 {
		t.Fatalf("postings = %d, want 1", len(post.reqs))
	}
	req := post.reqs[0]
	if req.DedupeKey != ExpenseReimbursementKey("exp-1") || req.CompanyID != "c1" || !req.Date.Equal(time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("posting = %+v", req)
	}
	if len(req.Lines) != 2 ||
		req.Lines[0].AccountID != "acc-acc" || req.Lines[0].Debit != 40 || req.Lines[0].Credit != 0 ||
		req.Lines[1].AccountID != defaultExpensePaymentAccount || req.Lines[1].Credit != 40 || req.Lines[1].Debit != 0 {
		t.Fatalf("lines = %+v; want Dr the accrued payable / Cr bank", req.Lines)
	}
	row := expenseStatus(t, ctx, mock, "exp-1")
	if row["status"] != "paid" || row["reimbursed_by_id"] != "u1" || row["paid_at"] == nil {
		t.Fatalf("expense after reimbursement = %+v", row)
	}

	again, err := svc.ReimburseExpense(ctx, types.ReimburseExpenseRequest{ExpenseID: "exp-1"})
	if err != nil || again["already_paid"] != true {
		t.Fatalf("second reimbursement = %+v, %v", again, err)
	}
	if len(post.reqs) != 1 {
		t.Fatal("a paid expense must not be paid again")
	}
}

func TestReimburseExpense_PaymentAccount(t *testing.T) {
	account := func(id, company, code, typ, subtype string, active bool) map[string]any {
		return map[string]any{"id": id, "tenant_id": "t1", "company_id": company, "account_code": code,
			"account_type": typ, "account_subtype": subtype, "is_active": active}
	}
	cases := []struct {
		name, ref, want string
	}{
		{name: "bank account by id", ref: "acc-bank", want: "acc-bank"},
		{name: "bank account by code", ref: "1010", want: "acc-bank"},
		{name: "petty cash", ref: "acc-petty", want: "acc-petty"},
		{name: "revenue account", ref: "acc-rev"},
		{name: "inactive cash account", ref: "acc-closed"},
		{name: "another company's bank", ref: "acc-other"},
		{name: "unknown account", ref: "9999"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := testutil.NewMockEntityRepository()
			mock.Seed("Account",
				account("acc-bank", "c1", "1010", "asset", "cash", true),
				account("acc-petty", "c1", "1020", "asset", "bank", true),
				account("acc-rev", "c1", "4000", "revenue", "sales_revenue", true),
				account("acc-closed", "c1", "1030", "asset", "cash", false),
				account("acc-other", "c2", "1011", "asset", "cash", true),
			)
			post := &recordingPostPort{}
			svc, _, ctx := newReimburseTestService(t, mock, post)
			approvedExpense(t, ctx, svc, mock, "exp-1", nil)

			_, err := svc.ReimburseExpense(ctx, types.ReimburseExpenseRequest{ExpenseID: "exp-1", PaymentAccountID: tc.ref})
			if tc.want == "" {
				if err == nil || !apperr.IsBadRequest(err) || len(post.reqs) != 0 {
					t.Fatalf("err = %v, postings = %d; want a refusal before posting", err, len(post.reqs))
				}
				if row := expenseStatus(t, ctx, mock, "exp-1"); row["status"] != "approved" {
					t.Fatalf("status = %v", row["status"])
				}
				return
			}
			if err != nil {
				t.Fatalf("reimburse: %v", err)
			}
			if got := post.reqs[0].Lines[1].AccountID; got != tc.want {
				t.Fatalf("credited %q, want %q", got, tc.want)
			}
		})
	}
}

func TestReimburseExpense_Refusals(t *testing.T) {
	cases := []struct {
		name    string
		seed    map[string]any // seeded as is (not approved through the service)
		approve map[string]any // approved through the service with these extra fields
		req     types.ReimburseExpenseRequest
		post    *recordingPostPort
		noPort  bool
		wantErr func(error) bool
	}{
		{name: "missing id", req: types.ReimburseExpenseRequest{}, wantErr: apperr.IsBadRequest},
		{name: "bad payment date", approve: map[string]any{}, req: types.ReimburseExpenseRequest{ExpenseID: "e", PaymentDate: "15/06/2026"}, wantErr: apperr.IsBadRequest},
		{name: "pending expense", seed: map[string]any{"status": "pending"}, req: types.ReimburseExpenseRequest{ExpenseID: "e"}, wantErr: apperr.IsBadRequest},
		{name: "rejected expense", seed: map[string]any{"status": "rejected"}, req: types.ReimburseExpenseRequest{ExpenseID: "e"}, wantErr: apperr.IsBadRequest},
		{name: "another company's expense", seed: map[string]any{"status": "approved", "company_id": "c2"}, req: types.ReimburseExpenseRequest{ExpenseID: "e"}, wantErr: apperr.IsNotFound},
		{name: "approved without an accrual", seed: map[string]any{"status": "approved"}, req: types.ReimburseExpenseRequest{ExpenseID: "e"}, wantErr: apperr.IsBadRequest},
		{name: "own expense", seed: map[string]any{"status": "approved", "created_by_id": "u1"}, req: types.ReimburseExpenseRequest{ExpenseID: "e"}, wantErr: apperr.IsForbidden},
		{
			name: "posting refused", approve: map[string]any{}, req: types.ReimburseExpenseRequest{ExpenseID: "e"},
			post:    &recordingPostPort{result: &plugincaps.JournalPostResult{ValidationErrors: []string{"period closed"}}},
			wantErr: apperr.IsBadRequest,
		},
		{
			name: "posting failed", approve: map[string]any{}, req: types.ReimburseExpenseRequest{ExpenseID: "e"},
			post:    &recordingPostPort{err: errors.New("db down")},
			wantErr: func(err error) bool { return err != nil && !apperr.IsClientStatus(err) },
		},
		{name: "finance posting unavailable", approve: map[string]any{}, noPort: true, req: types.ReimburseExpenseRequest{ExpenseID: "e"}, wantErr: func(err error) bool {
			return apperr.ToCode(err) == apperr.CodeServiceUnavailable
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := testutil.NewMockEntityRepository()
			post := tc.post
			if post == nil {
				post = &recordingPostPort{}
			}
			var port plugincaps.FinancePostPort = post
			if tc.noPort {
				port = nil
			}
			svc, _, ctx := newReimburseTestService(t, mock, port)
			switch {
			case tc.seed != nil:
				row := map[string]any{"id": "e", "tenant_id": "t1", "company_id": "c1", "amount": 40.0}
				for k, v := range tc.seed {
					row[k] = v
				}
				mock.Seed("Expense", row)
			case tc.approve != nil:
				approvedExpense(t, ctx, svc, mock, "e", tc.approve)
			}
			_, err := svc.ReimburseExpense(ctx, tc.req)
			if err == nil || !tc.wantErr(err) {
				t.Fatalf("err = %v", err)
			}
			if tc.seed != nil || tc.approve != nil {
				row, getErr := crud.NewCRUDPort(mock).Get(ctx, "Expense", "e")
				if getErr == nil && row["status"] == "paid" {
					t.Fatal("a refused reimbursement marked the expense paid")
				}
			}
		})
	}
}

func TestApproveExpense_RefusedWhenLatestRequestRejected(t *testing.T) {
	workflow := func(id, status, createdAt string) map[string]any {
		return map[string]any{"id": id, "tenant_id": "t1", "company_id": "c1", "entity_type": "expense", "entity_id": "e",
			"status": status, "created_at": createdAt}
	}
	cases := []struct {
		name      string
		workflows []map[string]any
		wantErr   bool
	}{
		{name: "no approval request"},
		{name: "latest approved", workflows: []map[string]any{
			workflow("aw-1", "rejected", "2026-06-01T10:00:00Z"), workflow("aw-2", "approved", "2026-06-02T10:00:00Z"),
		}},
		{name: "latest rejected", wantErr: true, workflows: []map[string]any{
			workflow("aw-2", "approved", "2026-06-01T10:00:00Z"), workflow("aw-1", "rejected", "2026-06-02T10:00:00Z"),
		}},
		{name: "another company's rejected request", workflows: []map[string]any{
			{"id": "aw-9", "tenant_id": "t1", "company_id": "c2", "entity_type": "expense", "entity_id": "e", "status": "rejected", "created_at": "2026-06-03T10:00:00Z"},
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := testutil.NewMockEntityRepository()
			mock.Seed("Expense", map[string]any{"id": "e", "tenant_id": "t1", "company_id": "c1", "amount": 40.0, "status": "pending"})
			if len(tc.workflows) > 0 {
				mock.Seed("ApprovalWorkflow", tc.workflows...)
			}
			svc, _, ctx := newReimburseTestService(t, mock, &recordingPostPort{})
			_, err := svc.ApproveExpense(ctx, types.ApproveExpenseRequest{ExpenseID: "e"})
			if tc.wantErr {
				if err == nil || !apperr.IsConflict(err) {
					t.Fatalf("err = %v, want a conflict", err)
				}
				if row := expenseStatus(t, ctx, mock, "e"); row["status"] != "pending" {
					t.Fatalf("status = %v", row["status"])
				}
				// Rejecting it (what the inbox decided) stays possible.
				if _, err := svc.RejectExpense(ctx, types.RejectExpenseRequest{ExpenseID: "e", Reason: "declined"}); err != nil {
					t.Fatalf("reject: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("approve: %v", err)
			}
		})
	}
}

func TestCancelExpense_AbandonsDraftAndPending(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Expense", map[string]any{"id": "e-draft", "tenant_id": "t1", "company_id": "c1", "amount": 12.0, "status": "draft", "created_by_id": "u1"})
	mock.Seed("Expense", map[string]any{"id": "e-pend", "tenant_id": "t1", "company_id": "c1", "amount": 12.0, "status": "pending", "created_by_id": "u1"})
	mock.Seed("ApprovalWorkflow", map[string]any{"id": "aw-1", "tenant_id": "t1", "company_id": "c1", "entity_type": "expense", "entity_id": "e-pend", "status": "pending"})
	mock.Seed("Expense", map[string]any{"id": "e-paid", "tenant_id": "t1", "company_id": "c1", "amount": 12.0, "status": "paid", "created_by_id": "u1"})
	svc, _, ctx := newReimburseTestService(t, mock, nil)
	out, err := svc.CancelExpense(ctx, types.CancelExpenseRequest{ExpenseID: "e-draft"})
	if err != nil || out["status"] != "cancelled" {
		t.Fatalf("cancel draft: %v %#v", err, out)
	}
	out, err = svc.CancelExpense(ctx, types.CancelExpenseRequest{ExpenseID: "e-pend"})
	if err != nil || out["status"] != "cancelled" {
		t.Fatalf("cancel pending: %v %#v", err, out)
	}
	wf, err := mock.Get(ctx, "ApprovalWorkflow", "aw-1")
	if err != nil || wf["status"] != "cancelled" {
		t.Fatalf("workflow = %#v err=%v", wf, err)
	}
	if _, err := svc.CancelExpense(ctx, types.CancelExpenseRequest{ExpenseID: "e-paid"}); err == nil {
		t.Fatal("a paid expense must not be cancelled")
	}
}

func TestProcessExpenseAccounting_AccruesApprovedOnly(t *testing.T) {
	for _, status := range []string{"draft", "pending", "rejected", "paid", "cancelled"} {
		mock := testutil.NewMockEntityRepository()
		mock.Seed("Expense", map[string]any{"id": "e", "tenant_id": "t1", "company_id": "c1", "amount": 40.0, "status": status})
		svc, finance, ctx := newReimburseTestService(t, mock, nil)
		if _, err := svc.ProcessExpenseAccounting(ctx, types.ProcessExpenseAccountingRequest{ExpenseID: "e"}); err == nil || !apperr.IsBadRequest(err) {
			t.Fatalf("%s: err = %v", status, err)
		}
		if finance.createdJournal != nil {
			t.Fatalf("%s: booked a journal", status)
		}
	}
}

func TestReimburseExpense_NeedsExpenseApprovalAuthority(t *testing.T) {
	reg := functions.NewRegistry()
	svc, _, _ := newReimburseTestService(t, testutil.NewMockEntityRepository(), nil)
	RegisterFunctions(reg, svc)
	want := map[string]string{
		"submitExpenseForApproval": plugincaps.ActionEdit,
		"cancelExpense":            plugincaps.ActionEdit,
		"approveExpense":           plugincaps.ActionApprove,
		"rejectExpense":            plugincaps.ActionApprove,
		"reimburseExpense":         plugincaps.ActionApprove,
	}
	for name, action := range want {
		p, ok := reg.GetPermission(name)
		if !ok || p.Resource != "expense" || p.Action != action {
			t.Fatalf("%s permission = %+v, %v; want expense:%s", name, p, ok, action)
		}
	}
	if reg.Has("processExpenseAccounting") {
		t.Fatal("processExpenseAccounting must not be callable: approveExpense accrues")
	}
}

// An expense has no number: its journals carry the receipt reference when one
// was recorded and otherwise none, so the general ledger shows the journal's
// number in its Reference column and not "Taxi to the bank".
func TestExpenseJournalReferenceIsTheReceiptNumberNotTheDescription(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	svc, finance, ctx := newReimburseTestService(t, mock, nil)
	approvedExpense(t, ctx, svc, mock, "e-taxi", map[string]any{"description": "Taxi to the bank"})
	j := finance.createdJournal
	if j == nil || j.ReferenceNumber != "" {
		t.Fatalf("journal reference = %+v, want none for an expense without a receipt number", j)
	}
	if j.Description != "Auto-generated journal for expense Taxi to the bank" {
		t.Fatalf("description = %q, want it to say what the expense was for", j.Description)
	}
	for _, line := range finance.createdEntries {
		if line.ReferenceNumber != "" {
			t.Fatalf("line reference = %q, want none (the repository stamps the journal number)", line.ReferenceNumber)
		}
	}
	approvedExpense(t, ctx, svc, mock, "e-rcpt", map[string]any{
		"description": "Stationery", "raw_payload": map[string]any{"reference_number": " RCPT-9 "}})
	if got := finance.createdJournal.ReferenceNumber; got != "RCPT-9" {
		t.Fatalf("journal reference = %q, want the receipt number", got)
	}
}

// An approved expense that will not be reimbursed is cancelled by reversing
// its accrual; before, it could neither be cancelled nor left unpaid cleanly.
func TestCancelExpense_ReversesTheAccrualOfAnApprovedExpense(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	svc, finance, ctx := newReimburseTestService(t, mock, nil)
	approvedExpense(t, ctx, svc, mock, "e-appr", map[string]any{"description": "Conference"})
	accrual := finance.createdJournal
	mock.Seed("JournalEntry", map[string]any{
		"id": accrual.ID, "tenant_id": "t1", "company_id": "c1", "status": "posted",
		"journal_type": "expense", "reference_type": "expense", "reference_id": "e-appr",
	})
	// Another document's journal that happens to carry the same reference id.
	mock.Seed("JournalEntry", map[string]any{
		"id": "j-invoice", "tenant_id": "t1", "company_id": "c1", "status": "posted",
		"journal_type": "sales", "reference_type": "invoice", "reference_id": "e-appr",
	})
	for _, side := range []string{"debit", "credit"} {
		mock.Seed("TransactionLedger", map[string]any{
			"id": "j-invoice-" + side, "tenant_id": "t1", "company_id": "c1",
			"journal_id": "j-invoice", "account_id": "acc-ar", side: 100.0,
		})
	}

	// Without the right to book expenses the accrual stays.
	if _, err := svc.CancelExpense(ctx, types.CancelExpenseRequest{ExpenseID: "e-appr"}); err == nil {
		t.Fatal("an approved expense was cancelled without expense approval permission")
	}
	svc.authz = allowAllAuthz{}
	out, err := svc.CancelExpense(ctx, types.CancelExpenseRequest{ExpenseID: "e-appr"})
	if err != nil || out["status"] != "cancelled" {
		t.Fatalf("cancel approved: %v %#v", err, out)
	}
	rev := finance.createdJournal
	if rev == accrual || rev.JournalType != "reversal" || rev.ReferenceID != "e-appr" || rev.TotalDebit != 40 {
		t.Fatalf("reversal = %+v", rev)
	}
	var debitPayable, creditExpense float64
	for _, line := range finance.createdEntries {
		switch line.AccountID {
		case "acc-acc":
			debitPayable += line.Debit
		case "acc-exp":
			creditExpense += line.Credit
		}
	}
	if debitPayable != 40 || creditExpense != 40 {
		t.Fatalf("reversal lines = %+v, want Dr payable 40 / Cr expense 40", finance.createdEntries)
	}
	if row := expenseStatus(t, ctx, mock, "e-appr"); row["status"] != "cancelled" {
		t.Fatalf("expense = %+v", row)
	}
	if j, _ := mock.Get(ctx, "JournalEntry", accrual.ID); j["status"] != "reversed" {
		t.Fatalf("accrual journal = %+v, want reversed", j)
	}
	if j, _ := mock.Get(ctx, "JournalEntry", "j-invoice"); j["status"] != "posted" {
		t.Fatalf("another document's journal = %+v, want it left posted", j)
	}
}
