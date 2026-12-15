package jobs

import (
	"context"
	"testing"
	"time"
)

func TestRunPeriodic_CancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var n int
	RunPeriodic(ctx, "test-job", time.Millisecond, "e.started", "e.stopped", func() { n++ })
	if n != 1 {
		t.Fatalf("expected one run, got %d", n)
	}
}

func TestRunPeriodic_ZeroIntervalUsesDefault(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var n int
	RunPeriodic(ctx, "test-job", 0, "e.started", "e.stopped", func() { n++ })
	if n != 1 {
		t.Fatalf("expected one run, got %d", n)
	}
}
