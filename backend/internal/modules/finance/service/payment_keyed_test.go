package service

import (
	"testing"
	"time"
)

func TestSamePaymentRequestUsesStoredTimestampPrecision(t *testing.T) {
	stored := map[string]any{
		"amount":  25,
		"paid_at": time.Date(2026, 12, 29, 12, 0, 0, 123456000, time.UTC),
	}
	for _, tc := range []struct {
		name   string
		paidAt any
		want   bool
	}{
		{"same instant", "2026-12-29T07:00:00.123456-05:00", true},
		{"submicrosecond precision", "2026-12-29T12:00:00.123456123Z", true},
		{"rounded to the stored microsecond", "2026-12-29T12:00:00.123455789Z", true},
		{"binary timestamp", stored["paid_at"].(time.Time).Add(789 * time.Nanosecond), true},
		{"different microsecond", "2026-12-29T12:00:00.123457Z", false},
		{"invalid date", "invalid", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sent := map[string]any{"amount": 25, "paid_at": tc.paidAt}
			if got := samePaymentRequest(stored, sent); got != tc.want {
				t.Fatalf("samePaymentRequest = %t, want %t", got, tc.want)
			}
		})
	}
}
