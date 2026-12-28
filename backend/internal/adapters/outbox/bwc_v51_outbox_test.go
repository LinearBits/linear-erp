package outbox

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
)

func TestBWC407_OutboxGracefulShutdown(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	o := NewPostgresOutbox(&stubPool{})
	delivered, err := o.PollAndDeliver(ctx, events.NewBus(), 10)
	if delivered != 0 {
		t.Fatalf("expected 0 delivered on cancelled context, got %d", delivered)
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}
