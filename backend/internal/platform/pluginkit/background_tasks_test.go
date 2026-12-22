package pluginkit

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
)

func TestBackgroundTasksDrain(t *testing.T) {
	var tasks BackgroundTasks
	if err := tasks.Drain(context.Background()); err != nil {
		t.Fatalf("drain with nothing running: %v", err)
	}

	release := make(chan struct{})
	finished := false
	tasks.Go(func() {
		<-release
		finished = true
	})
	ended, cancel := context.WithCancel(context.Background())
	cancel()
	if err := tasks.Drain(ended); !errors.Is(err, context.Canceled) {
		t.Fatalf("drain past its context = %v, want it cancelled", err)
	}

	close(release)
	if err := tasks.Drain(context.Background()); err != nil || !finished {
		t.Fatalf("drain = %v, finished = %v; want the task waited for", err, finished)
	}
}

// A drain that gave up leaves nothing behind that a later task could trip over:
// the next drain still waits for that task.
func TestBackgroundTasksWorkAfterAnAbandonedDrain(t *testing.T) {
	var tasks BackgroundTasks
	ended, cancel := context.WithCancel(context.Background())
	cancel()
	for i := range 2000 {
		release := make(chan struct{})
		var ran atomic.Bool
		tasks.Go(func() {
			<-release
			ran.Store(true)
		})
		if err := tasks.Drain(ended); err == nil {
			t.Fatalf("round %d: drain did not wait for the running task", i)
		}
		close(release)
		if err := tasks.Drain(context.Background()); err != nil || !ran.Load() {
			t.Fatalf("round %d: drain = %v, task finished = %v", i, err, ran.Load())
		}
	}
}
