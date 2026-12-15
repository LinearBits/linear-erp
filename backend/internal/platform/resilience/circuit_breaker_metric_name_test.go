package resilience

import (
	"context"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestCircuitBreaker_MetricNameBoundsSeries(t *testing.T) {
	const metric = "test-shared-metric-name"
	before := testutil.CollectAndCount(cbCallsAllowed)
	for _, name := range []string{"tenant-a|https://one.example", "tenant-b|https://two.example", "tenant-c|https://three.example"} {
		cb := NewCircuitBreaker(CircuitBreakerConfig{Name: name, MetricName: metric})
		if err := cb.Execute(context.Background(), func(context.Context) error { return nil }); err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
	}
	if added := testutil.CollectAndCount(cbCallsAllowed) - before; added != 1 {
		t.Fatalf("three breakers sharing a MetricName added %d series, want 1", added)
	}
	if got := testutil.ToFloat64(cbCallsAllowed.WithLabelValues(metric)); got != 3 {
		t.Fatalf("shared series counted %v calls, want 3", got)
	}
}

func TestCircuitBreaker_MetricNameDefaultsToName(t *testing.T) {
	const name = "test-metric-name-defaults-to-name"
	cb := NewCircuitBreaker(CircuitBreakerConfig{Name: name})
	if err := cb.Execute(context.Background(), func(context.Context) error { return nil }); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if got := testutil.ToFloat64(cbCallsAllowed.WithLabelValues(name)); got != 1 {
		t.Fatalf("series labelled by Name counted %v calls, want 1", got)
	}
}
