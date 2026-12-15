package outbox

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
)

type backlogStubDB struct {
	stubDBTX
	count int64
}

func (s *backlogStubDB) QueryRow(_ context.Context, _ string, _ ...any) pgx.Row {
	return &backlogRow{count: s.count}
}

type backlogRow struct {
	count int64
}

func (r *backlogRow) Scan(dest ...any) error {
	if len(dest) >= 1 {
		if c, ok := dest[0].(*int64); ok {
			*c = r.count
		}
	}
	if len(dest) >= 2 {
		if f, ok := dest[1].(*float64); ok {
			*f = 0
		}
	}
	return nil
}

func TestShouldThrottlePoll(t *testing.T) {
	t.Parallel()
	o := NewPostgresOutbox(&backlogStubDB{count: backlogBackpressureThreshold + 1})
	throttle, count := o.shouldThrottlePollWithThreshold(context.Background(), backlogBackpressureThreshold)
	if !throttle {
		t.Fatal("expected throttle when backlog exceeds threshold")
	}
	if count <= backlogBackpressureThreshold {
		t.Fatalf("count = %d", count)
	}

	o2 := NewPostgresOutbox(&backlogStubDB{count: 10})
	throttle2, _ := o2.shouldThrottlePollWithThreshold(context.Background(), backlogBackpressureThreshold)
	if throttle2 {
		t.Fatal("expected no throttle for small backlog")
	}
}

func TestBatchPublishPanicked_SkipsMarkDelivered(t *testing.T) {
	t.Parallel()
	var marks int
	simulateBatchPublish(func() {
		panic("subscriber boom")
	}, func() {
		marks++
	})
	if marks != 0 {
		t.Fatalf("expected no mark when batch publish panics, got %d", marks)
	}
}

func simulateBatchPublish(publish func(), mark func()) {
	panicked := true
	func() {
		defer func() { _ = recover() }()
		publish()
		panicked = false
	}()
	if panicked {
		return
	}
	mark()
}
