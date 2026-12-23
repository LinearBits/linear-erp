package extensions

import (
	"context"
	"errors"
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var (
	beforeCustomer = Declaration{Entity: "customer", Point: Before}
	afterCustomer  = Declaration{Entity: "customer", Point: After}
)

func inTenant(id string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: id, CompanyID: "c1"})
}

func enabledIn(tenants ...string) EnabledFunc {
	return func(_ context.Context, tenantID, _ string) (bool, error) {
		for _, id := range tenants {
			if id == tenantID {
				return true, nil
			}
		}
		return false, nil
	}
}

func noop(context.Context, Write) error { return nil }

func mustRegister(t *testing.T, r *Registry, module string, d Declaration, run func(context.Context, Write) error) {
	t.Helper()
	if err := r.Register(module, []Declaration{d}, []Hook{{Declaration: d, Run: run}}); err != nil {
		t.Fatal(err)
	}
}

func TestRegisterRefusesHooksThatDifferFromTheManifest(t *testing.T) {
	tests := []struct {
		name     string
		declared []Declaration
		hooks    []Hook
		want     string
	}{
		{"declared without a hook", []Declaration{beforeCustomer}, nil, "has no hook"},
		{"hook without a declaration", nil, []Hook{{beforeCustomer, noop}}, "does not declare"},
		{"the same hook twice", []Declaration{beforeCustomer}, []Hook{{beforeCustomer, noop}, {beforeCustomer, noop}}, "does not declare once"},
		{"empty hook", []Declaration{beforeCustomer}, []Hook{{Declaration: beforeCustomer}}, "empty before hook"},
		{"unknown point", []Declaration{{"customer", "during"}}, nil, "not a point"},
		{"entity in another spelling", []Declaration{{"Customer", Before}}, nil, "lower case"},
		{"declared twice", []Declaration{beforeCustomer, beforeCustomer}, nil, "twice"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := NewRegistry(enabledIn("t1")).Register("loyalty", tt.declared, tt.hooks)
			if err == nil || !strings.Contains(err.Error(), tt.want) || !strings.Contains(err.Error(), `"loyalty"`) {
				t.Fatalf("err = %v, want it to name loyalty and say %q", err, tt.want)
			}
		})
	}
}

func TestBeforeRunsOnlyModulesTheTenantHasOn(t *testing.T) {
	r := NewRegistry(enabledIn("t1"))
	refuse := apperr.Conflict("still holds points")
	mustRegister(t, r, "loyalty", beforeCustomer, func(context.Context, Write) error { return refuse })

	err := r.Before(inTenant("t1"), Write{Entity: "Customer", Operation: Archive, ID: "x"})
	if !apperr.IsConflict(err) || apperr.ClientMessage(err) != "still holds points" {
		t.Fatalf("err = %v, want the module's own refusal", err)
	}
	var named *Error
	if !errors.As(err, &named) || named.Module != "loyalty" || named.Operation != Archive {
		t.Fatalf("err = %#v, want it to name the module and the write", err)
	}
	for name, ctx := range map[string]context.Context{"another tenant": inTenant("t2"), "no tenant": context.Background()} {
		if err := r.Before(ctx, Write{Entity: "Customer", Operation: Archive}); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if err := r.Before(inTenant("t1"), Write{Entity: "Product", Operation: Archive}); err != nil {
		t.Fatalf("another record type: %v", err)
	}
	if err := (*Registry)(nil).Before(inTenant("t1"), Write{Entity: "Customer"}); err != nil {
		t.Fatal(err)
	}
}

// A check that cannot run refuses the write: letting it through would skip the
// rule the module is there for.
func TestBeforeRefusesWhenTheCheckCannotRun(t *testing.T) {
	enabled := enabledIn("t1")
	tests := map[string]struct {
		enabled EnabledFunc
		run     func(context.Context, Write) error
	}{
		"enablement unknown": {func(context.Context, string, string) (bool, error) { return false, errors.New("redis down") }, noop},
		"the hook failed":    {enabled, func(context.Context, Write) error { return errors.New("connection reset") }},
		"the hook panicked":  {enabled, func(context.Context, Write) error { panic("nil map") }},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			r := NewRegistry(tt.enabled)
			mustRegister(t, r, "loyalty", beforeCustomer, tt.run)
			err := r.Before(inTenant("t1"), Write{Entity: "customer", Operation: Create})
			if apperr.ToCode(err) != apperr.CodeServiceUnavailable || !strings.Contains(apperr.ClientMessage(err), "loyalty") {
				t.Fatalf("err = %v, want unavailable, naming loyalty", err)
			}
		})
	}
}

func TestBeforeCannotRewriteTheRecord(t *testing.T) {
	r := NewRegistry(enabledIn("t1"))
	mustRegister(t, r, "loyalty", beforeCustomer, func(_ context.Context, w Write) error {
		w.Values["full_name"] = "changed"
		return nil
	})
	values := map[string]any{"full_name": "Sara"}
	if err := r.Before(inTenant("t1"), Write{Entity: "customer", Operation: Create, Values: values}); err != nil {
		t.Fatal(err)
	}
	if values["full_name"] != "Sara" {
		t.Fatalf("values = %v", values)
	}
}

func TestHooksRunInModuleOrderAndAfterSurvivesAFailure(t *testing.T) {
	r := NewRegistry(enabledIn("t1"))
	var ran []string
	for _, module := range []string{"warranty", "b2b", "loyalty"} {
		mustRegister(t, r, module, afterCustomer, func(context.Context, Write) error {
			ran = append(ran, module)
			if module == "b2b" {
				panic("broken")
			}
			return nil
		})
	}
	if !r.Has("Customer", After) || r.Has("customer", Before) {
		t.Fatal("Has does not match what was registered")
	}
	r.After(inTenant("t1"), Write{Entity: "customer", Operation: Create})
	r.After(inTenant("t2"), Write{Entity: "customer", Operation: Create})
	if got := strings.Join(ran, ","); got != "b2b,loyalty,warranty" {
		t.Fatalf("ran %s", got)
	}
}
