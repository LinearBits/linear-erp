package jobs

import (
	"context"
	"testing"
)

// A panicking tick is logged and the loop calling it carries on.
func TestRecoverTick_KeepsTheLoopAlive(t *testing.T) {
	ran := 0
	for range 2 {
		recoverTick(context.Background(), "job.test.tick", func() {
			ran++
			panic("bad row")
		})
	}
	if ran != 2 {
		t.Fatalf("ticks run = %d, want 2", ran)
	}
}
