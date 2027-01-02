//go:build integration

package http_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func (b *financeBooks) expense(date string, gross, tax float64) string {
	b.t.Helper()
	out := b.mustCall("recordPaidExpense", map[string]any{
		"amount": gross, "tax_amount": tax, "category": "Supplies", "description": "Receipt", "expense_date": date,
		"payment_method": "cash", "idempotency_key": uuid.NewString(),
	})
	return crud.Stringify(out["expense"].(map[string]any)["id"])
}

func (b *financeBooks) wantReturn(step string, report map[string]any, want map[string]float64) {
	b.t.Helper()
	for field, v := range want {
		if got := amount(report, field); !sameMoney(got, v) {
			b.t.Errorf("%s: %s = %v, want %v", step, field, got, v)
		}
	}
	if b.t.Failed() {
		b.t.FailNow()
	}
}

// A return over a bill whose lines carry their own rates and expenses with tax
// on their receipts declares each purchase the tax was paid on. What is
// credited or cancelled later, with the return already filed, comes off the
// return of the period it is booked in, or off the next as an adjustment.
func TestTaxReturnOverBillRatesExpensesAndLaterCredits(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	b.exec(b.ctx, `UPDATE companies SET timezone = 'UTC' WHERE tenant_id = $1 AND id = $2`, b.tenantID, b.companyID)
	supplier := b.create("Vendor", map[string]any{"name": "VAT Supplier"})
	bill, err := b.fin.Invoices().Create(b.ctx, map[string]any{
		"invoice_type": "purchase", "status": "sent", "supplier_id": supplier, "invoice_date": "2025-02-12", "items": []any{
			map[string]any{"description": "Repairs", "quantity": 1, "unit_price": 300, "account_id": b.account("6500")},
			map[string]any{"description": "Food", "quantity": 1, "unit_price": 200, "tax_rate": 5, "account_id": b.account("6900")},
			map[string]any{"description": "Books", "quantity": 1, "unit_price": 100, "tax_rate": 0},
		},
	})
	b.must("bill", err)
	b.expense("2025-02-21", 114, 14)
	b.expense("2025-02-22", 40, 0)
	cancelled := b.expense("2025-03-02", 57, 7)

	q1 := b.generateReturn("2025-01-01", "2025-03-31")
	b.wantReturn("Q1", q1, map[string]float64{"tax_paid": 73, "total_purchases": 750, "amount_due": -73})
	if tax := b.taxSummary("2025-01-01", "2025-03-31"); tax.TaxablePurchases != 650 || tax.ExemptPurchases != 100 || tax.InvoiceTaxPaid != 73 {
		t.Fatalf("Q1 summary = %+v, want 650 taxed and 100 without tax", tax)
	}
	b.mustCall("submitTaxReport", map[string]any{"id": q1["id"]})
	b.wantBalance("Q1 filed", "1250", "", 0)

	b.mustCall("createSupplierCreditNote", map[string]any{
		"bill_id": bill["id"], "reason": "Price agreed", "date": "2025-03-20", "idempotency_key": "late-credit",
		"lines": []any{map[string]any{"line": 0, "amount": 100}, map[string]any{"line": 1, "amount": 20}},
	})
	q2 := b.generateReturn("2025-04-01", "2025-06-30")
	b.wantReturn("a credit in the filed quarter", q2, map[string]float64{"tax_paid": 0, "adjustment_input_tax": -15, "amount_due": 15})
	b.mustCall("submitTaxReport", map[string]any{"id": q2["id"]})
	b.wantBalance("Q2 filed", "1250", "", 0)
	b.wantBalance("Q2 filed", "2210", "", 58)

	before := time.Now().UTC().Format(time.DateOnly)
	b.mustCall("cancelExpense", map[string]any{"expense_id": cancelled})
	today := b.generateReturn(before, time.Now().UTC().Format(time.DateOnly))
	b.wantReturn("an expense cancelled since", today, map[string]float64{"tax_paid": -7, "total_purchases": -50, "adjustment_input_tax": 0, "amount_due": 7})
}

// A company that maps its tax to other accounts after filing a return owes the
// next return in full: what the filed one declared is still on the old account.
func TestTaxReturnAfterTheTaxAccountsChanged(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	customer := b.create("Customer", map[string]any{"full_name": "VAT Customer"})
	supplier := b.create("Vendor", map[string]any{"name": "VAT Supplier"})
	trade := func(date string) {
		t.Helper()
		b.issue(date, 1000, map[string]any{"customer_id": customer})
		b.issue(date, 500, map[string]any{"invoice_type": "purchase", "supplier_id": supplier})
	}
	trade("2025-02-10")
	b.fileReturn("2025-01-01", "2025-03-31")
	for symbol, account := range map[string]map[string]any{
		"sales_tax_payable": {"account_code": "2205", "account_name": "VAT payable", "account_type": "liability", "is_active": true},
		"input_tax":         {"account_code": "1255", "account_name": "VAT to recover", "account_type": "asset", "is_active": true},
	} {
		row, err := b.fin.Accounts().Create(b.ctx, account)
		b.must("add account", err)
		b.mustCall("setPostingAccount", map[string]any{"symbol": symbol, "account_id": row["id"]})
	}
	trade("2025-05-10")
	q2 := b.generateReturn("2025-04-01", "2025-06-30")
	b.wantReturn("after the change", q2, map[string]float64{"tax_collected": 140, "tax_paid": 70, "adjustment_output_tax": 0, "adjustment_input_tax": 0, "amount_due": 70})
	b.mustCall("submitTaxReport", map[string]any{"id": q2["id"]})
	b.issue("2025-05-20", 100, map[string]any{"customer_id": customer})
	q3 := b.generateReturn("2025-07-01", "2025-09-30")
	b.wantReturn("late tax on the new account", q3, map[string]float64{"adjustment_output_tax": 14, "adjustment_input_tax": 0, "amount_due": 14})
}

// A draft that declares late tax of an earlier period is generated again when
// that period's own return was reopened and filed with the same tax since.
func TestTaxReturnDraftOlderThanAnEarlierFilingIsRefused(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	customer := b.create("Customer", map[string]any{"full_name": "VAT Customer"})
	b.issue("2025-01-10", 1000, map[string]any{"customer_id": customer})
	january := b.fileReturn("2025-01-01", "2025-01-31")
	b.issue("2025-01-20", 100, map[string]any{"customer_id": customer})
	b.issue("2025-02-20", 200, map[string]any{"customer_id": customer})
	february := b.generateReturn("2025-02-01", "2025-02-28")
	b.wantReturn("February with January's late tax", february, map[string]float64{"adjustment_output_tax": 14, "amount_due": 42})

	b.mustCall("payTaxReturn", map[string]any{"id": january, "idempotency_key": "jan", "amount": 40, "payment_account_id": "1010", "reference": "JAN", "payment_date": "2025-02-15"})
	var paymentID string
	b.must("payment", b.db.QueryRow(b.ctx, `SELECT id FROM tax_payments WHERE tenant_id = $1 AND tax_report_id = $2`, b.tenantID, january).Scan(&paymentID))
	b.mustCall("reverseTaxPayment", map[string]any{"payment_id": paymentID, "reason": "wrong day"})
	b.mustCall("reopenTaxReport", map[string]any{"id": january, "reason": "a late invoice"})
	file := func() error {
		_, err := b.call(b.ctx, "submitTaxReport", map[string]any{"id": february["id"]})
		return err
	}
	if err := file(); !apperr.IsConflict(err) {
		t.Fatalf("filing February over a reopened January = %v, want a conflict", err)
	}
	b.fileReturn("2025-01-01", "2025-01-31")
	if err := file(); !apperr.IsConflict(err) {
		t.Fatalf("filing the old February draft = %v, want a conflict", err)
	}
	b.wantBalance("January filed again", "2210", "", -154)
	february = b.generateReturn("2025-02-01", "2025-02-28")
	b.wantReturn("February worked out again", february, map[string]float64{"adjustment_output_tax": 0, "amount_due": 28})
	b.must("file February", file())
	b.wantBalance("both filed", "2210", "", -182)
	b.wantBalance("both filed", "2200", "", 0)
}

// Paying an earlier return after a later draft was worked out does not hold
// that draft up: only what a return declares matters to it.
func TestTaxReturnDraftSurvivesThePaymentOfAnEarlierReturn(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	customer := b.create("Customer", map[string]any{"full_name": "VAT Customer"})
	b.issue("2025-01-10", 1000, map[string]any{"customer_id": customer})
	january := b.fileReturn("2025-01-01", "2025-01-31")
	b.issue("2025-01-20", 100, map[string]any{"customer_id": customer})
	february := b.generateReturn("2025-02-01", "2025-02-28")
	b.mustCall("payTaxReturn", map[string]any{"id": january, "idempotency_key": "jan", "amount": 140, "payment_account_id": "1010", "reference": "JAN", "payment_date": "2025-02-15"})
	b.mustCall("submitTaxReport", map[string]any{"id": february["id"]})
	if row := b.get("TaxReport", crud.Stringify(february["id"])); conv.ToTime(row["submitted_at"]).IsZero() || amount(row, "amount_due") != 14 {
		t.Fatalf("February = %+v, want it filed with 14 due", row)
	}
}

// Generating a draft again settles the question even when no figure changes:
// December's late tax stays on February while January is filed a second time.
func TestTaxReturnDraftGeneratedAgainWithTheSameFiguresIsFiled(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	customer := b.create("Customer", map[string]any{"full_name": "VAT Customer"})
	b.fileReturn("2024-12-01", "2024-12-31")
	b.issue("2025-01-10", 1000, map[string]any{"customer_id": customer})
	january := b.fileReturn("2025-01-01", "2025-01-31")
	b.issue("2024-12-20", 100, map[string]any{"customer_id": customer})
	february := b.generateReturn("2025-02-01", "2025-02-28")
	b.wantReturn("February with December's late tax", february, map[string]float64{"adjustment_output_tax": 14, "amount_due": 14})
	b.mustCall("reopenTaxReport", map[string]any{"id": january, "reason": "checked again"})
	b.mustCall("submitTaxReport", map[string]any{"id": january})
	february = b.generateReturn("2025-02-01", "2025-02-28")
	b.wantReturn("February again", february, map[string]float64{"adjustment_output_tax": 14, "amount_due": 14})
	b.mustCall("submitTaxReport", map[string]any{"id": february["id"]})
}

// Late tax is declared once when returns are filed out of order: March took
// January's, so February, filed after it, has none of it left to declare.
func TestTaxReturnFiledAfterALaterOneLeavesLateTaxToIt(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	customer := b.create("Customer", map[string]any{"full_name": "VAT Customer"})
	b.issue("2025-01-10", 1000, map[string]any{"customer_id": customer})
	b.fileReturn("2025-01-01", "2025-01-31")
	b.issue("2025-01-20", 100, map[string]any{"customer_id": customer})
	b.issue("2025-02-20", 200, map[string]any{"customer_id": customer})
	february := b.generateReturn("2025-02-01", "2025-02-28")
	b.fileReturn("2025-03-01", "2025-03-31")
	b.wantBalance("March took January's late tax", "2210", "", -154)
	if _, err := b.call(b.ctx, "submitTaxReport", map[string]any{"id": february["id"]}); !apperr.IsConflict(err) {
		t.Errorf("filing the February draft that declares it too = %v, want a conflict", err)
	}
	b.fileReturn("2025-02-01", "2025-02-28")
	b.wantBalance("February filed", "2210", "", -182)
	b.issue("2025-01-25", 50, map[string]any{"customer_id": customer})
	b.wantReturn("April", b.generateReturn("2025-04-01", "2025-04-30"), map[string]float64{"adjustment_output_tax": 7, "amount_due": 7})
}
