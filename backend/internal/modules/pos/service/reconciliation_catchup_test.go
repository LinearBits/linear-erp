package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The job fires once a day. A server that was down at that moment must not
// leave a day unchecked for good: each run covers the last few company days.
func TestRunDailyCoversDaysMissedDuringDowntime(t *testing.T) {
	inner := testutil.NewMockEntityRepository()
	session := func(id, closedAt string) {
		inner.Seed("CashierSession", map[string]any{
			"id": id, "tenant_id": "t1", "company_id": "c1", "status": "closed", "closed_at": closedAt,
			"opening_balance": 10.0, "expected_balance": 10.0, "closing_balance": 10.0,
		})
	}
	session("yesterday", "2026-09-03T10:00:00Z")
	session("missed-run", "2026-09-02T10:00:00Z") // the 3 Sep run never happened
	session("missed-two", "2026-09-01T10:00:00Z")
	session("too-old", "2026-08-31T10:00:00Z")
	session("today", "2026-09-04T09:00:00Z") // still open business: not yet a closed day

	// failFor makes one session's ledger read fail, so the error names which
	// sessions the pass reached.
	for _, tc := range []struct {
		session string
		reached bool
	}{{"yesterday", true}, {"missed-run", true}, {"missed-two", true}, {"too-old", false}, {"today", false}} {
		job := NewReconciliationJob(&countingEntityRepo{EntityRepository: inner}, ledgerRepo{failFor: tc.session, calls: map[string]int{}},
			reconciliationSystemLookup{}, func(context.Context, string, string) bool { return true })
		job.now = func() time.Time { return time.Date(2026, 9, 4, 12, 0, 0, 0, time.UTC) }
		err := job.RunDaily(context.Background())
		reached := err != nil && strings.Contains(err.Error(), "db down")
		if reached != tc.reached {
			t.Errorf("session closed on %q: reached=%v, want %v (err=%v)", tc.session, reached, tc.reached, err)
		}
	}
}
