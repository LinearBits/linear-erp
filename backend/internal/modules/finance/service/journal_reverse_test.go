package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func seedPostedJournal(mock *testutil.MockEntityRepository, id string, extra map[string]any) {
	j := map[string]any{"id": id, "tenant_id": "t1", "company_id": "c1", "status": "posted", "journal_number": "JRN-000001",
		"journal_date": "2026-09-01", "reference_type": "manual"}
	for k, v := range extra {
		j[k] = v
	}
	mock.Seed("JournalEntry", j)
	mock.Seed("TransactionLedger", map[string]any{"id": id + "-l1", "tenant_id": "t1", "company_id": "c1", "journal_id": id, "account_id": "a1", "debit": 100.0, "credit": 0.0})
	mock.Seed("TransactionLedger", map[string]any{"id": id + "-l2", "tenant_id": "t1", "company_id": "c1", "journal_id": id, "account_id": "a2", "debit": 0.0, "credit": 100.0})
}

// Reversing posts a mirror entry and marks the original reversed; both stay
// in the ledger, and a second reversal returns the first.
func TestReverseJournal(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedHookAccounts(mock)
	seedPostedJournal(mock, "j1", nil)
	finance := &stubFinanceRepo{}
	svc, ctx := newHookTestService(t, mock, finance)

	res, err := svc.ReverseJournal(ctx, types.ReverseJournalRequest{JournalID: "j1", ReversalDate: "2026-09-20", Reason: "wrong account"})
	if err != nil {
		t.Fatal(err)
	}
	rev := finance.createdJournal
	if rev == nil || rev.DedupeKey != "journal_reversal:j1" || rev.ReferenceType != "journal" || rev.ReferenceID != "j1" || rev.JournalDate.Format("2006-01-02") != "2026-09-20" {
		t.Fatalf("reversal = %+v", rev)
	}
	net := entriesByAccount(finance.createdEntries)
	if net["a1"] != -100 || net["a2"] != 100 {
		t.Fatalf("reversal lines = %+v", net)
	}
	orig, _ := crud.NewCRUDPort(mock).Get(ctx, "JournalEntry", "j1")
	if orig["status"] != "reversed" {
		t.Fatalf("original status = %v", orig["status"])
	}

	again, err := svc.ReverseJournal(ctx, types.ReverseJournalRequest{JournalID: "j1"})
	if err != nil || again.JournalID != res.JournalID {
		t.Fatalf("second reversal = %+v, %v; want the first %s", again, err, res.JournalID)
	}

	// A reversed journal is immutable and cannot be relabelled by an edit.
	if _, err := svc.Journals().Update(ctx, "j1", map[string]any{"status": "posted"}); err == nil {
		t.Fatal("a reversed journal must not be reopened")
	}
}

func TestReverseJournal_Refusals(t *testing.T) {
	cases := []struct {
		name    string
		journal map[string]any
		date    string
		check   func(error) bool
	}{
		{"draft", map[string]any{"status": "draft"}, "", apperr.IsBadRequest},
		{"system journal", map[string]any{"reference_type": "invoice", "is_auto_generated": true}, "", apperr.IsConflict},
		{"before its own date", nil, "2026-08-01", apperr.IsBadRequest},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			mock := testutil.NewMockEntityRepository()
			seedHookAccounts(mock)
			seedPostedJournal(mock, "j1", c.journal)
			svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})
			_, err := svc.ReverseJournal(ctx, types.ReverseJournalRequest{JournalID: "j1", ReversalDate: c.date})
			if err == nil || !c.check(err) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

// Marking a journal reversed without its reversing entry is refused.
func TestGenericJournal_ReversedOnlyThroughReverseJournal(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedHookAccounts(mock)
	seedPostedJournal(mock, "j1", nil)
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})
	if _, err := svc.Journals().Update(ctx, "j1", map[string]any{"status": "reversed"}); err == nil || !apperr.IsConflict(err) {
		t.Fatalf("err = %v, want forbidden", err)
	}
}

// A journal voided by its status carries the void stamps; nothing else sets them.
func TestJournalNormalizeUpdateStampsAVoid(t *testing.T) {
	svc := &DefaultService{}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u-owner"})
	patch := map[string]any{"status": "Voided", "void_reason": "entered twice", "voided_by_id": "someone-else"}
	if err := svc.journalNormalizeUpdate(ctx, patch); err != nil {
		t.Fatal(err)
	}
	if patch["voided"] != true || patch["voided_by_id"] != "u-owner" || patch["voided_at"] == nil || patch["void_reason"] != "entered twice" {
		t.Fatalf("void patch = %+v", patch)
	}
	edit := map[string]any{"description": "Rent", "voided": true, "voided_at": "2026-01-01", "voided_by_id": "x"}
	if err := svc.journalNormalizeUpdate(ctx, edit); err != nil {
		t.Fatal(err)
	}
	if len(edit) != 1 || edit["description"] != "Rent" {
		t.Fatalf("a client set the void stamps without voiding: %+v", edit)
	}
}
