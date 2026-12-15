package outbox

import (
	"testing"
	"time"
)

// Platform block evidence: events-batch-outbox poller uses configurable batch size.
func TestEventsBatchOutbox_PollerBatchSizeDefault(t *testing.T) {
	cfg := DefaultPollerConfig(0, 0).normalized(defaultRetention)
	if cfg.BatchSize <= 0 {
		t.Fatalf("batch size=%d want positive default", cfg.BatchSize)
	}
	if cfg.Interval <= 0 {
		t.Fatalf("interval=%v want positive", cfg.Interval)
	}
}

func TestEventsBatchOutbox_CustomBatchSize(t *testing.T) {
	cfg := DefaultPollerConfig(2*time.Second, 25)
	if cfg.BatchSize != 25 || cfg.Interval != 2*time.Second {
		t.Fatalf("custom config=%+v", cfg)
	}
}
