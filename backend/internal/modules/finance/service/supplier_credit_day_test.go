package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A bill received in Cairo on December 22 is stored at 22:00 UTC the day
// before. Its credit note must see it as December 22, as the ledger does.
func TestInvoiceDayIsTheCompanysDay(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "timezone": "Africa/Cairo"})
	svc, ctx, _ := newRefundTestService(t, mock)
	for name, tc := range map[string]struct {
		row  map[string]any
		want string
	}{
		"midnight at the company": {map[string]any{"invoice_date": "2026-12-21T22:00:00Z"}, "2026-12-22"},
		"a day picked on a form":  {map[string]any{"invoice_date": "2026-12-22T00:00:00Z"}, "2026-12-22"},
		"no date of its own":      {map[string]any{"created_at": "2026-12-22T23:13:06Z"}, "2026-12-23"},
	} {
		if got := svc.invoiceDay(ctx, "c1", tc.row); got != tc.want {
			t.Errorf("%s: %s, want %s", name, got, tc.want)
		}
	}
}
