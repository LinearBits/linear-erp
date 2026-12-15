package service

import (
	"context"
	"sync"
	"time"

	"log/slog"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/resilience"
)

// Per-destination circuit-breaker tuning. A dead endpoint trips after a small
// number of consecutive failures and is then skipped until the cooldown elapses,
// so retries do not hammer it at full concurrency.
const (
	breakerMaxFailures      = 5
	breakerResetTimeout     = 60 * time.Second
	breakerHalfOpenMaxCalls = 1
)

// breakerRegistryMaxSize is the maximum number of distinct webhook destination
// hosts tracked by the registry. Beyond this limit new entries are refused and
// a warning is logged, preventing unbounded growth when many unique URLs are
// delivered to (e.g. misconfigured tenants).
const breakerRegistryMaxSize = 10_000

// breakerRegistry holds one [resilience.CircuitBreaker] per destination host,
// created lazily. It is safe for concurrent use by the delivery workers.
type breakerRegistry struct {
	mu           sync.Mutex
	breakers     map[string]*resilience.CircuitBreaker
	resetTimeout time.Duration
}

func newBreakerRegistry() *breakerRegistry {
	return &breakerRegistry{
		breakers:     make(map[string]*resilience.CircuitBreaker),
		resetTimeout: breakerResetTimeout,
	}
}

// get returns the breaker for the destination of rawURL, creating it on demand.
// If the registry has reached breakerRegistryMaxSize, no new breaker is
// registered and a transient (uncached) breaker is returned instead, so the
// caller still functions correctly while the map stays bounded.
func (r *breakerRegistry) get(ctx context.Context, rawURL string) *resilience.CircuitBreaker {
	key := resilience.HostKey(rawURL)
	r.mu.Lock()
	defer r.mu.Unlock()
	if cb, ok := r.breakers[key]; ok {
		return cb
	}
	cfg := resilience.CircuitBreakerConfig{
		Name: "webhook:" + key,
		// One metric series for all destinations: a label per host would grow
		// with every endpoint any workspace registers.
		MetricName:       "webhook",
		MaxFailures:      breakerMaxFailures,
		ResetTimeout:     r.resetTimeout,
		HalfOpenMaxCalls: breakerHalfOpenMaxCalls,
	}
	if len(r.breakers) >= breakerRegistryMaxSize {
		logging.InfraEvent(ctx, slog.LevelWarn, "webhooks.breaker.registry_full",
			slog.String("key", key),
			slog.Int("size", len(r.breakers)),
			slog.String(logging.FieldFailureLocation, "webhooks.breaker.get"),
			slog.String(logging.FieldFailureReason, "breaker_registry_full"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
		)
		cfg.Name = "webhook:transient:" + key
		return resilience.NewCircuitBreaker(cfg)
	}
	cb := resilience.NewCircuitBreaker(cfg)
	r.breakers[key] = cb
	return cb
}

// run makes one delivery to rawURL through its destination's breaker, which
// counts the error deliver returns. While the breaker is open it returns
// [resilience.ErrCircuitOpen] without calling deliver; once the cooldown has
// passed the next call is the half-open probe that closes or reopens it.
func (r *breakerRegistry) run(ctx context.Context, rawURL string, deliver func(context.Context) error) error {
	return r.get(ctx, rawURL).Execute(ctx, deliver)
}
