package service

import (
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/possettings"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestCalendarDaysBetweenUsesCompanyDates(t *testing.T) {
	for _, tc := range []struct {
		name, zone, sale, now string
		want                  int
	}{
		{"spring forward", "America/New_York", "2026-03-08T12:00:00-04:00", "2026-03-09T12:00:00-04:00", 1},
		{"spring forward window", "America/New_York", "2026-03-01T12:00:00-05:00", "2026-04-01T12:00:00-04:00", 31},
		{"fall back", "America/New_York", "2026-11-01T12:00:00-05:00", "2026-11-02T12:00:00-05:00", 1},
		{"company midnight", "Asia/Tokyo", "2026-10-02T14:59:00Z", "2026-10-02T15:01:00Z", 1},
		{"same company day", "Asia/Tokyo", "2026-10-02T15:01:00Z", "2026-10-03T14:59:00Z", 0},
		{"future sale", "UTC", "2026-10-04T00:00:00Z", "2026-10-03T00:00:00Z", 0},
		{"leap day", "UTC", "2024-02-28T00:00:00Z", "2024-03-01T00:00:00Z", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			loc, err := time.LoadLocation(tc.zone)
			if err != nil {
				t.Fatal(err)
			}
			sale, err := time.Parse(time.RFC3339, tc.sale)
			if err != nil {
				t.Fatal(err)
			}
			now, err := time.Parse(time.RFC3339, tc.now)
			if err != nil {
				t.Fatal(err)
			}
			if got := calendarDaysBetween(sale, now, loc); got != tc.want {
				t.Fatalf("calendar days = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestValidateReturnUsesCalendarWindowThroughLastDay(t *testing.T) {
	now := time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		ageDays int
		valid   bool
	}{
		{ageDays: possettings.Defaults.ReturnWindowDays, valid: true},
		{ageDays: possettings.Defaults.ReturnWindowDays + 1, valid: false},
	} {
		repo := testutil.NewMockEntityRepository()
		repo.Seed("Sale", map[string]any{
			"id": "s1", "tenant_id": "t1", "company_id": "c1", "status": "completed",
			"created_at": today.AddDate(0, 0, -tc.ageDays).Format(time.RFC3339),
			"items":      []any{map[string]any{"product_id": "p1", "quantity": 1.0, "line_total": 10.0}},
		})
		engine := testReturnEngine(repo)
		engine.now = func() time.Time { return now }
		out, err := engine.ValidateReturn(adminReturnCtx(), plugincaps.ValidateReturnRequest{
			SaleID: "s1", Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}},
			SkipRefundAuthority: true,
		})
		if err != nil || out == nil || out.Valid != tc.valid {
			t.Fatalf("sale age %d days: return=%+v err=%v, want valid=%v", tc.ageDays, out, err, tc.valid)
		}
		if !tc.valid && out.ReasonCode != plugincaps.ReturnRefusalWindowExpired {
			t.Fatalf("sale age %d days: refusal=%+v, want expired window", tc.ageDays, out)
		}
	}
}

// An offline return made on the last day of the window and synced the next
// day is in its window: the window runs to when the terminal queued it. A
// queued time in the future is not believed.
func TestValidateReturnMeasuresTheWindowToTheQueuedTime(t *testing.T) {
	now := time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	lastDay := now.AddDate(0, 0, -1)
	tomorrow := now.AddDate(0, 0, 1)
	for _, tc := range []struct {
		name  string
		asOf  *time.Time
		valid bool
	}{
		{name: "synced a day late", asOf: &lastDay, valid: true},
		{name: "online", asOf: nil, valid: false},
		{name: "queued in the future", asOf: &tomorrow, valid: false},
	} {
		repo := testutil.NewMockEntityRepository()
		repo.Seed("Sale", map[string]any{
			"id": "s1", "tenant_id": "t1", "company_id": "c1", "status": "completed",
			"created_at": today.AddDate(0, 0, -(possettings.Defaults.ReturnWindowDays + 1)).Format(time.RFC3339),
			"items":      []any{map[string]any{"product_id": "p1", "quantity": 1.0, "line_total": 10.0}},
		})
		engine := testReturnEngine(repo)
		engine.now = func() time.Time { return now }
		out, err := engine.ValidateReturn(adminReturnCtx(), plugincaps.ValidateReturnRequest{
			SaleID: "s1", Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}},
			SkipRefundAuthority: true, AsOf: tc.asOf,
		})
		if err != nil || out == nil || out.Valid != tc.valid {
			t.Fatalf("%s: return=%+v err=%v, want valid=%v", tc.name, out, err, tc.valid)
		}
	}
}
