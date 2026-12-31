package service

import (
	"context"
	"strings"
	"sync"
	"time"

	"log/slog"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/resilience"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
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
	mu       sync.Mutex
	breakers map[string]*resilience.CircuitBreaker
	// waiting are the webhooks whose endpoint is down, with the end of their
	// cooldown.
	waiting      map[string]time.Time
	resetTimeout time.Duration
}

func newBreakerRegistry() *breakerRegistry {
	return &breakerRegistry{
		breakers:     make(map[string]*resilience.CircuitBreaker),
		waiting:      make(map[string]time.Time),
		resetTimeout: breakerResetTimeout,
	}
}

// get returns the breaker for the destination of rawURL, creating it on demand.
// If the registry has reached breakerRegistryMaxSize, no new breaker is
// registered and a transient (uncached) breaker is returned instead, so the
// caller still functions correctly while the map stays bounded.
func (r *breakerRegistry) get(ctx context.Context, rawURL string) *resilience.CircuitBreaker {
	tenantID := strings.TrimSpace(tenant.FromContext(ctx).TenantID)
	key := tenantID + "|" + resilience.HostKey(rawURL)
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

// putOff keeps the deliveries of a webhook in the queue until the cooldown of
// its endpoint is over. Claimed one by one, each of them would only be put off
// in its turn, with everybody else's waiting behind them.
func (r *breakerRegistry) putOff(webhookID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.waiting[webhookID] = time.Now().Add(r.resetTimeout)
}

// takeBack ends the wait of a webhook whose endpoint answers again.
func (r *breakerRegistry) takeBack(webhookID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.waiting, webhookID)
}

// waitingNow lists the webhooks that wait.
func (r *breakerRegistry) waitingNow() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for id, until := range r.waiting {
		if time.Now().Before(until) {
			out = append(out, id)
		} else {
			delete(r.waiting, id)
		}
	}
	return out
}
