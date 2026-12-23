//go:build integration

package http_test

import (
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func (b *financeBooks) withholdingKind(side string, rate, minimum float64) string {
	b.t.Helper()
	row, err := b.fin.WithholdingTypes().Create(b.ctx, map[string]any{
		"code": side + "-" + uuid.NewString()[:6], "name": "Test rate", "applies_to": side, "rate": rate, "minimum_amount": minimum, "is_active": true,
	})
	b.must("create withholding type", err)
	return crud.Stringify(row["id"])
}

func (b *financeBooks) pay(row map[string]any) (map[string]any, error) {
	b.t.Helper()
	if row["payment_method"] == nil {
		row["payment_method"] = "bank_transfer"
	}
	return b.fin.Payments().Create(b.ctx, row)
}

func (b *financeBooks) mustPay(row map[string]any) map[string]any {
	b.t.Helper()
	paid, err := b.pay(row)
	b.must("record payment", err)
	return b.get("Payment", crud.Stringify(paid["id"]))
}

// onlyTenantRows proves the table's row security: read by a role it applies to,
// a tenant sees its own rows and another sees none of them.
func (b *financeBooks) onlyTenantRows(table, other string) {
	b.t.Helper()
	tx, err := b.db.Begin(b.ctx)
	b.must("begin", err)
	defer func() { _ = tx.Rollback(b.ctx) }()
	role := "rls_" + uuid.NewString()[:8]
	for _, q := range []string{
		`CREATE ROLE ` + role + ` NOLOGIN`,
		`GRANT USAGE ON SCHEMA public, finance TO ` + role,
		`GRANT SELECT ON ` + table + ` TO ` + role,
		`SET LOCAL ROLE ` + role,
	} {
		_, err := tx.Exec(b.ctx, q)
		b.must(q, err)
	}
	seen := func(tenantID string) (n int) {
		_, err := tx.Exec(b.ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenantID)
		b.must("set tenant", err)
		b.must("count "+table, tx.QueryRow(b.ctx, `SELECT count(*) FROM `+table+` WHERE tenant_id = $1`, b.tenantID).Scan(&n))
		return n
	}
	if own, theirs := seen(b.tenantID), seen(other); own == 0 || theirs != 0 {
		b.t.Fatalf("%s: its tenant sees %d rows and another %d, want some and none", table, own, theirs)
	}
}

// Tax deducted from a supplier: the bill closes by what it owed, the bank moves
// by the net, and the difference is owed to the tax authority. Instalments add
// up to the tax of the whole bill, and a void takes everything back.
func TestSupplierPaymentDeductsWithholdingTax(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	kind := b.withholdingKind("supplier", 1.5, 300)
	supplier := b.create("Vendor", map[string]any{"name": "Withheld Supplier", "tax_id": "TX-1", "withholding_type_id": kind})
	bill := b.issue("2025-01-10", 333.33, map[string]any{"invoice_type": "purchase", "supplier_id": supplier})
	total := amount(b.get("Invoice", bill), "balance_due")
	require.InDelta(t, 380, total, 1e-9)

	asked := func(paid float64) map[string]any {
		return b.mustCall("getPaymentWithholding", map[string]any{"payment_type": "disbursement", "amount": paid, "invoice_id": bill})
	}
	whole := asked(total)
	require.Equal(t, kind, whole["withholding_type_id"], "the supplier's own type is used")
	require.InDelta(t, 333.33, amount(whole, "withholding_base"), 1e-9, "tax is deducted from the price before VAT")
	require.InDelta(t, 5, amount(whole, "withholding_amount"), 1e-9)
	require.InDelta(t, 375, amount(whole, "net_amount"), 1e-9)

	var withheld float64
	var payments []map[string]any
	for _, part := range []float64{126.67, 126.67, 126.66} {
		q := asked(part)
		withheld += amount(q, "withholding_amount")
		payments = append(payments, b.mustPay(map[string]any{
			"payment_type": "disbursement", "amount": part, "reference_type": "invoice", "reference_id": bill, "paid_at": "2025-01-20",
			"withholding_type_id": kind, "withholding_base": q["withholding_base"], "withholding_amount": q["withholding_amount"],
		}))
	}
	require.InDelta(t, 5, withheld, 1e-9, "instalments add up to the tax of the bill")
	require.Equal(t, "paid", b.get("Invoice", bill)["status"])
	b.wantBalance("paid", "2000", "", 0)
	b.wantBalance("paid", "2220", "", -5)
	b.wantBalance("paid", "1010", "", -375)
	require.Equal(t, []string{"WHT-000001", "WHT-000002", "WHT-000003"}, []string{
		crud.Stringify(payments[0]["withholding_certificate_number"]), crud.Stringify(payments[1]["withholding_certificate_number"]),
		crud.Stringify(payments[2]["withholding_certificate_number"]),
	})

	first := crud.Stringify(payments[0]["id"])
	if _, err := b.fin.Payments().Update(b.ctx, first, map[string]any{"withholding_amount": 1}); !apperr.IsConflict(err) {
		t.Fatalf("changing the tax of a posted payment = %v, want refused", err)
	}
	if _, err := b.fin.Payments().Update(b.ctx, first, map[string]any{"withholding_certificate_number": "MINE"}); !apperr.IsConflict(err) {
		t.Fatalf("changing an issued certificate's number = %v, want refused", err)
	}
	b.mustCall("voidPaymentAccounting", map[string]any{"payment_id": first, "reason": "wrong bank"})
	require.InDelta(t, 126.67, amount(b.get("Invoice", bill), "balance_due"), 1e-9)
	b.wantBalance("voided", "2000", "", -126.67)
	b.wantBalance("voided", "2220", "", -(5 - amount(payments[0], "withholding_amount")))

	// The screens name the company they show, as every statement does.
	report := b.mustCall("getWithholdingReport", map[string]any{"side": "supplier", "company_id": b.companyID, "date_from": "2025-01-01", "date_to": "2099-12-31"})
	rows, _ := report["rows"].([]any)
	require.Len(t, rows, 4, "three payments and the void")
	require.InDelta(t, -b.balance("2220", ""), amount(report, "withheld"), 1e-9, "the report is what the account holds")
	require.Equal(t, "TX-1", rows[0].(map[string]any)["party_tax_id"])
	require.Equal(t, true, rows[3].(map[string]any)["reversal"])

	small := b.issue("2025-01-11", 299, map[string]any{"invoice_type": "purchase", "supplier_id": supplier})
	below := b.mustCall("getPaymentWithholding", map[string]any{"payment_type": "disbursement", "amount": 100, "invoice_id": small})
	require.Equal(t, true, below["below_minimum"])
	require.Zero(t, amount(below, "withholding_amount"))
}

// What a customer deducted closes the invoice and is recoverable, until its
// certificate arrives and after.
func TestCustomerReceiptKeepsTheTaxTheCustomerDeducted(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	kind := b.withholdingKind("customer", 3, 0)
	customer := b.create("Customer", map[string]any{"full_name": "Withholding Customer", "tax_id": "TX-9"})
	invoice := b.issue("2025-02-01", 1000, map[string]any{"customer_id": customer})
	paid := b.mustPay(map[string]any{
		"payment_type": "receipt", "amount": 1140, "reference_type": "invoice", "reference_id": invoice, "paid_at": "2025-02-20",
		"withholding_type_id": kind,
	})
	require.InDelta(t, 30, amount(paid, "withholding_amount"), 1e-9, "worked out when only the type is sent")
	require.Equal(t, "paid", b.get("Invoice", invoice)["status"])
	b.wantBalance("received", "1100", "", 0)
	b.wantBalance("received", "1010", "", 1110)
	b.wantBalance("received", "1260", "", 30)

	report := func() map[string]any {
		return b.mustCall("getWithholdingReport", map[string]any{"side": "customer", "date_from": "2025-02-01", "date_to": "2025-02-28"})
	}
	require.EqualValues(t, 1, report()["missing_certificates"])
	id := crud.Stringify(paid["id"])
	b.mustCall("recordWithholdingCertificate", map[string]any{"payment_id": id, "certificate_number": "C-77", "certificate_date": "2025-03-05"})
	after := report()
	require.EqualValues(t, 0, after["missing_certificates"])
	row := after["rows"].([]any)[0].(map[string]any)
	require.Equal(t, "C-77", row["certificate_number"])
	require.Equal(t, "2025-03-05", row["certificate_date"])
	require.Equal(t, 1, b.count(`SELECT count(*) FROM audit_logs WHERE tenant_id = $1 AND entity_id = $2 AND action ILIKE '%withholding_certificate%'`, b.tenantID, id))

	b.mustCall("voidPaymentAccounting", map[string]any{"payment_id": id, "reason": "bounced"})
	b.wantBalance("voided", "1100", "", 1140)
	b.wantBalance("voided", "1260", "", 0)
	if _, err := b.call(b.ctx, "recordWithholdingCertificate", map[string]any{"payment_id": id, "certificate_number": "C-78"}); !apperr.IsConflict(err) {
		t.Fatalf("a certificate for a voided payment = %v, want refused", err)
	}
}

// A payment in another currency keeps its tax in the company currency, and the
// exchange difference stays the difference of the whole settlement.
func TestWithholdingOnAForeignBill(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	for day, rate := range map[string]float64{"2025-01-01": 2, "2025-01-20": 2.2} {
		b.exec(b.ctx, `INSERT INTO exchange_rates (id, tenant_id, company_id, from_currency, to_currency, rate, effective_date) VALUES ($1, $2, $3, 'EUR', 'USD', $4, $5)`,
			uuid.NewString(), b.tenantID, b.companyID, rate, day)
	}
	kind := b.withholdingKind("supplier", 10, 0)
	supplier := b.create("Vendor", map[string]any{"name": "Euro Supplier", "tax_treatment": "not_registered"})
	bill := b.issue("2025-01-05", 100, map[string]any{"invoice_type": "purchase", "supplier_id": supplier, "currency": "EUR"})
	b.mustPay(map[string]any{
		"payment_type": "disbursement", "amount": 100, "currency": "EUR", "reference_type": "invoice", "reference_id": bill, "paid_at": "2025-01-20",
		"withholding_type_id": kind,
	})
	b.wantBalance("paid", "2000", "", 0)
	b.wantBalance("paid", "1010", "", -198)
	b.wantBalance("paid", "2220", "", -22)
	b.wantBalance("paid", "6950", "", 20)
	report := b.mustCall("getWithholdingReport", map[string]any{"side": "supplier", "date_from": "2025-01-01", "date_to": "2025-01-31"})
	require.InDelta(t, 22, amount(report, "withheld"), 1e-9)
	require.InDelta(t, 220, amount(report, "base"), 1e-9)
}

// The tax is declared, settled and paid like a VAT return, beside it: what is
// entered late goes on the next return once, and a return is not filed behind
// a later one.
func TestWithholdingReturnIsFiledAndPaid(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	kind := b.withholdingKind("supplier", 1, 0)
	supplier := b.create("Vendor", map[string]any{"name": "Return Supplier"})
	pay := func(day string, paid float64) string {
		return crud.Stringify(b.mustPay(map[string]any{"payment_type": "disbursement", "supplier_id": supplier, "amount": paid, "paid_at": day, "withholding_type_id": kind})["id"])
	}
	generate := func(from, to string) (map[string]any, error) {
		return b.call(b.ctx, "generateTaxReport", map[string]any{"report_type": "withholding", "period_start": from, "period_end": to})
	}
	b.issue("2025-01-15", 100, map[string]any{"customer_id": b.create("Customer", map[string]any{"full_name": "VAT Too"})})
	pay("2025-01-10", 1000)
	pay("2025-04-10", 3000)

	q1, err := generate("2025-01-01", "2025-03-31")
	b.must("generate", err)
	require.InDelta(t, 10, amount(q1, "amount_due"), 1e-9)
	id := crud.Stringify(q1["id"])
	b.mustCall("submitTaxReport", map[string]any{"id": id})
	b.wantBalance("filed", "2220", "2025-03-31", 0)
	b.wantBalance("filed", "2210", "", -10)
	q1VAT := b.fileReturn("2025-01-01", "2025-03-31")
	require.InDelta(t, 14, amount(b.get("TaxReport", q1VAT), "amount_due"), 1e-9, "the VAT return of the same period stands on its own")
	b.wantBalance("both filed", "2210", "", -24)
	b.mustCall("payTaxReturn", map[string]any{"id": id, "amount": 10, "payment_account_id": "1010", "payment_date": "2025-04-20", "reference": "GOV-1", "idempotency_key": "wht-q1"})
	b.wantBalance("paid", "2210", "", -14)

	late := pay("2025-02-10", 500)
	q2, err := generate("2025-04-01", "2025-06-30")
	b.must("generate", err)
	require.InDelta(t, 30, amount(q2, "tax_collected"), 1e-9)
	require.InDelta(t, 5, amount(q2, "adjustment_output_tax"), 1e-9, "entered into the filed quarter, declared by the next")
	require.InDelta(t, 35, amount(q2, "amount_due"), 1e-9)
	b.mustCall("submitTaxReport", map[string]any{"id": q2["id"]})
	b.wantBalance("filed", "2220", "", 0)
	if _, err := b.call(b.ctx, "reopenTaxReport", map[string]any{"id": id, "reason": "x"}); !apperr.IsConflict(err) {
		t.Fatalf("reopening a return a later one follows = %v, want refused", err)
	}
	if _, err := generate("2024-10-01", "2024-12-31"); !apperr.IsConflict(err) {
		t.Fatalf("a return behind a filed one = %v, want refused", err)
	}
	require.InDelta(t, 0, amount(b.generateReturn("2025-04-01", "2025-06-30"), "amount_due"), 1e-9, "withholding never reaches a VAT return")

	b.mustCall("voidPaymentAccounting", map[string]any{"payment_id": late, "reason": "duplicate"})
	next, err := generate("2025-07-01", "2099-12-31")
	b.must("generate", err)
	require.InDelta(t, -5, amount(next, "amount_due"), 1e-9, "tax already declared on a voided payment comes back")
	b.mustCall("reopenTaxReport", map[string]any{"id": q2["id"], "reason": "correct it"})
	b.wantBalance("reopened", "2220", "", -30)
}

func TestWithholdingIsGuarded(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	other := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	mine, theirs := b.withholdingKind("supplier", 1, 0), other.withholdingKind("supplier", 1, 0)
	forCustomers := b.withholdingKind("customer", 1, 0)
	supplier := b.create("Vendor", map[string]any{"name": "Guarded Supplier"})
	row := func(change map[string]any) map[string]any {
		out := map[string]any{"payment_type": "disbursement", "supplier_id": supplier, "amount": 100, "paid_at": "2025-03-01"}
		for k, v := range change {
			out[k] = v
		}
		return out
	}
	for name, change := range map[string]map[string]any{
		"another company's type": {"withholding_type_id": theirs},
		"a customers' type":      {"withholding_type_id": forCustomers},
		"an amount and no type":  {"withholding_amount": 1},
		"all of the payment":     {"withholding_type_id": mine, "withholding_base": 100, "withholding_amount": 100},
		"more than the base":     {"withholding_type_id": mine, "withholding_base": 1, "withholding_amount": 2},
		"part of a cent":         {"withholding_type_id": mine, "withholding_base": 100, "withholding_amount": 1.005},
		"a number of one's own":  {"withholding_type_id": mine, "withholding_certificate_number": "MINE"},
	} {
		if _, err := b.pay(row(change)); !apperr.IsClientStatus(err) {
			t.Fatalf("a payment deducting %s = %v, want refused", name, err)
		}
	}
	require.Zero(t, b.count(`SELECT count(*) FROM payments WHERE tenant_id = $1`, b.tenantID))

	keyed := func(tax float64) (map[string]any, error) {
		return b.pay(row(map[string]any{"withholding_type_id": mine, "withholding_base": 100, "withholding_amount": tax, "idempotency_key": "once"}))
	}
	first, err := keyed(1)
	b.must("pay once", err)
	again, err := keyed(1)
	b.must("pay again", err)
	require.Equal(t, first["id"], again["id"])
	b.wantBalance("paid once", "2220", "", -1)
	if _, err := keyed(2); !apperr.IsConflict(err) {
		t.Fatalf("the same key with another tax = %v, want refused", err)
	}

	if err := b.fin.WithholdingTypes().Delete(b.ctx, mine); !apperr.IsConflict(err) {
		t.Fatalf("deleting a type in use = %v, want refused", err)
	}
	for _, rate := range []float64{0, 100, -1, 1.23456} {
		if _, err := b.fin.WithholdingTypes().Create(b.ctx, map[string]any{"code": fmt.Sprint(rate), "name": "Bad", "applies_to": "supplier", "rate": rate}); !apperr.IsClientStatus(err) {
			t.Fatalf("a rate of %v = %v, want refused", rate, err)
		}
	}
	report := other.mustCall("getWithholdingReport", map[string]any{"side": "supplier", "date_from": "2025-01-01", "date_to": "2025-12-31"})
	require.Empty(t, report["rows"])
	b.onlyTenantRows("withholding_types", other.tenantID)
}

// Instalments of a foreign bill at rates that do not divide evenly, each with
// tax deducted: the report is what the account holds after every step, and
// voiding them all takes each account back to where the bill left it.
func TestWithholdingOnForeignInstalmentsAndTheirVoids(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	for day, rate := range map[string]float64{"2025-01-01": 47.1357, "2025-01-20": 48.9731, "2025-01-25": 46.0009} {
		b.exec(b.ctx, `INSERT INTO exchange_rates (id, tenant_id, company_id, from_currency, to_currency, rate, effective_date) VALUES ($1, $2, $3, 'EUR', 'USD', $4, $5)`,
			uuid.NewString(), b.tenantID, b.companyID, rate, day)
	}
	kind := b.withholdingKind("supplier", 1.5, 0)
	supplier := b.create("Vendor", map[string]any{"name": "Instalment Supplier", "tax_treatment": "not_registered"})
	bill := b.issue("2025-01-05", 333.33, map[string]any{"invoice_type": "purchase", "supplier_id": supplier, "currency": "EUR"})
	owed := b.balance("2000", "")
	agree := func(step string) {
		t.Helper()
		report := b.mustCall("getWithholdingReport", map[string]any{"side": "supplier", "date_from": "2025-01-01", "date_to": "2099-12-31"})
		require.InDelta(t, -b.balance("2220", ""), amount(report, "withheld"), 1e-9, step)
		require.Zero(t, b.count(`SELECT count(*) FROM (SELECT 1 FROM transaction_ledgers WHERE tenant_id = $1 GROUP BY journal_id HAVING abs(sum(debit) - sum(credit)) > 0.000001) x`, b.tenantID), step)
		rec, err := b.fin.GetSubledgerReconciliation(b.ctx, financetypes.SubledgerReconciliationRequest{})
		b.must("reconcile", err)
		// What is left of a foreign document is converted whole, so it may be a
		// cent off the instalments converted one by one.
		require.InDelta(t, 0, rec.Payable.Difference+rec.Receivable.Difference, 0.0101, "%s: %+v", step, rec)
	}
	var paid []string
	for i, part := range []float64{111.11, 0.07, 99.99, 122.16} {
		row := b.mustPay(map[string]any{
			"payment_type": "disbursement", "amount": part, "currency": "EUR", "reference_type": "invoice", "reference_id": bill,
			"paid_at": []string{"2025-01-20", "2025-01-20", "2025-01-25", "2025-01-25"}[i], "withholding_type_id": map[bool]any{true: nil, false: kind}[part < 1],
		})
		paid = append(paid, crud.Stringify(row["id"]))
		agree("paid " + fmt.Sprint(part))
	}
	require.Equal(t, "paid", b.get("Invoice", bill)["status"])
	b.wantBalance("paid", "2000", "", 0)
	for _, id := range []string{paid[2], paid[0], paid[3], paid[1]} {
		b.mustCall("voidPaymentAccounting", map[string]any{"payment_id": id, "reason": "wrong"})
		agree("voided")
	}
	b.wantBalance("voided", "2000", "", owed)
	for _, code := range []string{"2220", "1010", "6950"} {
		b.wantBalance("voided", code, "", 0)
	}
	require.InDelta(t, 333.33, amount(b.get("Invoice", bill), "balance_due"), 1e-9)
}

// A customer pays more than a foreign invoice, less the tax it deducted. The
// rest is refunded, and undoing both leaves only the invoice.
func TestRefundOfAReceiptWithWithholding(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	for day, rate := range map[string]float64{"2025-01-01": 47.1357, "2025-01-20": 48.9731, "2025-01-25": 46.0009} {
		b.exec(b.ctx, `INSERT INTO exchange_rates (id, tenant_id, company_id, from_currency, to_currency, rate, effective_date) VALUES ($1, $2, $3, 'EUR', 'USD', $4, $5)`,
			uuid.NewString(), b.tenantID, b.companyID, rate, day)
	}
	kind := b.withholdingKind("customer", 3, 0)
	customer := b.create("Customer", map[string]any{"full_name": "Overpaid Customer", "tax_exempt": true})
	invoice := b.issue("2025-01-05", 100, map[string]any{"customer_id": customer, "currency": "EUR"})
	agree := func(step string) {
		t.Helper()
		report := b.mustCall("getWithholdingReport", map[string]any{"side": "customer", "date_from": "2025-01-01", "date_to": "2099-12-31"})
		require.InDelta(t, b.balance("1260", ""), amount(report, "withheld"), 1e-9, step)
		rec, err := b.fin.GetSubledgerReconciliation(b.ctx, financetypes.SubledgerReconciliationRequest{})
		b.must("reconcile", err)
		// What is left of a foreign document is converted whole, so it may be a
		// cent off the instalments converted one by one.
		require.InDelta(t, 0, rec.Payable.Difference+rec.Receivable.Difference, 0.0101, "%s: %+v", step, rec)
	}
	before := b.balance("1100", "")
	receipt := b.mustPay(map[string]any{
		"payment_type": "receipt", "amount": 133.33, "currency": "EUR", "reference_type": "invoice", "reference_id": invoice, "paid_at": "2025-01-20",
		"withholding_type_id": kind,
	})
	require.InDelta(t, 4, amount(receipt, "withholding_amount"), 1e-9)
	agree("received")
	refund := b.mustCall("refundCredit", map[string]any{"side": "customer", "party_id": customer, "amount": 33.33, "currency": "EUR", "payment_account_id": "1010", "date": "2025-01-25", "idempotency_key": uuid.NewString()})
	agree("refunded")
	b.wantBalance("refunded", "1100", "", 0)
	b.mustCall("voidPaymentAccounting", map[string]any{"payment_id": refund["payment_id"], "reason": "wrong"})
	agree("refund voided")
	b.mustCall("voidPaymentAccounting", map[string]any{"payment_id": receipt["id"], "reason": "wrong"})
	agree("receipt voided")
	b.wantBalance("voided", "1100", "", before)
	for _, code := range []string{"1260", "1010", "6950"} {
		b.wantBalance("voided", code, "", 0)
	}
}

// A payment still waiting to be posted whose amount is corrected deducts the
// tax of the corrected amount: the form changes the amount alone.
func TestCorrectedPendingPaymentDeductsTheTaxOfItsAmount(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	kind := b.withholdingKind("supplier", 10, 0)
	supplier := b.create("Vendor", map[string]any{"name": "Withheld Supplier", "withholding_type_id": kind})
	bill := b.issue("2025-01-10", 1000, map[string]any{"invoice_type": "purchase", "supplier_id": supplier})
	pending := b.mustPay(map[string]any{
		"payment_type": "disbursement", "amount": 570, "reference_type": "invoice", "reference_id": bill, "paid_at": "2025-01-20",
		"withholding_type_id": kind, "withholding_base": 500, "withholding_amount": 50, "status": "pending",
	})
	id := crud.Stringify(pending["id"])
	for amountPaid, tax := range map[float64]float64{1140: 100, 285: 25} {
		_, err := b.fin.Payments().Update(b.ctx, id, map[string]any{"amount": amountPaid})
		b.must("correct the amount", err)
		row := b.get("Payment", id)
		require.Equal(t, []float64{tax, tax * 10}, []float64{amount(row, "withholding_amount"), amount(row, "withholding_base")}, "paying %v", amountPaid)
	}
	_, err := b.fin.Payments().Update(b.ctx, id, map[string]any{"amount": 114, "withholding_base": 100, "withholding_amount": 9})
	b.must("say the tax", err)
	require.EqualValues(t, 9, amount(b.get("Payment", id), "withholding_amount"), "the tax a person says is kept")
	_, err = b.fin.Payments().Update(b.ctx, id, map[string]any{"withholding_type_id": b.withholdingKind("supplier", 3, 0), "withholding_rate": 50})
	b.must("another type", err)
	row := b.get("Payment", id)
	require.Equal(t, []float64{3, 100, 3}, []float64{amount(row, "withholding_amount"), amount(row, "withholding_base"), amount(row, "withholding_rate")})
	_, err = b.fin.Payments().Update(b.ctx, id, map[string]any{"amount": 114, "reference_number": "TRX-1"})
	b.must("same amount", err)
	require.EqualValues(t, 3, amount(b.get("Payment", id), "withholding_amount"))
	_, err = b.fin.Payments().Update(b.ctx, id, map[string]any{"status": "completed"})
	b.must("post", err)
	b.wantBalance("posted", "2220", "", -3)
	b.wantBalance("posted", "1010", "", -111)
	_, err = b.fin.Payments().Update(b.ctx, id, map[string]any{"withholding_rate": 50})
	b.must("the rate is the type's", err)
	require.EqualValues(t, 3, amount(b.get("Payment", id), "withholding_rate"))
}
