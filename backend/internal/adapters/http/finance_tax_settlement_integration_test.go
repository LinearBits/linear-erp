//go:build integration

package http_test

import (
	"context"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func sameMoney(a, b float64) bool { return math.Abs(a-b) < 0.00005 }

func (b *financeBooks) wantBalance(step, code, upTo string, want float64) {
	b.t.Helper()
	if got := b.balance(code, upTo); !sameMoney(got, want) {
		b.t.Fatalf("%s: account %s up to %q = %v, want %v", step, code, upTo, got, want)
	}
}

func (b *financeBooks) generateReturn(from, to string) map[string]any {
	b.t.Helper()
	return b.mustCall("generateTaxReport", map[string]any{"report_type": "vat_return", "period_start": from, "period_end": to})
}

func (b *financeBooks) fileReturn(from, to string) string {
	b.t.Helper()
	id := crud.Stringify(b.generateReturn(from, to)["id"])
	b.mustCall("submitTaxReport", map[string]any{"id": id})
	return id
}

func (b *financeBooks) settlementJournals(id string) int {
	b.t.Helper()
	return b.count(`SELECT count(*) FROM journals WHERE tenant_id = $1 AND reference_type = 'tax_settlement' AND reference_id = $2`, b.tenantID, id)
}

// Filing a return moves its tax to the account of tax due, and paying it does
// not lower the next return. Tax posted into the filed period afterwards is
// declared by the next return, once.
func TestTaxReturnIsSettledPaidAndLeavesTheNextReturnAlone(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	customer := b.create("Customer", map[string]any{"full_name": "VAT Customer"})
	supplier := b.create("Vendor", map[string]any{"name": "VAT Supplier"})
	b.issue("2025-02-10", 1000, map[string]any{"customer_id": customer})
	b.issue("2025-02-12", 500, map[string]any{"invoice_type": "purchase", "supplier_id": supplier})
	b.issue("2025-05-05", 2000, map[string]any{"customer_id": customer})

	draft := b.mustCall("generateTaxReport", map[string]any{
		"report_type": "vat_return", "period_start": "2025-01-01", "period_end": "2025-03-31", "due_date": "2025-04-30",
	})
	q1 := crud.Stringify(draft["id"])
	if amount(draft, "amount_due") != 70 || conv.ToTime(draft["due_date"]).Format(time.DateOnly) != "2025-04-30" {
		t.Fatalf("Q1 draft = %+v, want 70 due by 2025-04-30", draft)
	}
	if _, err := b.call(b.ctx, "payTaxReturn", map[string]any{"id": q1, "idempotency_key": uuid.NewString(), "amount": 70,
		"payment_account_id": "1010", "reference": "EARLY", "payment_date": "2025-04-20"}); !apperr.IsConflict(err) {
		t.Fatalf("paying a draft = %v, want a conflict", err)
	}
	b.wantBalance("before filing", "2200", "2025-03-31", -140)
	b.mustCall("submitTaxReport", map[string]any{"id": q1})
	if _, err := b.call(b.ctx, "submitTaxReport", map[string]any{"id": q1}); !apperr.IsConflict(err) {
		t.Fatalf("filing twice = %v, want a conflict", err)
	}
	if n := b.settlementJournals(q1); n != 1 {
		t.Fatalf("filing posted %d settlement journals, want 1", n)
	}
	for code, want := range map[string]float64{"2200": 0, "1250": 0, "2210": -70} {
		b.wantBalance("after filing Q1", code, "2025-03-31", want)
	}
	if tax := b.taxSummary("2025-01-01", "2025-03-31"); tax.OutputTaxCollected != 140 || tax.InputTaxPaid != 70 || tax.NetTaxLiability != 70 {
		t.Fatalf("the filed quarter's summary = %+v, want 140 / 70 / 70 still", tax)
	}

	first := map[string]any{"id": q1, "idempotency_key": uuid.NewString(), "amount": 30, "payment_account_id": "1010", "reference": "HMRC-1", "payment_date": "2025-04-20"}
	paid := b.mustCall("payTaxReturn", first)
	if amount(paid, "outstanding") != 40 || paid["direction"] != "payment" {
		t.Fatalf("part payment = %+v, want 40 left", paid)
	}
	again := b.mustCall("payTaxReturn", first)
	if again["already_recorded"] != true || again["journal_id"] != paid["journal_id"] || amount(again, "outstanding") != 40 {
		t.Fatalf("the same payment again = %+v, want the first one", again)
	}
	changed := map[string]any{"id": q1, "idempotency_key": first["idempotency_key"], "amount": 31, "payment_account_id": "1010", "reference": "HMRC-1", "payment_date": "2025-04-20"}
	if _, err := b.call(b.ctx, "payTaxReturn", changed); !apperr.IsConflict(err) {
		t.Fatalf("the same id with another amount = %v, want a conflict", err)
	}
	for name, bad := range map[string]map[string]any{
		"more than is due":     {"amount": 40.01},
		"a fraction of a cent": {"amount": 1.001},
		"not a cash account":   {"amount": 40, "payment_account_id": "4000"},
		"in the future":        {"amount": 40, "payment_date": time.Now().AddDate(0, 0, 3).Format(time.DateOnly)},
		"no reference":         {"amount": 40, "reference": " "},
	} {
		req := map[string]any{"id": q1, "idempotency_key": uuid.NewString(), "payment_account_id": "1010", "reference": "X", "payment_date": "2025-04-21"}
		for k, v := range bad {
			req[k] = v
		}
		if _, err := b.call(b.ctx, "payTaxReturn", req); apperr.HTTPStatus(err) != 400 && apperr.HTTPStatus(err) != 422 {
			t.Fatalf("a payment %s = %v, want a validation error", name, err)
		}
	}
	b.mustCall("payTaxReturn", map[string]any{"id": q1, "idempotency_key": uuid.NewString(), "amount": 40, "payment_account_id": "1010", "reference": "HMRC-2", "payment_date": "2025-04-25"})
	row := b.get("TaxReport", q1)
	if amount(row, "amount_paid") != 70 || conv.ToTime(row["paid_at"]).Format(time.DateOnly) != "2025-04-25" || row["status"] != "submitted" {
		t.Fatalf("paid return = %+v, want 70 paid on 2025-04-25", row)
	}
	b.wantBalance("after paying", "2210", "", 0)
	b.wantBalance("after paying", "1010", "", -70)

	// The payment falls in Q2 and the settlement in Q1: neither is Q2's tax.
	q2 := b.generateReturn("2025-04-01", "2025-06-30")
	if amount(q2, "tax_collected") != 280 || amount(q2, "tax_paid") != 0 || amount(q2, "amount_due") != 280 || amount(q2, "adjustment_output_tax") != 0 {
		t.Fatalf("Q2 = %+v, want 280 due and no adjustment", q2)
	}

	// An invoice and a bill entered late, in the filed quarter.
	b.issue("2025-03-20", 100, map[string]any{"customer_id": customer})
	b.issue("2025-03-21", 50, map[string]any{"invoice_type": "purchase", "supplier_id": supplier})
	q2 = b.generateReturn("2025-04-01", "2025-06-30")
	if amount(q2, "tax_collected") != 280 || amount(q2, "adjustment_output_tax") != 14 || amount(q2, "adjustment_input_tax") != 7 || amount(q2, "amount_due") != 287 {
		t.Fatalf("Q2 with late postings = %+v, want 280 + 14 - 7 due", q2)
	}
	b.mustCall("submitTaxReport", map[string]any{"id": q2["id"]})
	b.wantBalance("after filing Q2", "2200", "2025-06-30", 0)
	b.wantBalance("after filing Q2", "1250", "2025-06-30", 0)
	b.wantBalance("after filing Q2", "2210", "2025-06-30", -287)
	if q3 := b.generateReturn("2025-07-01", "2025-09-30"); amount(q3, "amount_due") != 0 || amount(q3, "adjustment_output_tax") != 0 || amount(q3, "adjustment_input_tax") != 0 {
		t.Fatalf("Q3 = %+v, want nothing: the late tax was declared in Q2", q3)
	}
	if _, err := b.call(b.ctx, "submitTaxReport", map[string]any{"id": b.generateReturn("2025-06-01", "2025-07-31")["id"]}); !apperr.IsConflict(err) {
		t.Fatalf("filing a return over a filed period = %v, want a conflict", err)
	}
	trial := b.count(`SELECT count(*) FROM (SELECT j.id FROM journals j JOIN transaction_ledgers tl ON tl.journal_id = j.id
		WHERE j.tenant_id = $1 GROUP BY j.id HAVING SUM(tl.debit) <> SUM(tl.credit)) x`, b.tenantID)
	if trial != 0 {
		t.Fatalf("%d journals do not balance", trial)
	}
}

// A payment is taken back with its mirror journal, and only then can the
// return be reopened, corrected and filed again.
func TestTaxPaymentAndReturnAreReversible(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	customer := b.create("Customer", map[string]any{"full_name": "VAT Customer"})
	b.issue("2025-02-10", 1000, map[string]any{"customer_id": customer})
	q1 := b.fileReturn("2025-01-01", "2025-03-31")
	b.mustCall("approveTaxReport", map[string]any{"id": q1})
	key := uuid.NewString()
	payment := b.mustCall("payTaxReturn", map[string]any{"id": q1, "idempotency_key": key, "amount": 140, "payment_account_id": "1010", "reference": "P-1", "payment_date": "2025-04-20"})["payment_id"]

	if _, err := b.call(b.ctx, "reopenTaxReport", map[string]any{"id": q1, "reason": "wrong"}); !apperr.IsConflict(err) {
		t.Fatalf("reopening a paid return = %v, want a conflict", err)
	}
	if _, err := b.call(b.ctx, "reverseTaxPayment", map[string]any{"payment_id": payment}); err == nil {
		t.Fatal("a payment was taken back without a reason")
	}
	back := b.mustCall("reverseTaxPayment", map[string]any{"payment_id": payment, "reason": "typed twice"})
	if amount(back, "outstanding") != 140 {
		t.Fatalf("reversed payment = %+v, want 140 due again", back)
	}
	if again := b.mustCall("reverseTaxPayment", map[string]any{"payment_id": payment, "reason": "typed twice"}); again["already_recorded"] != true || amount(again, "outstanding") != 140 {
		t.Fatalf("taking it back twice = %+v", again)
	}
	b.wantBalance("payment taken back", "1010", "", 0)
	b.wantBalance("payment taken back", "2210", "", -140)
	if row := b.get("TaxReport", q1); amount(row, "amount_paid") != 0 || row["paid_at"] != nil {
		t.Fatalf("return after the reversal = %+v, want unpaid", row)
	}
	if _, err := b.call(b.ctx, "payTaxReturn", map[string]any{"id": q1, "idempotency_key": key, "amount": 140, "payment_account_id": "1010", "reference": "P-1", "payment_date": "2025-04-20"}); !apperr.IsConflict(err) {
		t.Fatalf("sending a taken back payment again = %v, want a conflict", err)
	}

	q2 := b.fileReturn("2025-04-01", "2025-06-30")
	if _, err := b.call(b.ctx, "reopenTaxReport", map[string]any{"id": q1, "reason": "wrong"}); !apperr.IsConflict(err) {
		t.Fatalf("reopening under a later filed return = %v, want a conflict", err)
	}
	b.mustCall("reopenTaxReport", map[string]any{"id": q2, "reason": "Q1 first"})
	reopened := b.mustCall("reopenTaxReport", map[string]any{"id": q1, "reason": "missing invoice"})
	if reopened["status"] != "draft" || reopened["submitted_at"] != nil || reopened["reopen_reason"] != "missing invoice" {
		t.Fatalf("reopened return = %+v", reopened)
	}
	b.wantBalance("reopened", "2200", "", -140)
	b.wantBalance("reopened", "2210", "", 0)
	b.issue("2025-03-20", 100, map[string]any{"customer_id": customer})
	if refiled := b.fileReturn("2025-01-01", "2025-03-31"); refiled != q1 {
		t.Fatalf("refiling made another return: %s and %s", q1, refiled)
	}
	b.wantBalance("filed again", "2200", "", 0)
	b.wantBalance("filed again", "2210", "", -154)
	if row := b.get("TaxReport", q1); conv.ToInt(row["times_filed"]) != 2 || amount(row, "adjustment_output_tax") != 0 {
		t.Fatalf("return filed again = %+v", row)
	}
	if n := b.count(`SELECT count(*) FROM audit_logs WHERE tenant_id = $1 AND entity_type IN ('TaxReport', 'TaxPayment')`, b.tenantID); n != 8 {
		t.Fatalf("%d audit rows, want 8: three filings, an acceptance, a payment, its reversal and two reopenings", n)
	}
}

// A return with more input than output tax is owed money: the same action
// records the refund the other way round.
func TestTaxRefundIsReceived(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	supplier := b.create("Vendor", map[string]any{"name": "VAT Supplier"})
	b.issue("2025-02-12", 500, map[string]any{"invoice_type": "purchase", "supplier_id": supplier})
	q1 := b.fileReturn("2025-01-01", "2025-03-31")
	b.wantBalance("filed", "2210", "", 70)
	refund := b.mustCall("payTaxReturn", map[string]any{"id": q1, "idempotency_key": uuid.NewString(), "amount": 70, "payment_account_id": b.account("1010"), "reference": "R-1", "payment_date": "2025-05-02"})
	if refund["direction"] != "refund" || amount(refund, "outstanding") != 0 {
		t.Fatalf("refund = %+v", refund)
	}
	b.wantBalance("refunded", "2210", "", 0)
	b.wantBalance("refunded", "1010", "", 70)
}

// Two people paying at once pay once: the return is locked, and what is left
// is read under the lock.
func TestTaxPaymentsAtTheSameTime(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	customer := b.create("Customer", map[string]any{"full_name": "VAT Customer"})
	b.issue("2025-02-10", 1000, map[string]any{"customer_id": customer})
	q1 := b.fileReturn("2025-01-01", "2025-03-31")
	pay := func(ids ...string) (ok int) {
		var wg sync.WaitGroup
		errs := make([]error, len(ids))
		for i, id := range ids {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, errs[i] = b.call(b.ctx, "payTaxReturn", map[string]any{"id": q1, "idempotency_key": id, "amount": 100, "payment_account_id": "1010", "reference": "C", "payment_date": "2025-04-20"})
			}()
		}
		wg.Wait()
		for _, err := range errs {
			if err == nil {
				ok++
			}
		}
		return ok
	}
	if ok := pay(uuid.NewString(), uuid.NewString()); ok != 1 {
		t.Fatalf("%d of two payments of 100 against 140 were taken, want 1", ok)
	}
	b.wantBalance("one payment", "2210", "", -40)
	if n := b.count(`SELECT count(*) FROM tax_payments WHERE tenant_id = $1`, b.tenantID); n != 1 {
		t.Fatalf("%d payments recorded, want 1", n)
	}
}

func TestTaxReturnsOfAnotherTenantAreNotFound(t *testing.T) {
	b, other := newFinanceBooks(t, permissiveIntegrationAuthPort{}), newFinanceBooks(t, permissiveIntegrationAuthPort{})
	customer := b.create("Customer", map[string]any{"full_name": "VAT Customer"})
	b.issue("2025-02-10", 1000, map[string]any{"customer_id": customer})
	draft := crud.Stringify(b.generateReturn("2025-01-01", "2025-03-31")["id"])
	if _, err := b.call(other.ctx, "submitTaxReport", map[string]any{"id": draft}); !apperr.IsNotFound(err) {
		t.Fatalf("another tenant filing the return = %v, want not found", err)
	}
	b.mustCall("submitTaxReport", map[string]any{"id": draft})
	pay := map[string]any{"id": draft, "idempotency_key": uuid.NewString(), "amount": 140, "payment_account_id": "1010", "reference": "P", "payment_date": "2025-04-20"}
	if _, err := b.call(other.ctx, "payTaxReturn", pay); !apperr.IsNotFound(err) {
		t.Fatalf("another tenant paying the return = %v, want not found", err)
	}
	payment := b.mustCall("payTaxReturn", pay)["payment_id"]
	for name, req := range map[string]map[string]any{
		"reverseTaxPayment": {"payment_id": payment, "reason": "x"},
		"reopenTaxReport":   {"id": draft, "reason": "x"},
		"approveTaxReport":  {"id": draft},
	} {
		if _, err := b.call(other.ctx, name, req); !apperr.IsNotFound(err) {
			t.Fatalf("%s by another tenant = %v, want not found", name, err)
		}
	}
}

// The filed period is locked: the settlement is dated today instead, and a
// payment dated inside the locked period is refused.
func TestTaxSettlementRespectsLockedPeriods(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	customer := b.create("Customer", map[string]any{"full_name": "VAT Customer"})
	b.issue("2025-02-10", 1000, map[string]any{"customer_id": customer})
	b.exec(b.ctx, `INSERT INTO fiscal_periods (id, tenant_id, company_id, name, start_date, end_date, status)
		VALUES ($1, $2, $3, 'Early 2025', '2025-01-01', '2025-04-30', 'locked')`, uuid.NewString(), b.tenantID, b.companyID)
	q1 := b.fileReturn("2025-01-01", "2025-03-31")
	b.wantBalance("locked period untouched", "2200", "2025-04-30", -140)
	b.wantBalance("settled today", "2200", "", 0)
	if day := conv.ToTime(b.get("TaxReport", q1)["settlement_date"]); day.Year() < 2026 {
		t.Fatalf("settlement dated %v, want today", day)
	}
	pay := map[string]any{"id": q1, "idempotency_key": uuid.NewString(), "amount": 140, "payment_account_id": "1010", "reference": "P", "payment_date": "2025-04-20"}
	if _, err := b.call(b.ctx, "payTaxReturn", pay); err == nil {
		t.Fatal("a payment was posted into a locked period")
	}
	if n := b.count(`SELECT count(*) FROM tax_payments WHERE tenant_id = $1`, b.tenantID); n != 0 {
		t.Fatalf("the refused payment left %d rows", n)
	}
	pay["payment_date"] = "2025-05-02"
	b.mustCall("payTaxReturn", pay)
}

// noPaymentsAuthPort is a role that files returns but records no money.
type noPaymentsAuthPort struct{ permissiveIntegrationAuthPort }

func (noPaymentsAuthPort) CheckPermission(_ context.Context, resource, _ string) error {
	if resource == "payment" {
		return apperr.Forbidden("payment")
	}
	return nil
}

func TestTaxPaymentNeedsThePaymentPermission(t *testing.T) {
	b := newFinanceBooks(t, noPaymentsAuthPort{})
	customer := b.create("Customer", map[string]any{"full_name": "VAT Customer"})
	b.issue("2025-02-10", 1000, map[string]any{"customer_id": customer})
	q1 := b.fileReturn("2025-01-01", "2025-03-31")
	if _, err := b.call(b.ctx, "payTaxReturn", map[string]any{"id": q1, "idempotency_key": uuid.NewString(), "amount": 140, "payment_account_id": "1010", "reference": "P"}); !apperr.IsForbidden(err) {
		t.Fatalf("paying without payment:create = %v, want forbidden", err)
	}
	if _, err := b.call(b.ctx, "reverseTaxPayment", map[string]any{"payment_id": uuid.NewString(), "reason": "x"}); !apperr.IsForbidden(err) {
		t.Fatalf("taking a payment back without payment:edit = %v, want forbidden", err)
	}
}
