package jobs

import (
	"context"
	"testing"
	"time"
)

func TestRestartBackoff(t *testing.T) {
	if got := nextRestartBackoff(8*time.Second, time.Second, true); got != time.Second {
		t.Fatalf("stable reset = %s", got)
	}
	if got := cappedDoubleBackoff(20*time.Second, 30*time.Second); got != 30*time.Second {
		t.Fatalf("capped = %s", got)
	}
	if panicEventMarker(true) != "jobs.panic.critical" {
		t.Fatal("critical marker")
	}
	long := make([]byte, 9*1024)
	if got := truncateDebugStack(string(long)); len(got) <= 8*1024 {
		t.Fatal("expected truncated stack marker")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if waitForRestartBackoff(ctx, time.Second) {
		t.Fatal("cancelled context should not wait")
	}
	if !waitForRestartBackoff(context.Background(), time.Millisecond) {
		t.Fatal("short backoff should complete")
	}
	if jobHealthLabel(StatusFailed) != "failed" || jobHealthLabel(StatusRunning) != "ok" {
		t.Fatal("health label")
	}
}
