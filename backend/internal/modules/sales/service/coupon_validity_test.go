package service

import (
	"testing"
	"time"
)

func TestCouponIneligibility_Validity(t *testing.T) {
	cairo, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		t.Skip("tzdata unavailable")
	}
	// 2026-12-31 22:00 Cairo time (UTC+2) = 20:00 UTC.
	lateOnLastDay := time.Date(2026, 12, 31, 20, 0, 0, 0, time.UTC)
	nextDay := time.Date(2027, 1, 1, 8, 0, 0, 0, time.UTC)
	tests := []struct {
		name   string
		coupon map[string]any
		now    time.Time
		loc    *time.Location
		want   string
	}{
		{name: "date-only end is inclusive", coupon: map[string]any{"status": "active", "valid_to": "2026-12-31"}, now: lateOnLastDay, loc: cairo},
		{name: "date-only end expires the next day", coupon: map[string]any{"status": "active", "valid_to": "2026-12-31"}, now: nextDay, loc: cairo, want: "coupon has expired"},
		{name: "midnight UTC end timestamp is inclusive", coupon: map[string]any{"status": "active", "valid_to": "2026-12-31T00:00:00Z"}, now: lateOnLastDay, loc: cairo},
		{name: "exact end time is honoured", coupon: map[string]any{"status": "active", "valid_to": "2026-12-31T12:00:00Z"}, now: lateOnLastDay, loc: time.UTC, want: "coupon has expired"},
		{name: "unreadable end date fails closed", coupon: map[string]any{"status": "active", "valid_to": "31/12/2026"}, now: nextDay, loc: time.UTC, want: "coupon has an unreadable end date"},
		{name: "date-only start", coupon: map[string]any{"status": "active", "valid_from": "2027-01-02"}, now: nextDay, loc: time.UTC, want: "coupon is not yet active"},
		{name: "status is case-insensitive", coupon: map[string]any{"status": "Active"}, now: nextDay, loc: time.UTC},
		{name: "inactive status", coupon: map[string]any{"status": "Paused"}, now: nextDay, loc: time.UTC, want: "coupon is paused"},
		{name: "missing status is not active", coupon: map[string]any{}, now: nextDay, loc: time.UTC, want: "coupon is "},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := couponIneligibility(tc.coupon, tc.now, tc.loc); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
