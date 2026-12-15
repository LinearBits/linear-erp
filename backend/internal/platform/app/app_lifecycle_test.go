package app

import (
	"context"
	"errors"
	"net"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
)

func TestRunBounded(t *testing.T) {
	sentinel := errors.New("close failed")
	cases := []struct {
		name    string
		fn      func(context.Context) error
		wantErr error
		wantMsg string
	}{
		{name: "returns fn result", fn: func(context.Context) error { return sentinel }, wantErr: sentinel},
		{name: "nil on success", fn: func(context.Context) error { return nil }},
		{
			name:    "fn ignoring ctx is abandoned at the deadline",
			fn:      func(context.Context) error { time.Sleep(5 * time.Second); return nil },
			wantErr: context.DeadlineExceeded,
		},
		{name: "panic becomes error", fn: func(context.Context) error { panic("kaboom") }, wantMsg: "panic: kaboom"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
			defer cancel()
			start := time.Now()
			err := runBounded(ctx, tc.fn)
			if elapsed := time.Since(start); elapsed > 2*time.Second {
				t.Fatalf("runBounded took %s; must honor the context deadline", elapsed)
			}
			switch {
			case tc.wantMsg != "":
				if err == nil || !strings.Contains(err.Error(), tc.wantMsg) {
					t.Fatalf("err = %v, want containing %q", err, tc.wantMsg)
				}
			case !errors.Is(err, tc.wantErr):
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

// TestShutdownReleasesResourcesWhenDrainTimesOut: a request that outlives the
// drain budget must not stop shutdown from closing jobs/Redis/DB, and the
// straggler connection is closed hard.
func TestShutdownReleasesResourcesWhenDrainTimesOut(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	defer close(release)
	srv := &http.Server{
		ReadHeaderTimeout: time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			close(entered)
			<-release
		}),
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(ln) }()

	clientErr := make(chan error, 1)
	go func() {
		resp, err := http.Get("http://" + ln.Addr().String() + "/slow")
		if resp != nil {
			_ = resp.Body.Close()
		}
		clientErr <- err
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("request never reached the handler")
	}

	var mu sync.Mutex
	var closed []string
	record := func(name string) namedCloser {
		return namedCloser{name: name, fn: func(context.Context) error {
			mu.Lock()
			defer mu.Unlock()
			closed = append(closed, name)
			return nil
		}}
	}
	draining := &atomic.Bool{}
	hubCancelled := false
	a := &Application{
		cfg:         platformcfg.Config{ShutdownTimeout: 100 * time.Millisecond},
		httpServer:  srv,
		closers:     []namedCloser{record("audit"), record("redis"), record("tracer")},
		draining:    draining,
		wsHubCancel: func() { hubCancelled = true },
	}

	err = a.shutdown()
	if !draining.Load() || !hubCancelled {
		t.Fatalf("shutdown must fail readiness and close WebSockets first (draining=%t hub=%t)", draining.Load(), hubCancelled)
	}
	if err == nil || !strings.Contains(err.Error(), "drain http server") {
		t.Fatalf("shutdown() = %v, want drain error", err)
	}
	mu.Lock()
	got := append([]string(nil), closed...)
	mu.Unlock()
	if want := []string{"audit", "redis", "tracer"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("closers ran %v, want %v in order", got, want)
	}
	select {
	case err := <-clientErr:
		if err == nil {
			t.Fatal("straggler request completed; expected its connection to be closed")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("straggler connection was not closed after the drain timeout")
	}
}

func TestSuperviseLoopRestartsAfterPanic(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var runs atomic.Int32
	done := make(chan struct{})
	go func() {
		defer close(done)
		superviseLoop(ctx, "test_loop", func(ctx context.Context) {
			if runs.Add(1) == 1 {
				panic("first run fails")
			}
			<-ctx.Done()
		})
	}()
	deadline := time.Now().Add(5 * time.Second)
	for runs.Load() < 2 {
		if time.Now().After(deadline) {
			t.Fatal("loop was not restarted after the panic")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("superviseLoop did not return after cancel")
	}
}

func TestBuildShutdownClosersOrder(t *testing.T) {
	noop := func(context.Context) error { return nil }
	infra := &Infra{TracerClose: noop, LogsClose: noop}
	closers := buildShutdownClosers(infra, nil, noop, nil, nil)
	var names []string
	for _, c := range closers {
		names = append(names, c.name)
	}
	want := []string{
		"impersonation-audit-writer", "audit-pool",
		"company-access-cache", "company-flags-cache",
		"error-tracker", "otel-logs", "tracer",
	}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("closer order = %v, want %v", names, want)
	}
}
