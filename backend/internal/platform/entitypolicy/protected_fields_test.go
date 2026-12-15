package entitypolicy

import (
	"strings"
	"testing"
	"time"
)

func TestCheckProtectedFieldChange(t *testing.T) {
	cases := []struct {
		name     string
		entity   string
		existing map[string]any
		patch    map[string]any
		wantErr  bool
	}{
		{"gift card balance change", "GiftCard", map[string]any{"current_balance": 50.0}, map[string]any{"current_balance": 500}, true},
		{"gift card balance echoed", "GiftCard", map[string]any{"current_balance": 50.0}, map[string]any{"current_balance": "50.00", "notes": "x"}, false},
		{"invoice amount_paid", "Invoice", map[string]any{"status": "draft", "amount_paid": 0.0}, map[string]any{"amount_paid": 10}, true},
		{"draft invoice total", "Invoice", map[string]any{"status": "draft", "total": 10.0}, map[string]any{"total": 20}, true},
		{"draft invoice lines", "Invoice", map[string]any{"status": "draft", "discount": 0.0}, map[string]any{"discount": 5}, false},
		{"sent invoice lines", "Invoice", map[string]any{"status": "sent", "discount": 0.0}, map[string]any{"discount": 5}, true},
		{"invoice number", "Invoice", map[string]any{"status": "sent", "invoice_number": "INV-1"}, map[string]any{"invoice_number": "X"}, true},
		{"sent invoice total", "Invoice", map[string]any{"status": "sent", "total": 10.0}, map[string]any{"total": 20}, true},
		{"sent invoice customer", "Invoice", map[string]any{"status": "sent", "customer_id": "c1"}, map[string]any{"customer_id": "c2"}, true},
		{"sent invoice date", "Invoice", map[string]any{"status": "sent", "invoice_date": "2026-09-01"}, map[string]any{"invoice_date": "2026-08-01"}, true},
		{"sent invoice date echoed", "Invoice", map[string]any{"status": "sent", "invoice_date": time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)}, map[string]any{"invoice_date": "2026-09-01"}, false},
		{"draft invoice date", "Invoice", map[string]any{"status": "draft", "invoice_date": "2026-09-01"}, map[string]any{"invoice_date": "2026-08-01"}, false},
		{"completed payment direction", "Payment", map[string]any{"status": "completed", "direction": "in"}, map[string]any{"direction": "out"}, true},
		{"pending payment customer", "Payment", map[string]any{"status": "pending", "customer_id": "c1"}, map[string]any{"customer_id": "c2"}, false},
		{"vendor balance change", "Vendor", map[string]any{"current_balance": 120.0}, map[string]any{"current_balance": 0}, true},
		{"vendor edit echoes balance", "Vendor", map[string]any{"current_balance": 120.0}, map[string]any{"name": "Acme", "current_balance": "120"}, false},
		{"product price", "Product", map[string]any{"price": 1.0}, map[string]any{"price": 2}, false},
		{"promotion usage reset", "Promotion", map[string]any{"current_uses": 5.0}, map[string]any{"current_uses": 0}, true},
		{"coupon usage reset", "Coupon", map[string]any{"current_uses": 5.0}, map[string]any{"current_uses": 0}, true},
		{"promotion name edit", "Promotion", map[string]any{"current_uses": 5.0}, map[string]any{"name": "x", "current_uses": 5}, false},
	}
	for _, c := range cases {
		err := CheckProtectedFieldChange(c.entity, c.existing, c.patch)
		if (err != nil) != c.wantErr {
			t.Errorf("%s: err=%v wantErr=%v", c.name, err, c.wantErr)
		}
	}
}

// A database whose session zone is not UTC renders a stored date as local
// midnight ("2026-09-02T00:00:00+03:00"): the form's echo of that day is not a
// change, and the UTC day before it is.
func TestProtectedDateEchoUsesTheDayTheTimestampIsWrittenWith(t *testing.T) {
	cases := []struct {
		name    string
		stored  any
		patch   any
		changed bool
	}{
		{"local midnight echoed as its day", "2026-09-02T00:00:00+03:00", "2026-09-02", false},
		{"local midnight against its UTC day", "2026-09-02T00:00:00+03:00", "2026-09-01", true},
		{"UTC midnight echoed as its day", "2026-09-02T00:00:00+00:00", "2026-09-02", false},
		{"UTC evening against the next day", "2026-09-01T21:30:00+00:00", "2026-09-02", true},
		{"same instant in two zones", "2026-09-02T00:00:00+03:00", "2026-09-01T21:00:00.000Z", false},
		{"stored date against a timestamp written on that day", "2026-09-01", "2026-09-01T00:00:00+03:00", false},
		{"stored date against a timestamp written the day before", "2026-09-01", "2026-08-31T21:00:00.000Z", true},
	}
	for _, c := range cases {
		err := CheckProtectedFieldChange("Invoice",
			map[string]any{"status": "sent", "invoice_date": c.stored},
			map[string]any{"invoice_date": c.patch})
		if (err != nil) != c.changed {
			t.Errorf("%s: err=%v, want changed=%v", c.name, err, c.changed)
		}
		if got := len(ChangedFields(map[string]any{"invoice_date": c.stored}, map[string]any{"invoice_date": c.patch}, []string{"invoice_date"})) > 0; got != c.changed {
			t.Errorf("%s: ChangedFields reports changed=%v, want %v", c.name, got, c.changed)
		}
	}
}

func TestStripProtectedCreateFields(t *testing.T) {
	p := map[string]any{"total_points": 1e6, "customer_id": "c"}
	StripProtectedCreateFields("LoyaltyAccount", p)
	if _, ok := p["total_points"]; ok || p["customer_id"] != "c" {
		t.Fatalf("payload = %#v", p)
	}
}

func TestExpenseAmountAndPaymentLocked(t *testing.T) {
	for status, wantErr := range map[string]bool{"draft": false, "rejected": false, "pending": true, "approved": true, "paid": true, "cancelled": true} {
		err := CheckProtectedFieldChange("Expense", map[string]any{"status": status, "amount": 40.0}, map[string]any{"amount": 400.0})
		if (err != nil) != wantErr {
			t.Errorf("status %s: err=%v", status, err)
		}
		err = CheckProtectedFieldChange("Expense", map[string]any{"status": status, "paid_by": "emp-1"}, map[string]any{"paid_by": "emp-2"})
		if (err != nil) != wantErr {
			t.Errorf("status %s: paid_by change err=%v", status, err)
		}
	}
	// What picks the account and the day, and the record of a till payout,
	// stay as they were booked; an echo of the stored value passes.
	booked := map[string]any{"status": "paid", "category": "rent", "expense_date": "2026-09-01",
		"raw_payload": map[string]any{"session_id": "s-1", "payment_method": "cash"}}
	for f, next := range map[string]any{"category": "travel", "expense_date": "2026-10-01", "raw_payload": map[string]any{}} {
		if err := CheckProtectedFieldChange("Expense", booked, map[string]any{f: next}); err == nil {
			t.Errorf("%s of a paid expense changed by a generic update", f)
		}
		if err := CheckProtectedFieldChange("Expense", booked, map[string]any{f: booked[f]}); err != nil {
			t.Errorf("%s echoed unchanged: %v", f, err)
		}
		draft := map[string]any{"status": "draft", f: booked[f]}
		if err := CheckProtectedFieldChange("Expense", draft, map[string]any{f: next}); err != nil {
			t.Errorf("%s of a draft: %v", f, err)
		}
	}
	for _, f := range []string{"paid_at", "reimbursed_by_id"} {
		if err := CheckProtectedFieldChange("Expense", map[string]any{"status": "approved"}, map[string]any{f: "x"}); err == nil {
			t.Errorf("%s changed by a generic update", f)
		}
		p := map[string]any{"amount": 5.0, f: "x"}
		StripProtectedCreateFields("Expense", p)
		if _, ok := p[f]; ok || p["amount"] != 5.0 {
			t.Errorf("create payload = %#v", p)
		}
	}
}

func TestRejectionReasonWrittenOnlyByReject(t *testing.T) {
	for _, entity := range []string{"Timesheet", "Expense"} {
		for _, status := range []string{"draft", "rejected", "submitted"} {
			err := CheckProtectedFieldChange(entity, map[string]any{"status": status, "rejection_reason": "late"}, map[string]any{"rejection_reason": "fine"})
			if err == nil {
				t.Errorf("%s %s: rejection_reason changed by a generic update", entity, status)
			}
		}
		if err := CheckProtectedFieldChange(entity, map[string]any{"status": "rejected"}, map[string]any{"rejection_reason": ""}); err != nil {
			t.Errorf("%s: echoed empty reason rejected: %v", entity, err)
		}
		p := map[string]any{"name": "x", "rejection_reason": "seeded"}
		StripProtectedCreateFields(entity, p)
		if _, ok := p["rejection_reason"]; ok {
			t.Errorf("%s: create kept rejection_reason", entity)
		}
	}
}

// Customer balances move only through their services, never a direct patch.
func TestCustomerBalancePatchIsRefused(t *testing.T) {
	for _, patch := range []map[string]any{{"account_balance": 90.0}, {"store_credit_balance": 5}} {
		err := CheckProtectedFieldChange("Customer", map[string]any{"account_balance": 100.0, "store_credit_balance": 0.0}, patch)
		if err == nil || !strings.Contains(err.Error(), "cannot be changed by a direct update") {
			t.Fatalf("patch %v: err = %v", patch, err)
		}
	}
	if err := CheckProtectedFieldChange("Customer", map[string]any{"account_balance": 100.0}, map[string]any{"account_balance": "100", "full_name": "x"}); err != nil {
		t.Fatalf("echoed balance refused: %v", err)
	}
}

func TestCustomerSubscriptionBillingFieldsAreManaged(t *testing.T) {
	create := map[string]any{"customer_id": "c", "amount": 10, "next_billing_date": "2026-10-01",
		"current_period_start": "2026-01-01", "last_invoice_id": "inv-1", "started_at": "x"}
	StripProtectedCreateFields("CustomerSubscription", create)
	for _, f := range []string{"current_period_start", "last_invoice_id", "started_at"} {
		if _, ok := create[f]; ok {
			t.Fatalf("%s must be stripped from a generic create", f)
		}
	}
	if create["next_billing_date"] != "2026-10-01" {
		t.Fatal("the first billing date is chosen on create")
	}
	pending := map[string]any{"status": "pending", "next_billing_date": "2026-10-01", "billing_cycle": "monthly"}
	if err := CheckProtectedFieldChange("CustomerSubscription", pending, map[string]any{"next_billing_date": "2026-11-01"}); err != nil {
		t.Fatalf("a pending subscription's schedule is editable: %v", err)
	}
	active := map[string]any{"status": "active", "next_billing_date": "2026-10-01", "billing_cycle": "monthly", "last_invoice_id": "inv-1"}
	for _, patch := range []map[string]any{
		{"next_billing_date": "2026-11-01"},
		{"billing_cycle": "annually"},
		{"last_invoice_id": "inv-2"},
	} {
		if err := CheckProtectedFieldChange("CustomerSubscription", active, patch); err == nil {
			t.Fatalf("patch %v must be refused on an active subscription", patch)
		}
	}
	if err := CheckProtectedFieldChange("CustomerSubscription", active, map[string]any{"amount": 20, "next_billing_date": "2026-10-01"}); err != nil {
		t.Fatalf("amount stays editable and an echoed schedule passes: %v", err)
	}
}
