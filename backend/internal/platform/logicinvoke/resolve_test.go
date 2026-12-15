package logicinvoke

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type stubResolveExecutor struct {
	result *runner.Result
}

func (s *stubResolveExecutor) Execute(_ context.Context, _ string, _ map[string]any, _ string) (*runner.Result, error) {
	return s.result, nil
}

func (s *stubResolveExecutor) HasTables(_ context.Context, _ string) (bool, error) {
	return true, nil
}

func (s *stubResolveExecutor) IsPublished(_ context.Context, _ string) (bool, error) {
	return true, nil
}

func TestResolve_ReturnsOutputWithSource(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	runner.Register(&stubResolveExecutor{
		result: &runner.Result{
			Output: map[string]any{"idle_timeout_minutes": float64(30)},
			Trace:  map[string]any{"source": "embed"},
		},
	})
	t.Cleanup(func() { runner.Register(nil) })

	out := Resolve(ctx, "loyalty.validate_redemption", map[string]any{"role": "user"}, Options{RequireFeatureFlag: true})
	if !out.UsedLogic {
		t.Fatal("expected UsedLogic")
	}
	if out.Source != SourceEmbed {
		t.Fatalf("source = %q", out.Source)
	}
	if out.Output["idle_timeout_minutes"] != float64(30) {
		t.Fatalf("output = %+v", out.Output)
	}
}

func TestResolve_UnavailableEngine(t *testing.T) {
	runner.Register(nil)
	out := Resolve(context.Background(), "loyalty.validate_redemption", nil, Options{})
	if out.UsedLogic {
		t.Fatal("expected no logic")
	}
}
