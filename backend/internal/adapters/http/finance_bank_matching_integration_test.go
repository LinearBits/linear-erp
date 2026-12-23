//go:build integration

package http_test

import (
	"testing"

	"github.com/google/uuid"

	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// One bank transfer for two receipts, less the bank's fee: the match posts the
// fee, its lines add up to the statement line, and unmatching takes the fee
// back.
func TestMatchStatementLineToManyWithFee(t *testing.T) {
	f := newCashFixture(t)
	a, b := f.receive("1010", 600, "2026-03-02"), f.receive("1010", 400, "2026-03-03")
	line := f.statement("1010", "2026-03-04", "Customer batch", 985)
	match := map[string]any{"statement_line_id": line, "ledger_ids": []string{a, b}}

	if err := f.call(f.ctx, "matchBankStatementLines", match, nil); !apperr.IsBadRequest(err) {
		t.Fatalf("a match that does not add up: %v", err)
	}
	for name, account := range map[string]string{"own money": "1000", "receivables": "1100", "payables": "2000", "unknown": uuid.NewString()} {
		match["difference_account_id"] = account
		if err := f.call(f.ctx, "matchBankStatementLines", match, nil); !apperr.IsBadRequest(err) {
			t.Errorf("the difference posted to %s: %v", name, err)
		}
	}
	f.wantBalance("refused matches", "1010", 1000)

	match["difference_account_id"], match["difference_note"] = f.account("6700"), "Transfer fee"
	var matched, again financetypes.BankStatementLine
	f.must("match", f.call(f.ctx, "matchBankStatementLines", match, &matched))
	total := 0.0
	for _, m := range matched.Matches {
		total += m.Amount
	}
	if len(matched.Matches) != 3 || total != 985 || !matched.Matches[2].Difference || matched.Matches[2].Amount != -15 || matched.LedgerID != a {
		t.Fatalf("match = %+v", matched)
	}
	f.wantBalance("matched", "1010", 985)
	f.wantBalance("matched", "6700", 15)
	f.must("the same match again", f.call(f.ctx, "matchBankStatementLines", match, &again))
	if len(again.Matches) != 3 {
		t.Fatalf("repeated match = %+v", again)
	}
	f.wantBalance("the same match again", "6700", 15)
	if err := f.call(f.ctx, "matchBankStatementLines", map[string]any{"statement_line_id": line, "ledger_ids": []string{a}}, nil); !apperr.IsConflict(err) {
		t.Fatalf("another match of a matched line: %v", err)
	}
	other := f.statement("1010", "2026-03-05", "Single", 400)
	if err := f.call(f.ctx, "matchBankStatementLine", map[string]any{"statement_line_id": other, "ledger_id": b}, nil); !apperr.IsConflict(err) {
		t.Fatalf("a ledger line of another match: %v", err)
	}
	rec := f.reconciliation("1010", "2026-03-01", "2026-03-31")
	if rec.UnmatchedLedger != 0 || rec.UnmatchedStatement != 400 || len(rec.StatementLines[0].Matches) != 3 || len(rec.Suggestions) != 0 {
		t.Fatalf("reconciliation = %+v", rec)
	}

	f.must("unmatch", f.call(f.ctx, "unmatchBankStatementLine", map[string]any{"statement_line_id": line}, nil))
	f.must("unmatch again", f.call(f.ctx, "unmatchBankStatementLine", map[string]any{"statement_line_id": line}, nil))
	f.wantBalance("unmatched", "1010", 1000)
	f.wantBalance("unmatched", "6700", 0)
	rec = f.reconciliation("1010", "2026-03-01", "2026-03-31")
	if rec.UnmatchedLedger != 1000 || len(rec.LedgerLines) != 4 {
		t.Fatalf("after unmatching = %+v", rec)
	}
	for _, l := range rec.LedgerLines {
		if wantOffset := l.LedgerID != a && l.LedgerID != b; l.Offset != wantOffset {
			t.Errorf("line %s of %v: offset = %v", l.JournalNumber, l.Amount, l.Offset)
		}
	}
	f.must("match once more", f.call(f.ctx, "matchBankStatementLines", match, nil))
	f.wantBalance("matched once more", "6700", 15)
	f.balanced()
}

// Interest and fees the books never had: the statement line posts itself.
func TestPostStatementLine(t *testing.T) {
	f := newCashFixture(t)
	card := f.addAccount("2060", "Company Visa", "liability", "credit_card")
	interest := f.statement("1010", "2026-03-31", "Interest", 3.2)
	fee := f.statement("2060", "2026-03-20", "Card fee", -12)
	if err := f.call(f.ctx, "matchBankStatementLines", map[string]any{"statement_line_id": interest}, nil); !apperr.IsBadRequest(err) {
		t.Fatalf("neither lines nor an account: %v", err)
	}
	f.must("post interest", f.call(f.ctx, "matchBankStatementLines", map[string]any{"statement_line_id": interest, "difference_account_id": "4900"}, nil))
	f.must("post card fee", f.call(f.ctx, "matchBankStatementLines", map[string]any{"statement_line_id": fee, "difference_account_id": "6700"}, nil))
	f.wantBalance("interest", "1010", 3.2)
	f.wantBalance("interest", "4900", -3.2)
	f.wantBalance("card fee", "2060", -12)
	if rec := f.reconciliation("2060", "2026-03-01", "2026-03-31"); rec.AccountID != card || rec.BookBalance != -12 || rec.UnmatchedLedger != 0 {
		t.Fatalf("card reconciliation = %+v", rec)
	}

	f.lockPeriod("January", "2026-01-01", "2026-01-31")
	late := f.statement("1010", "2026-01-31", "Interest", 1)
	if err := f.call(f.ctx, "matchBankStatementLines", map[string]any{"statement_line_id": late, "difference_account_id": "4900"}, nil); err == nil {
		t.Fatal("a difference posted into a locked period")
	}
	if n := f.count(`SELECT COUNT(*) FROM bank_statement_matches WHERE tenant_id = $1 AND statement_line_id = $2`, f.tenantID, late); n != 0 {
		t.Fatalf("the refused match left %d rows", n)
	}
	f.balanced()
}

// Two people match at the same moment: a ledger line goes to one statement
// line, and a statement line posts its fee once.
func TestMatchStatementLinesConcurrently(t *testing.T) {
	f := newCashFixture(t)
	ledger := f.receive("1010", 50, "2026-03-02")
	lines := []string{f.statement("1010", "2026-03-02", "One", 50), f.statement("1010", "2026-03-02", "Two", 50)}
	won := 0
	for _, err := range f.atOnce(2, func(i int) error {
		return f.call(f.ctx, "matchBankStatementLines", map[string]any{"statement_line_id": lines[i], "ledger_ids": []string{ledger}}, nil)
	}) {
		if err == nil {
			won++
		} else if !apperr.IsConflict(err) {
			t.Errorf("the loser: %v", err)
		}
	}
	if won != 1 {
		t.Fatalf("%d statement lines took one ledger line", won)
	}
	fee := f.statement("1010", "2026-03-03", "Fee", -2)
	for _, err := range f.atOnce(4, func(int) error {
		return f.call(f.ctx, "matchBankStatementLines", map[string]any{"statement_line_id": fee, "difference_account_id": "6700"}, nil)
	}) {
		f.must("post the fee at once", err)
	}
	f.wantBalance("the fee", "6700", 2)
	f.balanced()
}

// A cheque of last month is there to match, and lines imported by mistake go.
func TestEarlierLinesAndRemovedStatementLines(t *testing.T) {
	f := newCashFixture(t)
	cheque := f.receive("1010", -80, "2026-02-26")
	line, wrong := f.statement("1010", "2026-03-02", "Cheque 14", -80), f.statement("1010", "2026-03-09", "Not ours", 7)
	rec := f.reconciliation("1010", "2026-03-01", "2026-03-31")
	if len(rec.LedgerLines) != 0 || len(rec.EarlierLines) != 1 || len(rec.Suggestions) != 1 || rec.Suggestions[0].LedgerID != cheque {
		t.Fatalf("reconciliation = %+v", rec)
	}
	f.must("match the cheque", f.call(f.ctx, "matchBankStatementLine", map[string]any{"statement_line_id": line, "ledger_id": cheque}, nil))
	if rec = f.reconciliation("1010", "2026-03-01", "2026-03-31"); len(rec.EarlierLines) != 0 {
		t.Fatalf("a matched line is still carried: %+v", rec.EarlierLines)
	}

	remove := map[string]any{"statement_line_ids": []string{wrong, line}}
	if err := f.call(f.ctx, "removeBankStatementLines", remove, nil); !apperr.IsConflict(err) {
		t.Fatalf("removed a matched line: %v", err)
	}
	if n := f.count(`SELECT COUNT(*) FROM bank_statement_lines WHERE tenant_id = $1`, f.tenantID); n != 2 {
		t.Fatalf("the refused removal left %d lines", n)
	}
	other := newCashFixture(t)
	remove["statement_line_ids"] = []string{wrong}
	if err := other.call(other.ctx, "removeBankStatementLines", remove, nil); !apperr.IsConflict(err) {
		t.Fatalf("another tenant removed the line: %v", err)
	}
	if err := other.call(other.ctx, "matchBankStatementLines", map[string]any{"statement_line_id": wrong, "difference_account_id": "6700"}, nil); !apperr.IsNotFound(err) {
		t.Fatalf("another tenant matched the line: %v", err)
	}
	f.must("remove", f.call(f.ctx, "removeBankStatementLines", remove, nil))
	if rec = f.reconciliation("1010", "2026-03-01", "2026-03-31"); len(rec.StatementLines) != 1 {
		t.Fatalf("after removing = %+v", rec.StatementLines)
	}
}

// The processor pays ten card sales less a refund and its fee: card clearing
// comes back to zero, the fee is an expense, and the bank line is matched.
func TestSettleCardClearing(t *testing.T) {
	f := newCashFixture(t)
	var sales []string
	for i := 0; i < 10; i++ {
		sales = append(sales, f.receive("1030", 100, "2026-03-02"))
	}
	refund, later := f.receive("1030", -50, "2026-03-03"), f.receive("1030", 70, "2026-03-04")
	list := func() financetypes.UnsettledCardSales {
		t.Helper()
		var out financetypes.UnsettledCardSales
		f.must("unsettled", f.call(f.ctx, "getUnsettledCardSales", map[string]any{"from": "2026-03-01", "to": "2026-03-31"}, &out))
		return out
	}
	if got := list(); len(got.Lines) != 12 || got.Total != 1020 {
		t.Fatalf("unsettled = %+v", got)
	}
	line := f.statement("1010", "2026-03-04", "ACME PAYMENTS", 926.25)
	settle := map[string]any{"statement_line_id": line, "ledger_ids": append(append([]string{}, sales...), refund), "idempotency_key": "payout-1"}

	other := newCashFixture(t)
	if err := other.call(other.ctx, "settleCardClearing", settle, nil); !apperr.IsNotFound(err) {
		t.Fatalf("another tenant settles: %v", err)
	}
	if err := f.call(f.ctx, "settleCardClearing", map[string]any{"statement_line_id": line, "ledger_ids": sales[:3], "idempotency_key": "short"}, nil); !apperr.IsBadRequest(err) {
		t.Fatalf("a payout larger than its sales: %v", err)
	}
	if err := f.call(f.ctx, "settleCardClearing", map[string]any{"statement_line_id": line, "ledger_ids": []string{f.receive("1010", 1000, "2026-03-01")}, "idempotency_key": "bank"}, nil); err == nil {
		t.Fatal("a bank line was settled as a card sale")
	}
	var trf, again financetypes.FundTransfer
	f.must("settle", f.call(f.ctx, "settleCardClearing", settle, &trf))
	if trf.Kind != "card_settlement" || trf.Amount != 926.25 || trf.FeeAmount != 23.75 || trf.ToAccountID != f.account("1010") {
		t.Fatalf("payout = %+v", trf)
	}
	f.must("settle again", f.call(f.ctx, "settleCardClearing", settle, &again))
	if again.ID != trf.ID || !again.AlreadyRecorded {
		t.Fatalf("a repeated payout = %+v", again)
	}
	f.wantBalance("settled", "1030", 70)
	f.wantBalance("settled", "6700", 23.75)
	f.wantBalance("settled", "1010", 1926.25)
	if got := list(); len(got.Lines) != 1 || got.Lines[0].LedgerID != later {
		t.Fatalf("still unsettled = %+v", got)
	}
	rec := f.reconciliation("1010", "2026-03-01", "2026-03-31")
	if len(rec.StatementLines[0].Matches) != 1 || rec.UnmatchedStatement != 0 {
		t.Fatalf("the bank line is not matched: %+v", rec.StatementLines)
	}
	settle["idempotency_key"] = "payout-2"
	if err := f.call(f.ctx, "settleCardClearing", settle, nil); !apperr.IsConflict(err) {
		t.Fatalf("settled twice: %v", err)
	}

	f.must("void", f.call(f.ctx, "voidFundTransfer", map[string]any{"transfer_id": trf.ID, "reason": "wrong day"}, nil))
	f.wantBalance("voided", "1030", 1020)
	f.wantBalance("voided", "6700", 0)
	if got := list(); len(got.Lines) != 12 || got.Total != 1020 {
		t.Fatalf("after voiding = %+v", got)
	}
	if rec = f.reconciliation("1010", "2026-03-01", "2026-03-31"); rec.UnmatchedStatement != 926.25 || rec.UnmatchedLedger != 1000 {
		t.Fatalf("after voiding = %+v", rec)
	}
	byHand := map[string]any{"bank_account_id": "1010", "received_amount": 65, "date": "2026-03-05", "ledger_ids": []string{later}, "idempotency_key": "by-hand"}
	f.must("settle into the bank", f.call(f.ctx, "settleCardClearing", byHand, &trf))
	byHand["bank_account_id"] = "1000"
	if err := f.call(f.ctx, "settleCardClearing", byHand, nil); !apperr.IsConflict(err) {
		t.Fatalf("the key of a payout into another account: %v", err)
	}
	byHand["bank_account_id"] = "1010"
	for field, value := range map[string]any{"ledger_ids": []string{refund}, "date": "2026-03-06", "fee_account_id": "6500"} {
		if err := f.call(f.ctx, "settleCardClearing", with(byHand, field, value), nil); !apperr.IsConflict(err) {
			t.Fatalf("the key of a payout with another %s: %v", field, err)
		}
	}
	f.must("the same payout sent again", f.call(f.ctx, "settleCardClearing", byHand, &trf))
	f.must("void", f.call(f.ctx, "voidFundTransfer", map[string]any{"transfer_id": trf.ID, "reason": "a test of the key"}, nil))
	settle["idempotency_key"] = "payout-3"
	won := 0
	for _, err := range f.atOnce(3, func(i int) error {
		req := map[string]any{"bank_account_id": "1010", "received_amount": 940, "date": "2026-03-04", "ledger_ids": settle["ledger_ids"], "idempotency_key": uuid.NewString()}
		return f.call(f.ctx, "settleCardClearing", req, nil)
	}) {
		if err == nil {
			won++
		} else if !apperr.IsConflict(err) {
			t.Errorf("the loser: %v", err)
		}
	}
	if won != 1 {
		t.Fatalf("%d payouts settled the same sales", won)
	}
	f.wantBalance("settled without a statement", "1030", 70)
	f.balanced()
}

// A manual journal voided after it was matched frees its statement line and
// takes back the fee posted with it.
func TestVoidedJournalFreesItsStatementLine(t *testing.T) {
	f := newCashFixture(t)
	ledger := f.receive("1010", 20, "2026-03-02")
	line := f.statement("1010", "2026-03-02", "Deposit", 19)
	f.must("match", f.call(f.ctx, "matchBankStatementLines", map[string]any{"statement_line_id": line, "ledger_ids": []string{ledger}, "difference_account_id": "6700"}, nil))
	var journalID string
	f.must("journal", f.db.QueryRow(f.raw, `SELECT journal_id FROM transaction_ledgers WHERE id = $1`, ledger).Scan(&journalID))
	_, err := f.fin.Journals().Update(f.ctx, journalID, map[string]any{"status": "voided"})
	f.must("void the journal", err)
	f.wantBalance("voided", "1010", 0)
	f.wantBalance("voided", "6700", 0)
	if n := f.count(`SELECT COUNT(*) FROM bank_statement_lines WHERE id = $1 AND ledger_id IS NULL`, line); n != 1 {
		t.Fatal("the statement line is still matched to a voided journal")
	}
	f.balanced()
}
