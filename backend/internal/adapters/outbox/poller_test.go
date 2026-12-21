package outbox

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/domain/events"
)

func TestDefaultPollerConfig_NormalizesZeroValues(t *testing.T) {
	cfg := (PollerConfig{}).normalized(defaultRetention)

	if cfg.Interval <= 0 {
		t.Fatal("expected positive interval")
	}
	if cfg.BatchSize <= 0 {
		t.Fatal("expected positive batch size")
	}
	if cfg.MaxBackoffMultiple <= 0 {
		t.Fatal("expected positive backoff multiple")
	}
	if cfg.PurgeEvery <= 0 {
		t.Fatal("expected positive purge cadence")
	}
	if cfg.MetricsEvery <= 0 {
		t.Fatal("expected positive metrics cadence")
	}
	if cfg.BacklogThreshold <= 0 {
		t.Fatal("expected positive backlog threshold")
	}
	if cfg.DeliveredRetention != defaultRetention {
		t.Fatalf("retention=%v want %v", cfg.DeliveredRetention, defaultRetention)
	}
}

func TestDefaultPollerConfig_PreservesExplicitValues(t *testing.T) {
	cfg := PollerConfig{
		Interval:           2 * time.Second,
		BatchSize:          25,
		MaxBackoffMultiple: 3,
		PurgeEvery:         8,
		MetricsEvery:       5,
		BacklogThreshold:   123,
		DeliveredRetention: 9 * time.Hour,
	}.normalized(defaultRetention)

	if cfg.Interval != 2*time.Second || cfg.BatchSize != 25 || cfg.MaxBackoffMultiple != 3 {
		t.Fatalf("unexpected normalized cfg: %+v", cfg)
	}
	if cfg.DeliveredRetention != 9*time.Hour {
		t.Fatalf("retention=%v", cfg.DeliveredRetention)
	}
}

// pollCountPool is a database that refuses every claim; it reports each poll.
type pollCountPool struct {
	stubPool
	polls chan struct{}
}

func (p *pollCountPool) Begin(context.Context) (pgx.Tx, error) {
	select {
	case p.polls <- struct{}{}:
	default:
	}
	return nil, errors.New("nothing here")
}

func (p *pollCountPool) BeginTx(ctx context.Context, _ pgx.TxOptions) (pgx.Tx, error) {
	return p.Begin(ctx)
}

// An event written while the poller idles is looked for at once, not at the
// next interval: a manager hears of a till request while the customer waits.
func TestPollerWakesWhenAnEventIsWritten(t *testing.T) {
	pool := &pollCountPool{polls: make(chan struct{}, 1)}
	o := NewPostgresOutbox(pool)
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		o.RunPollerWithConfig(ctx, events.NewBus(), PollerConfig{Interval: time.Hour})
	}()
	// Many writes ask for one poll, and none waits for it.
	for range 50 {
		o.signalWritten()
	}
	select {
	case <-pool.polls:
	case <-time.After(5 * time.Second):
		t.Fatal("the poller slept on")
	}
	cancel()
	<-stopped
}
