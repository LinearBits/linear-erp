package httpbreaker

import (
	"bytes"
	"context"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/resilience"
	"github.com/LinearBits/linear-erp/internal/platform/safehttp"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const testReset = 40 * time.Millisecond

func newTestGate(t *testing.T, limit int) *gate {
	t.Helper()
	limiter := resilience.NewInMemoryRateLimiter()
	t.Cleanup(limiter.Stop)
	return newGate(testReset, limiter, limit)
}

func tenantContext(tenantID string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: tenantID})
}

// flakyServer answers with the status stored in status and counts its hits.
type flakyServer struct {
	*httptest.Server
	status atomic.Int64
	hits   atomic.Int64
}

func newFlakyServer(t *testing.T, status int) *flakyServer {
	t.Helper()
	s := &flakyServer{}
	s.status.Store(int64(status))
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		s.hits.Add(1)
		w.WriteHeader(int(s.status.Load()))
	}))
	t.Cleanup(s.Close)
	return s
}

// get makes one attempt, so every call is one outcome for the breaker.
func get(t *testing.T, g *gate, ctx context.Context, srv *flakyServer) (int, error) {
	t.Helper()
	resp, err := g.send(ctx, srv.Client(), Request{Integration: "workflow-test", URL: srv.URL, Attempts: 1}, sleepContext)
	if err != nil {
		return 0, err
	}
	return resp.StatusCode, nil
}

func openBreaker(t *testing.T, g *gate, ctx context.Context, srv *flakyServer) {
	t.Helper()
	srv.status.Store(http.StatusInternalServerError)
	for i := 0; i < maxFailures; i++ {
		if _, err := get(t, g, ctx, srv); err != nil {
			t.Fatalf("failing call %d: unexpected error %v", i+1, err)
		}
	}
	if _, err := get(t, g, ctx, srv); !errors.Is(err, ErrCircuitOpen) {
		t.Fatalf("after %d failures: err = %v, want ErrCircuitOpen", maxFailures, err)
	}
}

func TestBreakerClosesAgainAfterCoolDown(t *testing.T) {
	g := newTestGate(t, rateLimit)
	ctx := tenantContext("tenant-a")
	srv := newFlakyServer(t, http.StatusOK)

	openBreaker(t, g, ctx, srv)
	hitsWhileOpen := srv.hits.Load()
	if _, err := get(t, g, ctx, srv); !errors.Is(err, ErrCircuitOpen) || srv.hits.Load() != hitsWhileOpen {
		t.Fatalf("open breaker must refuse without calling the destination: err=%v hits=%d", err, srv.hits.Load()-hitsWhileOpen)
	}

	srv.status.Store(http.StatusOK)
	time.Sleep(testReset + 20*time.Millisecond)

	if status, err := get(t, g, ctx, srv); err != nil || status != http.StatusOK {
		t.Fatalf("probe after the cool-down: status=%d err=%v, want 200", status, err)
	}
	for i := 0; i < 3; i++ {
		if _, err := get(t, g, ctx, srv); err != nil {
			t.Fatalf("call %d after recovery: %v", i+1, err)
		}
	}
}

func TestBreakerReopensWhenTheProbeFails(t *testing.T) {
	g := newTestGate(t, rateLimit)
	ctx := tenantContext("tenant-a")
	srv := newFlakyServer(t, http.StatusOK)

	openBreaker(t, g, ctx, srv)
	time.Sleep(testReset + 20*time.Millisecond)

	if status, err := get(t, g, ctx, srv); err != nil || status != http.StatusInternalServerError {
		t.Fatalf("probe: status=%d err=%v, want the destination's 500", status, err)
	}
	if _, err := get(t, g, ctx, srv); !errors.Is(err, ErrCircuitOpen) {
		t.Fatalf("after a failed probe: err = %v, want ErrCircuitOpen", err)
	}
}

func TestBreakerIsScopedPerTenantAndHost(t *testing.T) {
	g := newTestGate(t, rateLimit)
	failing := newFlakyServer(t, http.StatusOK)
	healthy := newFlakyServer(t, http.StatusOK)

	openBreaker(t, g, tenantContext("tenant-a"), failing)

	failing.status.Store(http.StatusOK)
	if _, err := get(t, g, tenantContext("tenant-b"), failing); err != nil {
		t.Fatalf("another tenant must not inherit the open breaker: %v", err)
	}
	if _, err := get(t, g, tenantContext("tenant-a"), healthy); err != nil {
		t.Fatalf("another host must not inherit the open breaker: %v", err)
	}
}

func TestCallerDeadlineIsNotHeldAgainstTheDestination(t *testing.T) {
	g := newTestGate(t, rateLimit)
	release := make(chan struct{})
	srv := &flakyServer{}
	srv.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) })

	for i := 0; i < maxFailures+2; i++ {
		ctx, cancel := context.WithTimeout(tenantContext("tenant-a"), 15*time.Millisecond)
		_, err := get(t, g, ctx, srv)
		cancel()
		if errors.Is(err, ErrCircuitOpen) {
			t.Fatalf("call %d: the caller's own deadline opened the breaker", i+1)
		}
		if err == nil {
			t.Fatalf("call %d: expected the deadline to end the call", i+1)
		}
	}
}

func TestBlockedAddressIsNotHeldAgainstTheDestination(t *testing.T) {
	t.Setenv("ALLOW_PRIVATE_IPS", "")
	g := newTestGate(t, rateLimit)
	ctx := tenantContext("tenant-a")
	request := Request{Integration: "workflow-test", URL: "http://127.0.0.1:9/", Attempts: 1}
	for i := 0; i < maxFailures+2; i++ {
		_, err := g.send(ctx, safehttp.NewClient(time.Second), request, sleepContext)
		if !errors.Is(err, ErrBlockedDestination) {
			t.Fatalf("call %d: err = %v, want the address policy refusal", i+1, err)
		}
	}
}

// captureLogs routes the process logger, which the circuit breaker reports the
// failures it counts to, into a buffer for the rest of the test.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	logs := &bytes.Buffer{}
	previous, output, flags := slog.Default(), log.Writer(), log.Flags()
	slog.SetDefault(slog.New(slog.NewTextHandler(logs, nil)))
	t.Cleanup(func() {
		slog.SetDefault(previous)
		log.SetOutput(output)
		log.SetFlags(flags)
	})
	return logs
}

// The breaker logs every failure it counts, and the client's own error repeats
// the whole URL. A URL can embed a token, so the breaker must be shown the
// same credential-free error the node reports.
func TestBreakerLogNeverCarriesTheURLPathOrSecrets(t *testing.T) {
	logs := captureLogs(t)
	srv := httptest.NewServer(http.NotFoundHandler())
	request := Request{
		Integration: "workflow-test", Method: http.MethodPost,
		URL:     srv.URL + "/bot-PATH-TOKEN/send?api_key=QUERY-TOKEN",
		Secrets: []string{"PATH-TOKEN"},
	}
	client := srv.Client()
	srv.Close() // nothing listens any more: every call is a transport failure

	g := newTestGate(t, rateLimit)
	ctx := tenantContext("tenant-log")
	fail := func() {
		t.Helper()
		if _, err := g.send(ctx, client, request, sleepContext); err == nil || errors.Is(err, ErrCircuitOpen) {
			t.Fatalf("err = %v, want a transport failure", err)
		}
	}
	for i := 0; i < maxFailures; i++ {
		fail()
	}
	time.Sleep(testReset + 20*time.Millisecond)
	fail() // the probe after the cool-down fails and reopens the breaker

	logged := logs.String()
	for _, event := range []string{"resilience.circuit.failure", "resilience.circuit.reopened"} {
		if !strings.Contains(logged, event) {
			t.Fatalf("the breaker did not log %s; logs:\n%s", event, logged)
		}
	}
	for _, leaked := range []string{"PATH-TOKEN", "QUERY-TOKEN", "/send", "api_key"} {
		if strings.Contains(logged, leaked) {
			t.Fatalf("the breaker log repeats %q from the request URL:\n%s", leaked, logged)
		}
	}
}

func TestRateLimitIsPerTenant(t *testing.T) {
	g := newTestGate(t, 2)
	srv := newFlakyServer(t, http.StatusOK)

	for i := 0; i < 2; i++ {
		if _, err := get(t, g, tenantContext("tenant-a"), srv); err != nil {
			t.Fatalf("call %d inside the allowance: %v", i+1, err)
		}
	}
	hits := srv.hits.Load()
	if _, err := get(t, g, tenantContext("tenant-a"), srv); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("call over the allowance: err = %v, want ErrRateLimited", err)
	}
	if srv.hits.Load() != hits {
		t.Fatal("a rate-limited call must not reach the destination")
	}
	if _, err := get(t, g, tenantContext("tenant-b"), srv); err != nil {
		t.Fatalf("another tenant has its own allowance: %v", err)
	}
}

func TestRegistryDropsTheLeastRecentlyUsedBreaker(t *testing.T) {
	r := newRegistry(testReset, 2)
	first := r.get("workflow-test", "t", "https://one.example")
	r.get("workflow-test", "t", "https://two.example")
	if r.get("workflow-test", "t", "https://one.example") != first {
		t.Fatal("a known key must return the same breaker")
	}
	r.get("workflow-test", "t", "https://three.example")

	if r.len() != 2 {
		t.Fatalf("registry holds %d breakers, want 2", r.len())
	}
	if r.get("workflow-test", "t", "https://one.example") != first {
		t.Fatal("the recently used breaker was evicted instead of the idle one")
	}
}
