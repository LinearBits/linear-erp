package service

import (
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestMarkOffsetLines(t *testing.T) {
	earlier := []types.BankLedgerLine{
		{LedgerID: "paid", DocumentID: "payment-1", Amount: 100.10},
		{LedgerID: "cheque", DocumentID: "payment-2", Amount: -40},
	}
	lines := []types.BankLedgerLine{
		{LedgerID: "void", DocumentID: "payment-1", Amount: -100.10},
		{LedgerID: "part", DocumentID: "payment-3", Amount: 30},
		{LedgerID: "part-back", DocumentID: "payment-3", Amount: -10},
		{LedgerID: "bounced", DocumentID: "payment-4", Amount: 9, MatchedLineID: "statement"},
		{LedgerID: "bounced-back", DocumentID: "payment-4", Amount: -9},
		{LedgerID: "nothing", DocumentID: "payment-5", Amount: 0},
	}
	markOffsetLines(2, earlier, lines)
	var offset []string
	for _, l := range append(earlier, lines...) {
		if l.Offset {
			offset = append(offset, l.LedgerID)
		}
	}
	if got := strings.Join(offset, ","); got != "paid,void" {
		t.Fatalf("offset lines = %s, want a payment and its void only", got)
	}
}

// Lines that cancel out are not what a bank paid.
func TestSuggestBankMatchesSkipsOffsetLines(t *testing.T) {
	statement := []types.BankStatementLine{{ID: "s", StatementDate: day("2026-09-10"), Amount: 100}}
	ledger := []types.BankLedgerLine{
		{LedgerID: "voided", Date: day("2026-09-10"), Amount: 100, Offset: true},
		{LedgerID: "real", Date: day("2026-09-12"), Amount: 100},
	}
	if got := suggestBankMatches(statement, ledger, 2); len(got) != 1 || got[0].LedgerID != "real" {
		t.Fatalf("suggestions = %+v", got)
	}
}

func TestMatchBankStatementLinesRepeated(t *testing.T) {
	svc, ctx, repo := newReconciliationReviewService(t)
	repo.line.LedgerID = "ledger"
	out, err := svc.MatchBankStatementLines(ctx, types.MatchBankStatementLinesRequest{StatementLineID: "statement", LedgerIDs: []string{" ledger ", "ledger", ""}})
	if err != nil || len(out.Matches) != 1 || len(repo.writes) != 0 {
		t.Fatalf("the same match again = %+v, %v, writes %v", out, err, repo.writes)
	}
	for name, req := range map[string]types.MatchBankStatementLinesRequest{
		"other lines": {StatementLineID: "statement", LedgerIDs: []string{"ledger", "more"}},
		"no lines":    {StatementLineID: "statement", DifferenceAccountID: "fees"},
	} {
		if _, err := svc.MatchBankStatementLines(ctx, req); !apperr.IsConflict(err) {
			t.Errorf("%s: %v, want a conflict", name, err)
		}
	}
	for name, req := range map[string]types.MatchBankStatementLinesRequest{
		"no statement line": {LedgerIDs: []string{"ledger"}},
		"nothing chosen":    {StatementLineID: "statement", LedgerIDs: []string{" "}},
	} {
		if _, err := svc.MatchBankStatementLines(ctx, req); !apperr.IsBadRequest(err) {
			t.Errorf("%s: %v, want a refusal", name, err)
		}
	}
}

func TestReconciledAccountsAreStatementAccounts(t *testing.T) {
	for _, c := range []struct {
		accountType, subtype string
		want                 bool
	}{
		{"asset", "cash", true}, {"asset", "bank", true}, {"liability", "credit_card", true},
		{"asset", "card_clearing", false}, {"asset", "cash_in_transit", false}, {"asset", "credit_card", false}, {"expense", "cash", false},
	} {
		if got := reconciledAccounts.has(map[string]any{"account_type": c.accountType, "account_subtype": c.subtype}); got != c.want {
			t.Errorf("%s %s: %v", c.accountType, c.subtype, got)
		}
	}
}
