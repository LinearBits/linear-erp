package jobs

import (
	"math"
	"testing"
	"time"
)

func TestAuditBackoffSaturatesWithoutOverflow(t *testing.T) {
	for _, tc := range []struct{ current, maximum, want time.Duration }{
		{time.Duration(math.MaxInt64/2 + 1), time.Duration(math.MaxInt64), time.Duration(math.MaxInt64)},
		{20 * time.Second, 10 * time.Second, 10 * time.Second},
		{3 * time.Second, 10 * time.Second, 6 * time.Second},
		{-time.Second, time.Second, 0},
		{time.Second, 0, 0},
	} {
		if got := cappedDoubleBackoff(tc.current, tc.maximum); got != tc.want {
			t.Fatalf("backoff(%v,%v)=%v want %v", tc.current, tc.maximum, got, tc.want)
		}
	}
}
