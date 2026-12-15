package outbox

import (
	"testing"
	"time"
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
