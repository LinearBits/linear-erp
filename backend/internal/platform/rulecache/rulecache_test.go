package rulecache

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func scoped(ctx context.Context, tenantID, companyID string) context.Context {
	return tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
}

func counter(calls *int, value string) func() (string, error) {
	return func() (string, error) { *calls++; return value, nil }
}

// One operation reads a rule's definition once, however often it evaluates it.
func TestLoadReadsOncePerOperation(t *testing.T) {
	ctx := With(scoped(context.Background(), "t1", "c1"))
	calls := 0
	for range 30 {
		got, err := Load(ctx, "source", "pricing.resolve", counter(&calls, "rev-1"))
		if err != nil || got != "rev-1" {
			t.Fatalf("got %q, %v", got, err)
		}
	}
	if calls != 1 {
		t.Fatalf("the definition was read %d times in one operation, want 1", calls)
	}
	// Another rule, and another kind of read of the same rule, are their own entries.
	if _, err := Load(ctx, "source", "pos.checkout.validate", counter(&calls, "x")); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(ctx, "inherited", "pricing.resolve", counter(&calls, "y")); err != nil {
		t.Fatal(err)
	}
	if calls != 3 {
		t.Fatalf("calls = %d, want 3", calls)
	}
}

// A rule read for one tenant or company is never served to another, even
// inside one operation.
func TestLoadKeepsTenantsAndCompaniesApart(t *testing.T) {
	base := With(context.Background())
	calls := 0
	a, _ := Load(scoped(base, "t1", "c1"), "source", "pricing.resolve", counter(&calls, "rule of t1/c1"))
	b, _ := Load(scoped(base, "t1", "c2"), "source", "pricing.resolve", counter(&calls, "rule of t1/c2"))
	c, _ := Load(scoped(base, "t2", "c1"), "source", "pricing.resolve", counter(&calls, "rule of t2/c1"))
	if a != "rule of t1/c1" || b != "rule of t1/c2" || c != "rule of t2/c1" || calls != 3 {
		t.Fatalf("got %q %q %q after %d loads", a, b, c, calls)
	}
	again, _ := Load(scoped(base, "t1", "c1"), "source", "pricing.resolve", counter(&calls, "other"))
	if again != "rule of t1/c1" || calls != 3 {
		t.Fatalf("the first company's entry was replaced: %q after %d loads", again, calls)
	}
}

// Nothing is remembered outside an operation, across operations, without a
// tenant, or after a failed read.
func TestLoadIsScopedToTheOperation(t *testing.T) {
	calls := 0
	plain := scoped(context.Background(), "t1", "c1")
	if _, err := Load(plain, "source", "k", counter(&calls, "v")); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(plain, "source", "k", counter(&calls, "v")); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("a context without a cache must load every time, loaded %d", calls)
	}
	first, second := With(plain), With(plain)
	if _, err := Load(first, "source", "k", counter(&calls, "v")); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(second, "source", "k", counter(&calls, "v")); err != nil {
		t.Fatal(err)
	}
	if calls != 4 {
		t.Fatalf("two operations must not share a cache, loaded %d", calls)
	}
	// A step of the operation shares the operation's cache.
	if nested := With(first); nested != first {
		t.Fatal("a nested step must keep the operation's cache")
	}
	noTenant := With(context.Background())
	if _, err := Load(noTenant, "source", "k", counter(&calls, "v")); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(noTenant, "source", "k", counter(&calls, "v")); err != nil {
		t.Fatal(err)
	}
	if calls != 6 {
		t.Fatalf("without a tenant nothing is remembered, loaded %d", calls)
	}
	failing := With(plain)
	fails := 0
	if _, err := Load(failing, "source", "k", func() (string, error) { fails++; return "", errors.New("db down") }); err == nil {
		t.Fatal("the load error must be returned")
	}
	got, err := Load(failing, "source", "k", counter(&calls, "recovered"))
	if err != nil || got != "recovered" || fails != 1 {
		t.Fatalf("a failed read must not be remembered: %q %v", got, err)
	}
}

// A publish inside the operation is seen by the evaluations after it.
func TestForget(t *testing.T) {
	ctx := With(scoped(context.Background(), "t1", "c1"))
	calls := 0
	if _, err := Load(ctx, "source", "pricing.resolve", counter(&calls, "rev-1")); err != nil {
		t.Fatal(err)
	}
	Forget(ctx)
	got, _ := Load(ctx, "source", "pricing.resolve", counter(&calls, "rev-2"))
	if got != "rev-2" || calls != 2 {
		t.Fatalf("after a publish the rule must be read again: %q after %d loads", got, calls)
	}
	Forget(context.Background()) // no cache: nothing to do
}
