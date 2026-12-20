package pluginkit

import (
	"context"
	"errors"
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
