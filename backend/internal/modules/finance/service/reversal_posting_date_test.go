package service

import (
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The reversal of a void lands on the original journal's day while that
// period takes postings, and on today once it is closed or locked.
func TestReversalPostingDateLeavesClosedPeriodsAlone(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	for id, p := range map[string][3]string{
		"p-locked": {"2026-08-01", "2026-08-31", "locked"},
		"p-closed": {"2026-09-01", "2026-09-30", "closed"},
		"p-open":   {"2026-10-01", "2026-10-31", "open"},
	} {
		mock.Seed("FiscalPeriod", map[string]any{
			"id": id, "tenant_id": "t1", "company_id": "c1", "name": id,
			"start_date": p[0], "end_date": p[1], "status": p[2],
		})
	}
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})
	today := localAccountingDay(time.Now(), time.UTC)
	day := func(s string) time.Time { d, _ := time.Parse(time.DateOnly, s); return d }
	for original, want := range map[string]time.Time{
		"2026-08-15": today,             // locked: nothing posts into it
		"2026-09-10": today,             // closed: its balances stay as closed
		"2026-10-05": day("2026-10-05"), // open: the two cancel inside the period
	} {
		got, err := svc.reversalPostingDate(ctx, "t1", "c1", day(original))
		if err != nil {
			t.Fatalf("%s: %v", original, err)
		}
		if !got.Equal(want) {
			t.Errorf("reversal of a journal dated %s is dated %s, want %s", original, got.Format(time.DateOnly), want.Format(time.DateOnly))
		}
	}
	if got, err := svc.reversalPostingDate(ctx, "t1", "c1", time.Time{}); err != nil || !got.Equal(today) {
		t.Errorf("undated original: %v %v, want today", got, err)
	}
}
