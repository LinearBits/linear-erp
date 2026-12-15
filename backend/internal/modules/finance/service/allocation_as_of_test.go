package service

import (
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestEndOfLocalDay_UsesLocation(t *testing.T) {
	t.Parallel()
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	got, err := endOfLocalDay(loc, "2024-01-01", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2024, 1, 1, 23, 59, 59, int(time.Second-time.Nanosecond), loc)
	if !got.Equal(want) {
		t.Fatalf("as of = %v, want %v", got, want)
	}
	if _, err := endOfLocalDay(time.UTC, "not-a-date", time.Time{}); err == nil {
		t.Fatal("expected invalid date error")
	}
	now := time.Date(2026, 10, 7, 21, 40, 0, 0, time.UTC) // 00:40 on Oct 8 in Cairo
	cairo, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		t.Fatal(err)
	}
	today, err := endOfLocalDay(cairo, "", now)
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 10, 8, 23, 59, 59, int(time.Second-time.Nanosecond), cairo); !today.Equal(want) {
		t.Fatalf("as of today = %v, want the end of the company day %v", today, want)
	}
}

// An allocation is dated the company's calendar day, the day its payment's
// journal is dated: at 22:30 UTC a Riyadh company is on the next day. A date
// the caller gave is kept.
func TestAllocationIsDatedTheCompanyDay(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD", "timezone": "Asia/Riyadh"})
	mock.Seed("Invoice", map[string]any{
		"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "customer_id": "customer-1",
		"invoice_type": "sales", "status": "sent", "currency": "USD", "total": 10.0,
		"amount_paid": 0.0, "balance_due": 10.0,
	})
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{journalsByKey: journaledInvoices("inv-1")})
	for _, tc := range []struct {
		source string
		on     time.Time
		want   string
	}{
		{"pay-1", time.Date(2026, 10, 5, 22, 30, 0, 0, time.UTC), "2026-10-06"},
		{"pay-2", time.Date(2026, 10, 5, 0, 0, 0, 0, time.UTC), "2026-10-05"},
	} {
		inv, err := svc.lockInvoiceRow(ctx, "t1", "c1", "inv-1")
		if err != nil {
			t.Fatal(err)
		}
		a, err := svc.allocate(ctx, "t1", "c1", inv, types.AllocationPayment, tc.source, 5, tc.on, "")
		if err != nil {
			t.Fatal(err)
		}
		if got := a.AllocatedOn.Format(time.DateOnly); got != tc.want {
			t.Fatalf("%s allocated on %s, want %s", tc.source, got, tc.want)
		}
	}
}
