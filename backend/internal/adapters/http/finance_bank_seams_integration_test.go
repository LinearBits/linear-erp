//go:build integration

package http_test

import (
	"testing"

	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// bankLine imports one statement line into an account and matches it to the
// journal's line there.
func (f openingFixture) bankLine(account, day, description string, value float64, journalID string) string {
	f.t.Helper()
	f.mustCall("importBankStatement", map[string]any{"account_id": f.account(account), "lines": []any{
		map[string]any{"date": day, "description": description, "amount": value},
	}})
	var line, ledger string
	f.must("statement line", f.db.QueryRow(f.ctx, `SELECT id FROM bank_statement_lines WHERE tenant_id = $1 AND description = $2`, f.tenantID, description).Scan(&line))
	f.must("ledger line", f.db.QueryRow(f.ctx, `SELECT id FROM transaction_ledgers WHERE tenant_id = $1 AND journal_id = $2 AND account_id = $3`, f.tenantID, journalID, f.account(account)).Scan(&ledger))
	f.mustCall("matchBankStatementLine", map[string]any{"statement_line_id": line, "ledger_id": ledger})
	return line
}

func (f openingFixture) paymentJournal(paymentID string, reversal bool) string {
	f.t.Helper()
	var id string
	f.must("payment journal", f.db.QueryRow(f.ctx, `SELECT id FROM journals WHERE tenant_id = $1 AND reference_id = $2 AND (lower(COALESCE(journal_type, '')) = 'reversal') = $3`, f.tenantID, paymentID, reversal).Scan(&id))
	return id
}

func (f openingFixture) wantTrialBalanced(step, day string) {
	f.t.Helper()
	if out := f.mustCall("getTrialBalance", map[string]any{"date_to": day}); out["is_balanced"] != true {
		f.t.Fatalf("%s: the trial balance to %s does not balance: %+v", step, day, out)
	}
}

// A customer's debt from the old books is received into a named account,
// matched on that account's statement and signed off. The cheque then
// bounces: the debt is open again, January stays signed off, and February
// takes the bank's own entry for it and agrees with the books.
func TestOpeningInvoicePaidMatchedSignedOffAndBounced(t *testing.T) {
	f := newOpeningFixture(t, permissiveIntegrationAuthPort{})
	f.post(openingBooks())
	savings, err := f.fin.Accounts().Create(f.ctx, map[string]any{"account_code": "1015", "account_name": "Savings account", "account_type": "asset", "account_subtype": "cash", "is_active": true})
	f.must("savings", err)
	docs := f.openingInvoices()
	invoice, bill := crud.Stringify(docs["INV-000007"]["id"]), crud.Stringify(docs["SUP-55"]["id"])

	receipt, err := f.fin.Payments().Create(f.ctx, map[string]any{
		"payment_type": "receipt", "customer_id": f.customer, "reference_type": "invoice", "reference_id": invoice, "status": "completed",
		"amount": 1000.0, "payment_method": "cheque", "payment_account_id": "1015", "paid_at": "2026-01-10T00:00:00Z",
	})
	f.must("receive the old debt", err)
	paid, err := f.fin.Payments().Create(f.ctx, map[string]any{
		"payment_type": "disbursement", "supplier_id": f.supplier, "reference_type": "invoice", "reference_id": bill, "status": "completed",
		"amount": 600.0, "payment_method": "bank_transfer", "paid_at": "2026-01-12T00:00:00Z",
	})
	f.must("pay the old bill", err)
	receiptID := crud.Stringify(receipt["id"])
	f.bankLine("1015", "2026-01-11", "Cheque in", 1000, f.paymentJournal(receiptID, false))
	f.bankLine("1010", "2026-01-13", "Old Supplier", -600, f.paymentJournal(crud.Stringify(paid["id"]), false))
	f.wantBooks("settled", "2026-01-31", map[string]float64{"1010": 4400, "1015": 1000, "1100": 300, "2000": 0})
	f.wantReconciled("settled", "2026-01-31")

	signOff := func(account string, change map[string]any) map[string]any {
		req := map[string]any{"account_id": f.account(account), "statement_date": "2026-01-31", "period_start": "2026-01-01"}
		for k, v := range change {
			req[k] = v
		}
		return req
	}
	f.mustCall("completeBankSignOff", signOff("1015", map[string]any{"opening_balance": 0, "closing_balance": 1000}))
	f.mustCall("completeBankSignOff", signOff("1010", map[string]any{"opening_balance": 5000, "closing_balance": 4400}))

	_, err = f.fin.VoidPaymentAccounting(f.ctx, financetypes.VoidPaymentAccountingRequest{PaymentID: receiptID, Reason: "the cheque bounced"})
	f.must("bounce", err)
	if row := f.get("Invoice", invoice); amount(row, "balance_due") != 1000 || row["status"] == "paid" {
		t.Fatalf("the bounced debt = %v %v", row["status"], row["balance_due"])
	}
	f.wantBalance("bounced", "1015", "", 0)
	f.bankLine("1015", "2026-02-03", "Cheque returned", -1000, f.paymentJournal(receiptID, true))
	february := map[string]any{"account_id": savings["id"], "statement_date": "2026-02-28", "closing_balance": 0}
	preview := f.mustCall("getBankSignOff", february)
	if preview["ready"] != true || amount(preview, "opening_balance") != 1000 {
		t.Fatalf("February = %+v, want it ready from 1000", preview)
	}
	f.mustCall("completeBankSignOff", february)
	for _, day := range []string{openingDay, "2026-01-31", "2026-02-28", "2026-12-22"} {
		f.wantTrialBalanced("bounced", day)
	}
	f.wantReconciled("bounced", "2026-12-31")
	if _, err := f.call(f.ctx, "reverseOpeningBalances", map[string]any{"id": f.openingSet(), "reason": "typed wrong"}); !apperr.IsConflict(err) && !apperr.IsBadRequest(err) {
		t.Fatalf("reversing opening balances that were settled = %v, want it refused", err)
	}
}

func (f openingFixture) openingSet() string {
	f.t.Helper()
	var id string
	f.must("opening set", f.db.QueryRow(f.ctx, `SELECT id FROM opening_balances WHERE tenant_id = $1 AND status = 'posted'`, f.tenantID).Scan(&id))
	return id
}

// A supplier's credit against a bill of the old books, and an old debt in a
// foreign currency paid at another rate, keep the subledgers on the ledger.
func TestOpeningDocumentsCreditedAndPaidAtAnotherRate(t *testing.T) {
	f := newOpeningFixture(t, permissiveIntegrationAuthPort{})
	f.exec(f.ctx, `UPDATE companies SET settings = COALESCE(settings, '{}'::jsonb) || '{"finance":{"document_currencies":["EUR"]}}'::jsonb WHERE id = $1`, f.companyID)
	f.post(map[string]any{
		"cutover_date": openingDay,
		"lines":        []any{map[string]any{"label": "1100", "debit": 125}, map[string]any{"label": "2000", "credit": 600}, map[string]any{"label": "3000", "debit": 475}},
		"documents": []any{
			map[string]any{"side": "receivable", "party_id": f.customer, "number": "E-1", "date": "2025-12-01", "currency": "eur", "rate": 1.25, "amount": 100},
			map[string]any{"side": "payable", "party_id": f.supplier, "number": "SUP-55", "date": "2025-12-01", "amount": 600},
		},
	})
	docs := f.openingInvoices()
	out, err := f.call(f.ctx, "createSupplierCreditNote", map[string]any{"bill_id": docs["SUP-55"]["id"], "reason": "Short delivery", "date": "2026-01-05", "idempotency_key": "c", "lines": []any{map[string]any{"line": 0, "amount": 100}}})
	f.must("credit of an opening bill", err)
	if amount(out, "applied_to_bill") != 100 || amount(out, "bill_balance") != 500 {
		t.Fatalf("credit of an opening bill = %+v", out)
	}
	f.wantBooks("credited", "2026-01-31", map[string]float64{"2000": -500, "6900": -100, "3900": 0})
	f.wantReconciled("credited", "2026-01-31")
	f.create("ExchangeRate", map[string]any{"from_currency": "EUR", "to_currency": "USD", "rate": 1.4, "effective_date": "2026-01-01"})
	_, err = f.fin.Payments().Create(f.ctx, map[string]any{
		"payment_type": "receipt", "customer_id": f.customer, "reference_type": "invoice", "reference_id": docs["E-1"]["id"], "status": "completed", "currency": "EUR",
		"amount": 100.0, "payment_method": "bank_transfer", "payment_account_id": "1010", "paid_at": "2026-01-10T00:00:00Z",
	})
	f.must("receive euros", err)
	f.wantBooks("received at 1.40", "2026-01-31", map[string]float64{"1010": 140, "1100": 0})
	f.wantReconciled("received", "2026-01-31")
	f.wantTrialBalanced("received", "2026-01-31")
}
