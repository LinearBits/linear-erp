package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

// shutdownStubModule extends stubModule with pluginkit.Shutdowner so tests
// can assert the shutdownModules() orchestration contract without depending
// on any real feature module.
type shutdownStubModule struct {
	stubModule
	shutdownFn func(ctx context.Context) error
}

func (s shutdownStubModule) Shutdown(ctx context.Context) error {
	if s.shutdownFn == nil {
		return nil
	}
	return s.shutdownFn(ctx)
}

// TestShutdownModules_ReverseRegistrationOrder asserts modules implementing
// pluginkit.Shutdowner are torn down in REVERSE registration order (module.go
// doc comment) so dependents shut down before the modules they depend on.
func TestShutdownModules_ReverseRegistrationOrder(t *testing.T) {
	r := NewModuleRegistry()
	var mu sync.Mutex
	var order []string
	record := func(name string) func(context.Context) error {
		return func(context.Context) error {
			mu.Lock()
			defer mu.Unlock()
			order = append(order, name)
			return nil
		}
	}
	r.Register(shutdownStubModule{stubModule{name: "a"}, record("a")})
	r.Register(shutdownStubModule{stubModule{name: "b"}, record("b")})
	r.Register(shutdownStubModule{stubModule{name: "c"}, record("c")})

	r.shutdownModules(context.Background())

	want := []string{"c", "b", "a"}
	if len(order) != len(want) {
		t.Fatalf("shutdown order=%v want %v", order, want)
	}
	for i, name := range want {
		if order[i] != name {
			t.Fatalf("shutdown order=%v want %v", order, want)
		}
	}
}

// TestShutdownModules_SkipsNonShutdowners asserts modules that do not
// implement pluginkit.Shutdowner are skipped without error (the common case
// — most modules have no teardown work).
func TestShutdownModules_SkipsNonShutdowners(t *testing.T) {
	r := NewModuleRegistry()
	r.Register(stubModule{name: "plain"})
	r.shutdownModules(context.Background()) // must not panic
}

// TestShutdownModules_ContinuesAfterModuleError asserts a failing module's
// Shutdown does not abort the remaining modules' shutdown (module.go: "do
// not abort the remaining shutdowns").
func TestShutdownModules_ContinuesAfterModuleError(t *testing.T) {
	r := NewModuleRegistry()
	var mu sync.Mutex
	var ran []string
	record := func(name string, err error) func(context.Context) error {
		return func(context.Context) error {
			mu.Lock()
			defer mu.Unlock()
			ran = append(ran, name)
			return err
		}
	}
	r.Register(shutdownStubModule{stubModule{name: "first"}, record("first", nil)})
	r.Register(shutdownStubModule{stubModule{name: "failing"}, record("failing", errors.New("boom"))})
	r.Register(shutdownStubModule{stubModule{name: "last"}, record("last", nil)})

	r.shutdownModules(context.Background())

	want := []string{"last", "failing", "first"}
	if len(ran) != len(want) {
		t.Fatalf("ran=%v want %v", ran, want)
	}
	for i, name := range want {
		if ran[i] != name {
			t.Fatalf("ran=%v want %v", ran, want)
		}
	}
}

// TestShutdownModules_StopsOnceDeadlineExceeded asserts shutdownModules stops
// invoking further modules once the supplied context's deadline has already
// passed, honoring the shutdown budget instead of running every module's
// Shutdown regardless of elapsed time.
func TestShutdownModules_StopsOnceDeadlineExceeded(t *testing.T) {
	r := NewModuleRegistry()
	var mu sync.Mutex
	var ran []string
	record := func(name string) func(context.Context) error {
		return func(context.Context) error {
			mu.Lock()
			defer mu.Unlock()
			ran = append(ran, name)
			return nil
		}
	}
	// Registered in order first -> blocker -> last; shutdown runs in reverse,
	// so "last" runs first (cancelling the context), then "blocker" is
	// observed with an already-expired deadline and must be skipped, along
	// with "first" after it.
	ctx, cancel := context.WithCancel(context.Background())
	r.Register(shutdownStubModule{stubModule{name: "first"}, record("first")})
	r.Register(shutdownStubModule{stubModule{name: "blocker"}, record("blocker")})
	r.Register(shutdownStubModule{stubModule{name: "last"}, func(context.Context) error {
		mu.Lock()
		ran = append(ran, "last")
		mu.Unlock()
		cancel()
		return nil
	}})

	r.shutdownModules(ctx)

	mu.Lock()
	defer mu.Unlock()
	if len(ran) != 1 || ran[0] != "last" {
		t.Fatalf("expected shutdown to stop after the deadline expired, ran=%v", ran)
	}
}

// TestShutdownModules_NilRegistryIsNoop guards the documented nil-receiver
// safety (composition root may hold a nil *ModuleRegistry in degraded boot).
func TestShutdownModules_NilRegistryIsNoop(t *testing.T) {
	var r *ModuleRegistry
	r.shutdownModules(context.Background()) // must not panic
}

// TestShutdownModules_HonorsShutdownContextTimeout is a smoke test that a
// realistic timeout-bound shutdown context still lets a fast Shutdowner run
// to completion instead of being skipped pre-emptively.
func TestShutdownModules_HonorsShutdownContextTimeout(t *testing.T) {
	r := NewModuleRegistry()
	ran := false
	r.Register(shutdownStubModule{stubModule{name: "fast"}, func(context.Context) error {
		ran = true
		return nil
	}})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	r.shutdownModules(ctx)

	if !ran {
		t.Fatal("expected the fast module's Shutdown to run within a generous timeout")
	}
}
