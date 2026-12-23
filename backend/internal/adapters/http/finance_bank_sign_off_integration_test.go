//go:build integration

package http_test

import (
	"testing"

	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/google/uuid"
)

func (f *cashFixture) signOff(function string, change map[string]any, out any) error {
	req := map[string]any{"account_id": f.account("1010"), "statement_date": "2026-03-31", "period_start": "2026-03-01",
		"opening_balance": 500, "closing_balance": 780}
	for k, v := range change {
		if req[k] = v; v == nil {
			delete(req, k)
		}
	}
	return f.call(f.ctx, function, req, out)
}

// marchStatement books February and March on the bank account and matches
// March's statement: 500 at the start, 300 in, a 20 fee, 780 at the end. A
// cheque of 60 from February and one of 45 from March are not at the bank, and
// a receipt the bank has on 31 March is booked on 1 April.
func marchStatement(f *cashFixture) (lines []string, cheque string) {
	f.receive("1010", 560, "2026-02-10")
	cheque = f.receive("1010", -60, "2026-02-25")
	f.receive("1010", -45, "2026-03-28")
	booked := f.receive("1010", 200, "2026-03-05")
	late := f.receive("1010", 100, "2026-04-01")
	lines = []string{f.statement("1010", "2026-03-06", "Deposit", 200), f.statement("1010", "2026-03-15", "Fee", -20), f.statement("1010", "2026-03-31", "Transfer in", 100)}
	f.must("match", f.call(f.ctx, "matchBankStatementLine", map[string]any{"statement_line_id": lines[0], "ledger_id": booked}, nil))
	f.must("match a line booked later", f.call(f.ctx, "matchBankStatementLine", map[string]any{"statement_line_id": lines[2], "ledger_id": late}, nil))
	return lines, cheque
}

// A first statement signs off once each line is matched, the balances agree
// and the earlier cheque is named; the next one starts where it ended.
func TestBankSignOffChain(t *testing.T) {
	f := newCashFixture(t)
	lines, cheque := marchStatement(f)
	var p financetypes.BankSignOffPreview
	f.must("preview", f.signOff("getBankSignOff", map[string]any{"opening_balance": 560}, &p))
	if p.Ready || p.UnmatchedLines != 1 || p.ExpectedClosing != 840 || p.Previous != nil || len(p.Earlier) != 2 {
		t.Fatalf("preview = %+v", p)
	}
	if err := f.signOff("completeBankSignOff", map[string]any{"opening_balance": 560}, nil); !apperr.IsBadRequest(err) {
		t.Fatalf("signed off with an unmatched line: %v", err)
	}
	f.must("post the fee", f.call(f.ctx, "matchBankStatementLines", map[string]any{"statement_line_id": lines[1], "difference_account_id": "6700"}, nil))

	// The books say 635 on 31 March: 840 at the bank, less two cheques, less
	// what the bank has and the books got a day later.
	first := map[string]any{"opening_balance": 560, "closing_balance": 840}
	f.must("preview", f.signOff("getBankSignOff", first, &p))
	if p.Ready || p.BookBalance != 635 || p.OutstandingTotal != -145 || p.Difference != -60 {
		t.Fatalf("before naming the earlier cheque = %+v", p)
	}
	if err := f.signOff("completeBankSignOff", first, nil); !apperr.IsBadRequest(err) {
		t.Fatalf("signed off with a difference: %v", err)
	}
	first["earlier_ledger_ids"] = []string{cheque}
	if err := f.signOff("completeBankSignOff", map[string]any{"opening_balance": 560, "closing_balance": 841, "earlier_ledger_ids": []string{cheque}}, nil); !apperr.IsBadRequest(err) {
		t.Fatalf("signed off with a wrong closing balance: %v", err)
	}
	f.must("preview", f.signOff("getBankSignOff", first, &p))
	if !p.Ready || p.OutstandingTotal != -205 || len(p.Outstanding) != 3 || !p.Outstanding[2].Later || p.Outstanding[2].Amount != -100 {
		t.Fatalf("ready = %+v", p)
	}
	var march, again financetypes.BankSignOff
	f.must("complete", f.signOff("completeBankSignOff", first, &march))
	f.must("complete again", f.signOff("completeBankSignOff", first, &again))
	if march.ID == "" || again.ID != march.ID || march.BookBalance != 635 || len(march.Outstanding) != 3 || march.CompletedByID != "it-accountant" {
		t.Fatalf("completed = %+v, again %+v", march, again)
	}

	record, err := f.crud.Get(f.ctx, "BankSignOff", march.ID)
	f.must("open the record", err)
	if lines, ok := record["outstanding"].([]any); !ok || len(lines) != 3 {
		t.Fatalf("the record's outstanding lines = %T %v", record["outstanding"], record["outstanding"])
	}

	// Signed off: its lines stay as they are.
	for name, err := range map[string]error{
		"unmatch":                 f.call(f.ctx, "unmatchBankStatementLine", map[string]any{"statement_line_id": lines[0]}, nil),
		"remove":                  f.call(f.ctx, "removeBankStatementLines", map[string]any{"statement_line_ids": []string{lines[0]}}, nil),
		"another closing balance": f.signOff("completeBankSignOff", map[string]any{"closing_balance": 1}, nil),
	} {
		if !apperr.IsConflict(err) {
			t.Errorf("%s of a signed-off statement: %v", name, err)
		}
	}
	var journalID string
	f.must("journal", f.db.QueryRow(f.raw, `SELECT l.journal_id FROM transaction_ledgers l JOIN bank_statement_lines b ON b.ledger_id = l.id WHERE b.id = $1`, lines[0]).Scan(&journalID))
	if _, err := f.fin.Journals().Update(f.ctx, journalID, map[string]any{"status": "voided"}); !apperr.IsConflict(err) {
		t.Fatalf("voided a journal of a signed-off statement: %v", err)
	}
	var imported financetypes.ImportBankStatementResult
	f.must("import", f.call(f.ctx, "importBankStatement", map[string]any{"account_id": f.account("1010"), "lines": []any{
		map[string]any{"date": "2026-03-20", "description": "Late", "amount": 5}, map[string]any{"date": "2026-04-03", "description": "Cheque 9", "amount": -60}}}, &imported))
	if imported.Imported != 1 || imported.SignedOff != 1 {
		t.Fatalf("import over a signed-off period = %+v", imported)
	}
	if rec := f.reconciliation("1010", "2026-04-01", "2026-04-30"); rec.SignedOffTo != "2026-03-31" {
		t.Fatalf("signed off to = %q", rec.SignedOffTo)
	}

	// April starts from March. The February cheque comes in, and a receipt
	// back-dated to January since then is one more thing the bank has not seen.
	var april string
	f.must("april line", f.db.QueryRow(f.raw, `SELECT id FROM bank_statement_lines WHERE tenant_id = $1 AND statement_date = '2026-04-03'`, f.tenantID).Scan(&april))
	f.must("match the cheque", f.call(f.ctx, "matchBankStatementLine", map[string]any{"statement_line_id": april, "ledger_id": cheque}, nil))
	f.receive("1010", 7, "2026-01-15")
	next := map[string]any{"statement_date": "2026-04-30", "period_start": nil, "opening_balance": nil, "closing_balance": 780}
	f.must("preview April", f.signOff("getBankSignOff", next, &p))
	if !p.Ready || p.PeriodStart != "2026-04-01" || p.OpeningBalance != 840 || p.OutstandingTotal != -38 || p.BookBalance != 742 || len(p.Outstanding) != 2 {
		t.Fatalf("April = %+v", p)
	}
	var signed financetypes.BankSignOff
	f.must("complete April", f.signOff("completeBankSignOff", next, &signed))

	reopen := map[string]any{"sign_off_id": march.ID, "reason": "wrong match"}
	if err := f.call(f.ctx, "reopenBankSignOff", reopen, nil); !apperr.IsConflict(err) {
		t.Fatalf("reopened a sign-off with a later one: %v", err)
	}
	other := newCashFixture(t)
	reopen["sign_off_id"] = signed.ID
	if err := other.call(other.ctx, "reopenBankSignOff", reopen, nil); !apperr.IsNotFound(err) {
		t.Fatalf("another tenant reopened it: %v", err)
	}
	if err := f.call(f.as(f.tenantID, uuid.NewString(), "it-accountant"), "reopenBankSignOff", reopen, nil); err == nil {
		t.Fatal("another company reopened it")
	}
	if err := f.call(f.ctx, "reopenBankSignOff", map[string]any{"sign_off_id": signed.ID}, nil); !apperr.IsBadRequest(err) {
		t.Fatalf("reopened without a reason: %v", err)
	}
	f.must("reopen April", f.call(f.ctx, "reopenBankSignOff", reopen, nil))
	f.must("reopen April again", f.call(f.ctx, "reopenBankSignOff", reopen, nil))
	f.must("unmatch the cheque", f.call(f.ctx, "unmatchBankStatementLine", map[string]any{"statement_line_id": april}, nil))
	if err := f.signOff("completeBankSignOff", next, nil); !apperr.IsBadRequest(err) {
		t.Fatalf("signed off after unmatching: %v", err)
	}
	f.must("match the cheque again", f.call(f.ctx, "matchBankStatementLine", map[string]any{"statement_line_id": april, "ledger_id": cheque}, nil))
	f.must("complete April anew", f.signOff("completeBankSignOff", next, nil))

	rows, _, err := f.crud.List(f.ctx, "BankSignOff", map[string]any{"account_id": f.account("1010")}, 10, 0)
	f.must("list", err)
	if len(rows) != 3 {
		t.Fatalf("sign-offs listed = %d, want both completed and the reopened one", len(rows))
	}
	if rows, _, err := other.crud.List(other.ctx, "BankSignOff", map[string]any{}, 10, 0); err != nil || len(rows) != 0 {
		t.Fatalf("another tenant's list = %+v, %v", rows, err)
	}
	if n := f.count(`SELECT COUNT(*) FROM audit_logs WHERE tenant_id = $1 AND entity_type = 'BankSignOff'`, f.tenantID); n != 4 {
		t.Fatalf("audit rows = %d, want one per change", n)
	}
	f.balanced()
}

// A payment voided in a later month was outstanding when the statement ended,
// and is nothing once its reversal is in the books too.
func TestBankSignOffOfVoidedPayment(t *testing.T) {
	f := newCashFixture(t)
	var trf financetypes.FundTransfer
	f.must("transfer", f.call(f.ctx, "transferFunds", map[string]any{"from_account_id": "1010", "to_account_id": "1000",
		"amount": 50, "date": "2026-03-10", "idempotency_key": "k"}, &trf))
	f.lockPeriod("March", "2026-03-01", "2026-03-31")
	f.must("void", f.call(f.ctx, "voidFundTransfer", map[string]any{"transfer_id": trf.ID, "reason": "not sent"}, nil))
	zero := map[string]any{"opening_balance": 0, "closing_balance": 0}
	var p financetypes.BankSignOffPreview
	f.must("March", f.signOff("completeBankSignOff", zero, nil))
	f.must("preview", f.signOff("getBankSignOff", map[string]any{"statement_date": "2026-12-21", "closing_balance": 0}, &p))
	if !p.Ready || p.BookBalance != -50 || p.OutstandingTotal != -50 {
		t.Fatalf("after the void = %+v", p)
	}
	var march financetypes.BankSignOff
	f.must("March again", f.signOff("completeBankSignOff", zero, &march))
	if len(march.Outstanding) != 1 || march.OutstandingTotal != -50 {
		t.Fatalf("March = %+v", march)
	}
}

// Two people sign the same statement off, and one unmatches a line of it, at
// the same moment: one sign-off, and never one whose lines are not matched.
func TestBankSignOffConcurrently(t *testing.T) {
	f := newCashFixture(t)
	ledger, line := f.receive("1010", 280, "2026-03-05"), f.statement("1010", "2026-03-05", "Deposit", 280)
	match := map[string]any{"statement_line_id": line, "ledger_id": ledger}
	f.must("match", f.call(f.ctx, "matchBankStatementLine", match, nil))
	complete := map[string]any{"opening_balance": 0, "closing_balance": 280}
	for _, err := range f.atOnce(4, func(int) error { return f.signOff("completeBankSignOff", complete, nil) }) {
		if err != nil && !apperr.IsConflict(err) {
			t.Errorf("signing off at once: %v", err)
		}
	}
	if n := f.count(`SELECT COUNT(*) FROM bank_sign_offs WHERE tenant_id = $1`, f.tenantID); n != 1 {
		t.Fatalf("sign-offs = %d, want one", n)
	}
	for i := 0; i < 5; i++ {
		f.must("reopen", f.call(f.ctx, "reopenBankSignOff", map[string]any{"sign_off_id": f.lastSignOff(), "reason": "again"}, nil))
		if err := f.call(f.ctx, "matchBankStatementLine", match, nil); err != nil {
			t.Fatalf("match: %v", err)
		}
		errs := f.atOnce(2, func(i int) error {
			if i == 0 {
				return f.signOff("completeBankSignOff", complete, nil)
			}
			return f.call(f.ctx, "unmatchBankStatementLine", map[string]any{"statement_line_id": line}, nil)
		})
		signed := f.count(`SELECT COUNT(*) FROM bank_sign_offs WHERE tenant_id = $1 AND status = 'completed'`, f.tenantID)
		matched := f.count(`SELECT COUNT(*) FROM bank_statement_lines WHERE id = $1 AND ledger_id IS NOT NULL`, line)
		if signed != matched || errs[0] == nil && errs[1] == nil {
			t.Fatalf("round %d: signed off %d with %d matched lines, errors %v", i, signed, matched, errs)
		}
		if signed == 0 {
			f.must("match", f.call(f.ctx, "matchBankStatementLine", match, nil))
			f.must("sign off", f.signOff("completeBankSignOff", complete, nil))
		}
	}
}

func (f *cashFixture) lastSignOff() string {
	f.t.Helper()
	var id string
	f.must("last sign-off", f.db.QueryRow(f.raw, `SELECT id FROM bank_sign_offs WHERE tenant_id = $1 AND status = 'completed' ORDER BY statement_date DESC LIMIT 1`, f.tenantID).Scan(&id))
	return id
}
