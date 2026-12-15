package commands

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/audit"
)

func TestBWC403_CommandBacklogMetrics(t *testing.T) {
	pool := audit.NewWorkerPool(nil, 1, 1)

	if !pool.Submit(audit.WorkItem{Payload: map[string]any{"command": "a"}}) {
		t.Fatal("first submit should succeed")
	}
	if pool.Submit(audit.WorkItem{Payload: map[string]any{"command": "b"}}) {
		t.Fatal("second submit should drop when queue full")
	}

	stats := pool.Stats()
	if stats.Submitted != 1 {
		t.Fatalf("submitted=%d want 1", stats.Submitted)
	}
	if stats.Dropped != 1 {
		t.Fatalf("dropped=%d want 1", stats.Dropped)
	}
	if stats.QueueDepth != 1 {
		t.Fatalf("queue_depth=%d want 1", stats.QueueDepth)
	}
	if stats.QueueCapacity != 1 {
		t.Fatalf("queue_capacity=%d want 1", stats.QueueCapacity)
	}
}

func TestBWC410_CommandsWorkerPoolBounded(t *testing.T) {
	pool := audit.NewWorkerPool(nil, 2, 3)

	for i := 0; i < 3; i++ {
		if !pool.Submit(audit.WorkItem{Payload: map[string]any{"id": i}}) {
			t.Fatalf("submit %d should succeed within capacity", i)
		}
	}
	if pool.Submit(audit.WorkItem{Payload: map[string]any{"id": "overflow"}}) {
		t.Fatal("submit beyond queue capacity should fail closed")
	}

	stats := pool.Stats()
	if stats.QueueCapacity != 3 {
		t.Fatalf("queue_capacity=%d want 3", stats.QueueCapacity)
	}
	if stats.Submitted != 3 {
		t.Fatalf("submitted=%d want 3", stats.Submitted)
	}
	if stats.Dropped != 1 {
		t.Fatalf("dropped=%d want 1", stats.Dropped)
	}

	t.Cleanup(func() { _ = pool.Shutdown(context.Background()) })
}
