package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Paid in parts, a bill has the same tax deducted as paid at once, and the part
// that is its sales tax has none.
func TestWithholdingOnABillPaidInParts(t *testing.T) {
	kind := types.WithholdingType{Rate: 1}
	bill := map[string]any{"total": 1140.0, "tax": 140.0, "amount_paid": 0.0}
	if base, tax := withholdingOn(kind, bill, 1140, 2); base != 1000 || tax != 10 {
		t.Fatalf("whole bill: base %v tax %v, want 1000 and 10", base, tax)
	}
	var bases, taxes float64
	for _, part := range []float64{333.33, 333.33, 473.34} {
		base, tax := withholdingOn(kind, bill, part, 2)
		bases, taxes = bases+base, taxes+tax
		bill["amount_paid"] = bill["amount_paid"].(float64) + part
	}
	if money.Round(bases, 2) != 1000 || money.Round(taxes, 2) != 10 {
		t.Fatalf("in parts: base %v tax %v, want 1000 and 10", bases, taxes)
	}
}

func TestWithholdingOnAccountTakesTheWholeAmount(t *testing.T) {
	kind := types.WithholdingType{Rate: 0.5}
	if base, tax := withholdingOn(kind, nil, 200, 3); base != 200 || tax != 1 {
		t.Fatalf("on account: base %v tax %v, want 200 and 1", base, tax)
	}
	// More than the bill is owed: the rest is on account.
	bill := map[string]any{"total": 114.0, "tax": 14.0, "amount_paid": 0.0}
	if base, tax := withholdingOn(types.WithholdingType{Rate: 10}, bill, 164, 2); base != 150 || tax != 15 {
		t.Fatalf("overpaid: base %v tax %v, want 150 and 15", base, tax)
	}
}

func TestCheckWithholdingType(t *testing.T) {
	good := func() map[string]any {
		return map[string]any{"code": " S1 ", "name": "Services", "applies_to": "supplier", "rate": 3.0, "minimum_amount": 300.0}
	}
	row := good()
	if err := checkWithholdingType(row); err != nil || row["code"] != "S1" {
		t.Fatalf("a good type: %v, code %q", err, row["code"])
	}
	for field, value := range map[string]any{"rate": 0.0, "applies_to": "employee", "minimum_amount": -1.0} {
		bad := good()
		bad[field] = value
		if checkWithholdingType(bad) == nil {
			t.Errorf("%s = %v was accepted", field, value)
		}
	}
	for _, rate := range []any{100.0, -3.0, 0.00001, "x"} {
		if checkWithholdingType(map[string]any{"rate": rate}) == nil {
			t.Errorf("rate %v was accepted", rate)
		}
	}
}

func TestStampPaymentWithholdingEnforcesMinimumAndDate(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	mock.Seed("WithholdingType", map[string]any{
		"id": "wt-1", "tenant_id": "t1", "company_id": "c1",
		"code": "W1", "name": "Services", "applies_to": "supplier",
		"rate": 5.0, "minimum_amount": 500.0, "is_active": true,
	})
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})

	// Below minimum_amount must be rejected.
	below := map[string]any{
		"tenant_id": "t1", "company_id": "c1", "payment_type": "disbursement",
		"currency": "USD", "amount": 200.0, "withholding_type_id": "wt-1",
	}
	if err := svc.stampPaymentWithholding(ctx, below, 2); err == nil {
		t.Fatal("expected error for payment below withholding minimum_amount")
	}

	// Malformed certificate dates of any length must be rejected.
	for _, bad := range []string{"2026-1-5", "not-a-date", "2026-01-15T00:00:00Z", "2026-02-30"} {
		doc := map[string]any{
			"tenant_id": "t1", "company_id": "c1", "payment_type": "disbursement",
			"currency": "USD", "amount": 600.0, "withholding_type_id": "wt-1",
			"withholding_certificate_date": bad,
		}
		if err := svc.stampPaymentWithholding(context.Background(), doc, 2); err == nil {
			t.Errorf("expected error for malformed certificate date %q", bad)
		}
	}

	// Valid YYYY-MM-DD passes.
	okDoc := map[string]any{
		"tenant_id": "t1", "company_id": "c1", "payment_type": "disbursement",
		"currency": "USD", "amount": 600.0, "withholding_type_id": "wt-1",
		"withholding_certificate_date": "2026-03-15",
	}
	if err := svc.stampPaymentWithholding(ctx, okDoc, 2); err != nil {
		t.Fatalf("expected valid date to pass, got %v", err)
	}
}
