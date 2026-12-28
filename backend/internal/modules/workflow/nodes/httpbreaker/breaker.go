// Package httpbreaker is the one outbound-HTTP path for workflow nodes.
//
// Send builds a request, bounds every attempt by the node's remaining time
// budget, passes it through a per-tenant rate limit and a per-tenant, per-host
// circuit breaker, retries what is safe to retry, caps the response body, and
// reports failures without credentials or more than a short excerpt of an
// upstream body. A request that cannot be sent at all is refused before the
// rate limit and the breaker: it says nothing about the destination.
package httpbreaker

import (
	"container/list"
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/resilience"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	maxFailures      = 5
	resetTimeout     = 60 * time.Second
	halfOpenMaxCalls = 1

	// maxBreakers bounds the registry: one breaker per integration, tenant and
	// host. The least recently used breaker is dropped when it is full.
	maxBreakers = 10_000

	// rateLimit is how many outbound calls one tenant may make through one
	// integration per rateWindow on this instance.
	rateLimit  = 1200
	rateWindow = time.Minute
)

// ErrCircuitOpen is returned without calling the destination while its breaker
// is open. A probe is let through once the cool-down has passed.
var ErrCircuitOpen = errors.New("circuit breaker open: destination unavailable")

// ErrRateLimited is returned without calling the destination when the tenant
// has used up its outbound call allowance for the integration.
var ErrRateLimited = errors.New("outbound rate limit reached for this workspace: try again shortly")

// errNeutral tells the breaker a call says nothing about the destination: the
// caller gave up, or policy refused the address before anything was sent. The
// breaker ignores context.Canceled, so wrapping it leaves the state untouched.
var errNeutral = fmt.Errorf("outcome not attributable to the destination: %w", context.Canceled)

// registry holds the breakers, least recently used last.
type registry struct {
	mu           sync.Mutex
	resetTimeout time.Duration
	capacity     int
	entries      map[string]*list.Element
	order        *list.List
}

type registryEntry struct {
	key     string
	breaker *resilience.CircuitBreaker
}

func newRegistry(reset time.Duration, capacity int) *registry {
	return &registry{
		resetTimeout: reset,
		capacity:     capacity,
		entries:      make(map[string]*list.Element),
		order:        list.New(),
	}
}

// get returns the breaker for one integration, tenant and host. Breakers are
// scoped per tenant so one tenant's failing destination cannot open a shared
// host's breaker for everyone. All breakers of an integration report under one
// metric name, so the number of metric series does not grow with tenants or
// hosts.
func (r *registry) get(integration, tenantID, host string) *resilience.CircuitBreaker {
	key := integration + "|" + tenantID + "|" + host
	r.mu.Lock()
	defer r.mu.Unlock()
	if element, ok := r.entries[key]; ok {
		r.order.MoveToFront(element)
		return element.Value.(*registryEntry).breaker
	}
	if r.order.Len() >= r.capacity {
		oldest := r.order.Back()
		r.order.Remove(oldest)
		delete(r.entries, oldest.Value.(*registryEntry).key)
	}
	breaker := resilience.NewCircuitBreaker(resilience.CircuitBreakerConfig{
		Name:             key,
		MetricName:       integration,
		MaxFailures:      maxFailures,
		ResetTimeout:     r.resetTimeout,
		HalfOpenMaxCalls: halfOpenMaxCalls,
	})
	r.entries[key] = r.order.PushFront(&registryEntry{key: key, breaker: breaker})
	return breaker
}

func (r *registry) len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.order.Len()
}

// gate is the rate limit and breaker every outbound call passes.
type gate struct {
	breakers *registry
	limiter  resilience.RateLimiter
	limit    int
}

func newGate(reset time.Duration, limiter resilience.RateLimiter, limit int) *gate {
	return &gate{breakers: newRegistry(reset, maxBreakers), limiter: limiter, limit: limit}
}

// defaultGate is created on first use so importing the package starts nothing.
var defaultGate = sync.OnceValue(func() *gate {
	return newGate(resetTimeout, resilience.NewInMemoryRateLimiter(), rateLimit)
})

// call sends req, the HTTP form of r, once with client unless the tenant's
// rate limit or the destination's circuit breaker refuses it. r.Integration
// names the calling node family (for example "workflow-fetch"); it labels the
// breaker metrics and scopes the rate limit. ctx is the caller's own context:
// when it is done, a failed call is not held against the destination.
//
// A failed call is turned into a callError inside the breaker, so the breaker,
// which logs the failures it counts, is shown the same credential-free text
// the node reports and never the client's own error, which repeats the URL.
func (g *gate) call(
	ctx context.Context,
	client *http.Client,
	r Request,
	req *http.Request,
	timeout time.Duration,
) (*http.Response, error) {
	tenantID := tenant.FromContext(ctx).TenantID

	allowed, err := g.limiter.Allow(ctx, "workflow-outbound:"+r.Integration+":"+tenantID, g.limit, rateWindow)
	if err != nil {
		return nil, newCallError(ctx, r, fmt.Errorf("check outbound rate limit: %w", err), timeout)
	}
	if !allowed {
		return nil, ErrRateLimited
	}

	var (
		resp    *http.Response
		callErr error
	)
	breaker := g.breakers.get(r.Integration, tenantID, resilience.HostKey(r.URL))
	breakerErr := breaker.Execute(ctx, func(context.Context) error {
		var doErr error
		//nolint:bodyclose // caller owns and closes resp.Body when resp is returned without error.
		if resp, doErr = client.Do(req); doErr != nil {
			callErr = newCallError(ctx, r, doErr, timeout)
			return breakerOutcome(ctx, callErr)
		}
		return resilience.EndpointError(nil, resp.StatusCode)
	})
	if errors.Is(breakerErr, resilience.ErrCircuitOpen) {
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		return nil, ErrCircuitOpen
	}
	if callErr != nil && resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	return resp, callErr
}

// breakerOutcome is what the breaker learns from a call that got no response:
// the failure itself (a transport failure or an attempt timeout), or
// errNeutral when the call says nothing about the destination.
func breakerOutcome(ctx context.Context, callErr error) error {
	if ctx.Err() != nil || errors.Is(callErr, context.Canceled) || errors.Is(callErr, ErrBlockedDestination) {
		return errNeutral
	}
	return callErr
}
