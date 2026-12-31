package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/resilience"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// tripBreaker fails breakerMaxFailures deliveries to url.
func tripBreaker(t *testing.T, r *breakerRegistry, url string) {
	t.Helper()
	for i := 0; i < breakerMaxFailures; i++ {
		err := r.run(context.Background(), url, func(context.Context) error {
			return resilience.EndpointError(nil, 503)
		})
		if err == nil || errors.Is(err, resilience.ErrCircuitOpen) {
			t.Fatalf("failure %d: err = %v, want the endpoint error", i+1, err)
		}
	}
}

// A failing destination opens its own breaker; other destinations stay open
// for delivery.
func TestBreakerOpensPerDestination(t *testing.T) {
	r := newBreakerRegistry()
	const url = "https://dead.example.com/hook"
	ctx := context.Background()
	tripBreaker(t, r, url)

	delivered := false
	err := r.run(ctx, url, func(context.Context) error { delivered = true; return nil })
	if !errors.Is(err, resilience.ErrCircuitOpen) || delivered {
		t.Fatalf("open breaker let a delivery through: err=%v delivered=%v", err, delivered)
	}
	if err := r.run(ctx, "https://healthy.example.com/hook", func(context.Context) error { return nil }); err != nil {
		t.Fatalf("unrelated destination breaker must remain closed: %v", err)
	}
}

func TestBreakerScopedPerTenantAndHost(t *testing.T) {
	r := newBreakerRegistry()
	const url = "https://shared.example.com/hook"
	ctxA := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-a"})
	ctxB := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-b"})

	for i := 0; i < breakerMaxFailures; i++ {
		if err := r.run(ctxA, url, func(context.Context) error { return resilience.EndpointError(nil, 503) }); err == nil {
			t.Fatalf("failure %d: expected endpoint error", i+1)
		}
	}
	if err := r.run(ctxA, url, func(context.Context) error { return nil }); !errors.Is(err, resilience.ErrCircuitOpen) {
		t.Fatalf("tenant-a breaker should be open, got %v", err)
	}
	if err := r.run(ctxB, url, func(context.Context) error { return nil }); err != nil {
		t.Fatalf("tenant-b breaker on same host must remain closed, got %v", err)
	}
}

// After the cooldown one delivery probes the destination: a success closes
// the breaker, so deliveries deferred while it was open are sent again.
func TestBreakerRecoversAfterCooldown(t *testing.T) {
	r := newBreakerRegistry()
	r.resetTimeout = 20 * time.Millisecond
	const url = "https://flaky.example.com/hook"
	ctx := context.Background()
	tripBreaker(t, r, url)
	if err := r.run(ctx, url, func(context.Context) error { return nil }); !errors.Is(err, resilience.ErrCircuitOpen) {
		t.Fatalf("breaker should be open before the cooldown: %v", err)
	}

	time.Sleep(40 * time.Millisecond)
	probed := false
	if err := r.run(ctx, url, func(context.Context) error { probed = true; return nil }); err != nil || !probed {
		t.Fatalf("no probe after the cooldown: err=%v probed=%v", err, probed)
	}
	if err := r.run(ctx, url, func(context.Context) error { return nil }); err != nil {
		t.Fatalf("breaker should be closed after a successful probe: %v", err)
	}
}

// A failed probe reopens the breaker for another cooldown.
func TestBreakerFailedProbeReopens(t *testing.T) {
	r := newBreakerRegistry()
	r.resetTimeout = 20 * time.Millisecond
	const url = "https://down.example.com/hook"
	ctx := context.Background()
	tripBreaker(t, r, url)

	time.Sleep(40 * time.Millisecond)
	if err := r.run(ctx, url, func(context.Context) error { return resilience.EndpointError(nil, 502) }); err == nil || errors.Is(err, resilience.ErrCircuitOpen) {
		t.Fatalf("probe did not run: %v", err)
	}
	if err := r.run(ctx, url, func(context.Context) error { return nil }); !errors.Is(err, resilience.ErrCircuitOpen) {
		t.Fatalf("breaker should reopen after a failed probe: %v", err)
	}
}

// A webhook that was put off waits for one cooldown, or until its endpoint
// answers.
func TestAWebhookWaitsUntilItsEndpointAnswers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	svc := testDeliveryService(&stubWebhookRepo{}, srv)
	svc.breakers.resetTimeout = 200 * time.Millisecond
	svc.breakers.putOff("wh-1")
	svc.breakers.putOff("wh-2")
	svc.processDelivery(context.Background(), map[string]any{
		"id": "q-1", "webhook_id": "wh-1", "tenant_id": "t1", "company_id": "c1", "event": "sale.created",
		"url": "https://8.8.8.8/hook", "secret": testEncryptedSecret, "payload": map[string]any{}, "max_retries": float64(4),
	})
	if got := svc.breakers.waitingNow(); len(got) != 1 || got[0] != "wh-2" {
		t.Fatalf("%v wait after the endpoint of wh-1 answered", got)
	}
	time.Sleep(250 * time.Millisecond)
	if got := svc.breakers.waitingNow(); len(got) != 0 {
		t.Fatalf("%v still wait after the cooldown", got)
	}
}
