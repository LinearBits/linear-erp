package service

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/store"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestPostingDateParam_DateOnlyStaysCalendarDate(t *testing.T) {
	cases := []struct {
		in   time.Time
		want string
	}{
		{time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), "2026-10-01"},
		{time.Date(2026, 10, 1, 3, 30, 0, 0, time.UTC), "2026-10-01T03:30:00Z"},
		{time.Date(2026, 10, 1, 0, 0, 0, 0, time.FixedZone("x", -5*3600)), "2026-10-01T00:00:00-05:00"},
	}
	for _, tc := range cases {
		if got := postingDateParam(tc.in); got != tc.want {
			t.Fatalf("postingDateParam(%v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestPersistJournal_DraftWritesNoLedgerLines(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	finance := &stubFinanceRepo{}
	svc, ctx := newHookTestService(t, mock, finance)
	journal := &types.Journal{Status: "draft"}
	journal.TenantID, journal.CompanyID = "t1", "c1"
	lines := []types.TransactionLedger{{AccountID: "a1", Debit: 5}, {AccountID: "a2", Credit: 5}}
	if err := svc.persistJournal(ctx, journal, lines); err != nil {
		t.Fatal(err)
	}
	if finance.createdJournal == nil || len(finance.createdEntries) != 0 {
		t.Fatalf("draft must be saved without ledger lines, got %d lines", len(finance.createdEntries))
	}
}

type uniqueConflictOnceRepo struct {
	*stubFinanceRepo
	inserts int
	lookups int
}

func (r *uniqueConflictOnceRepo) GetJournalByDedupeKey(ctx context.Context, tenantID, companyID, key string) (*types.Journal, error) {
	r.lookups++
	if r.lookups == 1 {
		return nil, nil
	}
	return r.stubFinanceRepo.GetJournalByDedupeKey(ctx, tenantID, companyID, key)
}

func (r *uniqueConflictOnceRepo) CreateJournalWithEntries(ctx context.Context, j *types.Journal, entries []types.TransactionLedger) error {
	r.inserts++
	if r.inserts == 1 {
		return &pgconn.PgError{Code: "23505", ConstraintName: "ux_journals_dedupe_key"}
	}
	return r.stubFinanceRepo.CreateJournalWithEntries(ctx, j, entries)
}

func TestPersistJournal_UniqueDedupeReturnsExisting(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	existing := &types.Journal{BaseModel: store.BaseModel{ID: "j-existing"}, Status: "posted"}
	inner := &stubFinanceRepo{journalsByKey: map[string]*types.Journal{"invoice:inv-1": existing}}
	finance := &uniqueConflictOnceRepo{stubFinanceRepo: inner}
	svc, ctx := newHookTestService(t, mock, inner)
	svc.financeRepo = finance
	journal := &types.Journal{Status: "posted", DedupeKey: "invoice:inv-1"}
	journal.ID, journal.TenantID, journal.CompanyID = "j-new", "t1", "c1"
	lines := []types.TransactionLedger{{AccountID: "a1", Debit: 5}, {AccountID: "a2", Credit: 5}}
	if err := svc.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		return svc.persistJournal(txCtx, journal, lines)
	}); err != nil {
		t.Fatalf("journal posting retry: %v", err)
	}
	if journal.ID != "j-existing" {
		t.Fatalf("journal id = %q, want existing j-existing", journal.ID)
	}
	if finance.inserts != 1 {
		t.Fatalf("inserts = %d, want 1 conflict then reuse", finance.inserts)
	}
}

func TestGenericJournal_SystemPostingStatusIsOwnedBySourceDocument(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("JournalEntry", map[string]any{"id": "jp", "tenant_id": "t1", "company_id": "c1", "status": "posted",
		"reference_type": "payment", "reference_id": "pay-1", "is_auto_generated": true, "journal_date": "2026-03-01"})
	mock.Seed("JournalEntry", map[string]any{"id": "jm", "tenant_id": "t1", "company_id": "c1", "status": "posted",
		"journal_number": "MJ-9", "journal_date": "2026-03-01"})
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})

	if _, err := svc.Journals().Update(ctx, "jp", map[string]any{"status": "voided"}); err == nil {
		t.Fatal("voiding a payment's journal on the Journals page must be rejected")
	}
	mock.Seed("TransactionLedger", map[string]any{"id": "l1", "tenant_id": "t1", "company_id": "c1", "journal_id": "jm", "status": "posted"})
	if _, err := svc.Journals().Update(ctx, "jm", map[string]any{"status": "voided"}); err != nil {
		t.Fatalf("voiding a manual journal in an open period: %v", err)
	}
	if lines := ledgerLinesFor(t, ctx, mock, "jm"); len(lines) != 1 || lines[0]["status"] != "voided" {
		t.Fatalf("voided journal lines: %+v", lines)
	}
}

// A posted journal keeps its server-owned fields: clearing the dedupe key and
// the auto-generated flag would make a document's posting look manual, and
// voidable on the Journals page.
func TestGenericJournal_PostedJournalKeepsServerFields(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("JournalEntry", map[string]any{"id": "jp", "tenant_id": "t1", "company_id": "c1", "status": "posted",
		"journal_number": "JRN-000001", "dedupe_key": "invoice:inv-1", "is_auto_generated": true, "journal_date": "2026-03-01",
		"posted_by": "poster"})
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})

	if _, err := svc.Journals().Update(ctx, "jp", map[string]any{
		"dedupe_key": "", "is_auto_generated": false, "journal_number": "MINE-1", "posted_by": "someone-else", "notes": "checked",
	}); err != nil {
		t.Fatal(err)
	}
	stored, _ := mock.Get(ctx, "JournalEntry", "jp")
	if stored["dedupe_key"] != "invoice:inv-1" || stored["is_auto_generated"] != true ||
		stored["journal_number"] != "JRN-000001" || stored["posted_by"] != "poster" || stored["notes"] != "checked" {
		t.Fatalf("posted journal took client values for server fields: %+v", stored)
	}
	if _, err := svc.Journals().Update(ctx, "jp", map[string]any{"status": "voided"}); err == nil {
		t.Fatal("an invoice's journal must stay unvoidable on the Journals page")
	}
}

// Journals are numbered only by the server (the JRN- series, at posting): a
// client number on a draft is ignored.
func TestGenericJournal_NumberIsTheServers(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("JournalEntry", map[string]any{"id": "jd", "tenant_id": "t1", "company_id": "c1", "status": "draft"})
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})

	created, err := svc.Journals().Create(ctx, map[string]any{"journal_number": "JRN-000007", "status": "draft", "journal_date": "2026-03-10"})
	if err != nil {
		t.Fatal(err)
	}
	if stored, _ := mock.Get(ctx, "JournalEntry", crud.Stringify(created["id"])); stored["journal_number"] != nil {
		t.Fatalf("draft kept a client number: %+v", stored)
	}
	if _, err := svc.Journals().Update(ctx, "jd", map[string]any{"journal_number": "JRN-000008"}); err != nil {
		t.Fatal(err)
	}
	if stored, _ := mock.Get(ctx, "JournalEntry", "jd"); stored["journal_number"] != nil {
		t.Fatalf("draft took a client number: %+v", stored)
	}
	if !journalIsSystemPosting(map[string]any{"dedupe_key": "invoice:i1"}) || !journalIsSystemPosting(map[string]any{"is_auto_generated": true}) ||
		journalIsSystemPosting(map[string]any{"reference_type": "journal", "reference_id": "j1"}) {
		t.Fatal("journalIsSystemPosting classification")
	}
}

func TestApproveExpense_FailsWithoutAccrualAccounts(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Expense", map[string]any{"id": "exp-9", "tenant_id": "t1", "company_id": "c1", "amount": 20.0, "status": "pending"})
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{accountsByType: map[string]string{"general_expense": "acc-exp"}})
	if _, err := svc.ApproveExpense(ctx, types.ApproveExpenseRequest{ExpenseID: "exp-9"}); err == nil {
		t.Fatal("approval must fail when the expense cannot be accrued")
	}

	finance := &stubFinanceRepo{accountsByType: map[string]string{"general_expense": "acc-exp", "employee_payable": "acc-acc"}}
	mock2 := testutil.NewMockEntityRepository()
	mock2.Seed("Expense", map[string]any{"id": "exp-9", "tenant_id": "t1", "company_id": "c1", "amount": 20.0, "status": "pending"})
	svc2, ctx2 := newHookTestService(t, mock2, finance)
	if _, err := svc2.ApproveExpense(ctx2, types.ApproveExpenseRequest{ExpenseID: "exp-9"}); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if finance.createdJournal == nil || finance.createdJournal.ReferenceID != "exp-9" {
		t.Fatal("approval must post the accrual journal")
	}
}

func TestInvoiceDelete_OnlyUnjournaledDrafts(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Invoice", map[string]any{"id": "inv-d", "tenant_id": "t1", "company_id": "c1", "status": "draft", "invoice_number": "D1", "total": 10.0, "customer_id": "c"})
	mock.Seed("Invoice", map[string]any{"id": "inv-s", "tenant_id": "t1", "company_id": "c1", "status": "sent", "invoice_number": "S1", "total": 10.0, "customer_id": "c"})
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})
	if err := svc.Invoices().Delete(ctx, "inv-s"); err == nil {
		t.Fatal("deleting an issued invoice must be rejected")
	}
	if err := svc.Invoices().Delete(ctx, "inv-d"); err != nil {
		t.Fatalf("deleting a draft invoice: %v", err)
	}
}
