package resilience

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// State represents the circuit breaker state.
type State int

const (
	StateClosed   State = iota // normal operation
	StateOpen                  // rejecting calls
	StateHalfOpen              // testing recovery
)

func (s State) String() string {
	switch s {
	case StateClosed:
		return "closed"
	case StateOpen:
		return "open"
	case StateHalfOpen:
		return "half-open"
	default:
		return "unknown"
	}
}

// ErrCircuitOpen is returned when the circuit breaker is open.
var ErrCircuitOpen = errors.New("circuit breaker is open")

// Package-level Prometheus metrics for all circuit breaker instances,
// labelled by breaker name to allow per-breaker dashboards and alerts.
var (
	cbStateGauge = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "linearbits_circuit_breaker_state",
		Help: "Current circuit breaker state per instance: 0=closed, 1=half-open, 2=open",
	}, []string{"name"})
	cbCallsAllowed = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "linearbits_circuit_breaker_calls_allowed_total",
		Help: "Total calls allowed through the circuit breaker",
	}, []string{"name"})
	cbCallsRejected = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "linearbits_circuit_breaker_calls_rejected_total",
		Help: "Total calls rejected by the circuit breaker",
	}, []string{"name"})
	cbCallsSucceeded = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "linearbits_circuit_breaker_calls_succeeded_total",
		Help: "Total calls that succeeded through the circuit breaker",
	}, []string{"name"})
	cbCallsFailed = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "linearbits_circuit_breaker_calls_failed_total",
		Help: "Total calls that failed through the circuit breaker",
	}, []string{"name"})
)

// circuitBreakerMetrics holds pre-resolved per-instance label bindings.
type circuitBreakerMetrics struct {
	stateGauge     prometheus.Gauge
	callsAllowed   prometheus.Counter
	callsRejected  prometheus.Counter
	callsSucceeded prometheus.Counter
	callsFailed    prometheus.Counter
}

func newCircuitBreakerMetrics(name string) circuitBreakerMetrics {
	return circuitBreakerMetrics{
		stateGauge:     cbStateGauge.WithLabelValues(name),
		callsAllowed:   cbCallsAllowed.WithLabelValues(name),
		callsRejected:  cbCallsRejected.WithLabelValues(name),
		callsSucceeded: cbCallsSucceeded.WithLabelValues(name),
		callsFailed:    cbCallsFailed.WithLabelValues(name),
	}
}

// CircuitBreaker implements the circuit breaker pattern for protecting
// external dependencies (database, external services).
type CircuitBreaker struct {
	mu sync.Mutex

	name             string
	maxFailures      int
	resetTimeout     time.Duration
	halfOpenMaxCalls int

	state            State
	failureCount     int
	successCount     int
	lastFailureAt    time.Time
	halfOpenInFlight int

	metrics circuitBreakerMetrics
}

// CircuitBreakerConfig holds configuration for a circuit breaker.
type CircuitBreakerConfig struct {
	Name string
	// MetricName labels the breaker's Prometheus series; empty uses Name.
	// Breakers created per tenant or per destination share one MetricName so
	// the number of series stays fixed however many breakers exist.
	MetricName       string
	MaxFailures      int
	ResetTimeout     time.Duration
	HalfOpenMaxCalls int
}

// NewCircuitBreaker creates a circuit breaker with the given config.
func NewCircuitBreaker(cfg CircuitBreakerConfig) *CircuitBreaker {
	if cfg.MaxFailures <= 0 {
		cfg.MaxFailures = 5
	}
	if cfg.ResetTimeout <= 0 {
		cfg.ResetTimeout = 30 * time.Second
	}
	if cfg.HalfOpenMaxCalls <= 0 {
		cfg.HalfOpenMaxCalls = 1
	}
	if cfg.MetricName == "" {
		cfg.MetricName = cfg.Name
	}

	return &CircuitBreaker{
		name:             cfg.Name,
		maxFailures:      cfg.MaxFailures,
		resetTimeout:     cfg.ResetTimeout,
		halfOpenMaxCalls: cfg.HalfOpenMaxCalls,
		state:            StateClosed,
		metrics:          newCircuitBreakerMetrics(cfg.MetricName),
	}
}

// Execute runs fn through the circuit breaker. If the breaker is open,
// returns ErrCircuitOpen without calling fn.
func (cb *CircuitBreaker) Execute(ctx context.Context, fn func(ctx context.Context) error) error {
	if err := cb.beforeCall(); err != nil {
		return err
	}

	// A panic in fn counts as a failed call before it propagates: a half-open
	// probe that panicked would otherwise stay "in flight" forever, and the
	// breaker would refuse every later call until the process restarts.
	finished := false
	defer func() {
		if !finished {
			cb.afterCall(errCallPanicked)
		}
	}()
	err := fn(ctx)
	finished = true

	cb.afterCall(err)
	return err
}

// errCallPanicked is the failure recorded for a call that panicked.
var errCallPanicked = errors.New("circuit breaker call panicked")

func (cb *CircuitBreaker) beforeCall() error {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	switch cb.state {
	case StateClosed:
		cb.metrics.callsAllowed.Inc()
		return nil
	case StateOpen:
		if time.Since(cb.lastFailureAt) > cb.resetTimeout {
			cb.state = StateHalfOpen
			cb.successCount = 0
			cb.halfOpenInFlight = 0
			cb.metrics.stateGauge.Set(1)
			ctx := logging.RootContext("resilience", "circuit_breaker")
			logging.InfraEvent(
				ctx, slog.LevelInfo, "resilience.circuit.half_open",
				slog.String("name", cb.name),
			)
			cb.halfOpenInFlight++
			cb.metrics.callsAllowed.Inc()
			return nil
		}
		cb.metrics.callsRejected.Inc()
		return fmt.Errorf("%w: %s", ErrCircuitOpen, cb.name)
	case StateHalfOpen:
		if cb.halfOpenInFlight >= cb.halfOpenMaxCalls {
			cb.metrics.callsRejected.Inc()
			return fmt.Errorf("%w: %s", ErrCircuitOpen, cb.name)
		}
		cb.halfOpenInFlight++
		cb.metrics.callsAllowed.Inc()
		return nil
	default:
		cb.metrics.callsAllowed.Inc()
		return nil
	}
}

func (cb *CircuitBreaker) afterCall(err error) {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	// Decrement in-flight probe counter for half-open state regardless of outcome.
	if cb.state == StateHalfOpen && cb.halfOpenInFlight > 0 {
		cb.halfOpenInFlight--
	}

	if err != nil {
		// Only filter caller-initiated cancellations; let deadline-exceeded count
		// as a failure so a consistently slow upstream still trips the breaker.
		if errors.Is(err, context.Canceled) {
			return
		}
		cb.metrics.callsFailed.Inc()
		if !cb.lastFailureAt.IsZero() && time.Since(cb.lastFailureAt) > cb.resetTimeout {
			cb.failureCount = 0
		}
		cb.failureCount++
		cb.lastFailureAt = time.Now()

		switch cb.state {
		case StateClosed:
			ctx := logging.RootContext("resilience", "circuit_breaker")
			logging.InfraEvent(
				ctx, slog.LevelWarn, "resilience.circuit.failure",
				slog.String("name", cb.name),
				slog.Int("failure_count", cb.failureCount),
				slog.Int("max_failures", cb.maxFailures),
				logging.ErrorAttr(err),
			)
			if cb.failureCount >= cb.maxFailures {
				cb.state = StateOpen
				cb.metrics.stateGauge.Set(2)
				logging.InfraEvent(
					ctx, slog.LevelWarn, "resilience.circuit.opened",
					slog.String("name", cb.name),
					slog.Int("failures", cb.failureCount),
				)
			}
		case StateHalfOpen:
			cb.state = StateOpen
			cb.metrics.stateGauge.Set(2)
			ctx := logging.RootContext("resilience", "circuit_breaker")
			logging.InfraEvent(
				ctx, slog.LevelWarn, "resilience.circuit.reopened",
				slog.String("name", cb.name),
				logging.ErrorAttr(err),
			)
		case StateOpen:
			// Already open.
		}
	} else {
		cb.metrics.callsSucceeded.Inc()
		switch cb.state {
		case StateHalfOpen:
			cb.successCount++
			if cb.successCount >= cb.halfOpenMaxCalls {
				cb.state = StateClosed
				cb.failureCount = 0
				cb.metrics.stateGauge.Set(0)
				ctx := logging.RootContext("resilience", "circuit_breaker")
				logging.InfraEvent(
					ctx, slog.LevelInfo, "resilience.circuit.closed",
					slog.String("name", cb.name),
				)
			}
		case StateClosed:
			if !cb.lastFailureAt.IsZero() && time.Since(cb.lastFailureAt) > cb.resetTimeout {
				cb.failureCount = 0
			} else if cb.failureCount > 0 {
				cb.failureCount--
			}
		case StateOpen:
			// No-op; stays open until timeout moves to half-open.
		}
	}
}

// RecordFailure allows external callers (e.g. deferred Scan errors from
// QueryRow) to report a failure to the circuit breaker without going through
// Execute. This closes the gap where pgx defers errors to Scan() time.
func (cb *CircuitBreaker) RecordFailure(err error) {
	if err == nil {
		return
	}
	cb.afterCall(err)
}

// State returns the current state of the circuit breaker.
func (cb *CircuitBreaker) CurrentState() State {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	return cb.state
}
