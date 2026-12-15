package jobs

import (
	"context"
	"testing"
	"time"
)

func TestNextDailyRun(t *testing.T) {
	at := 2 * time.Hour
	cases := []struct {
		now  string
		want string
	}{
		{"2026-09-25T00:30:00Z", "2026-09-25T02:00:00Z"},
		{"2026-09-25T02:00:00Z", "2026-09-26T02:00:00Z"},
		{"2026-09-25T13:00:00Z", "2026-09-26T02:00:00Z"},
		// Non-UTC input is normalized to the UTC wall clock.
		{"2026-09-25T04:30:00+03:00", "2026-09-25T02:00:00Z"},
	}
	for _, tc := range cases {
		now, _ := time.Parse(time.RFC3339, tc.now)
		want, _ := time.Parse(time.RFC3339, tc.want)
		// 04:30+03:00 is 01:30Z, so that day's 02:00Z is next.
		if got := nextDailyRun(now, at); !got.Equal(want) {
			t.Errorf("nextDailyRun(%s) = %s, want %s", tc.now, got, want)
		}
	}
}

func TestRunDailyLocked_RunsJobWithoutDB(t *testing.T) {
	ran := 0
	runDailyLocked(context.Background(), nil, "test-daily", AdvisoryLockKeyPOSReconciliation, time.Now(), func(context.Context) error {
		ran++
		return nil
	})
	if ran != 1 {
		t.Fatalf("job ran %d times, want 1", ran)
	}
}

func TestRunDailyAt_StopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		RunDailyAt(ctx, nil, "test-daily", AdvisoryLockKeyPOSReconciliation, 2*time.Hour, func(context.Context) error { return nil })
		close(done)
	}()
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("RunDailyAt did not return after cancel")
	}
}
