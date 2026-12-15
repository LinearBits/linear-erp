package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestReportsFunctions_GetTrialBalance(t *testing.T) {
	repo := &stubReportsRepo{}
	svc := NewService(reportsTestDeps(crud.NewCRUDPort(repo)))
	registry := functions.NewRegistry()
	RegisterFunctions(registry, svc)

	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	payload := json.RawMessage(`{}`)
	result, err := registry.Dispatch(ctx, "getTrialBalance", payload)
	if err != nil {
		t.Fatalf("getTrialBalance: %v", err)
	}
	m, ok := result.(*types.TrialBalanceResponse)
	if !ok {
		t.Fatalf("expected *types.TrialBalanceResponse; got %T", result)
	}
	// DTOs might initialize fields to zero values if stub data is empty.
	if m.Rows == nil {
		t.Errorf("expected rows slice to be initialized")
	}
}

func TestReportsFunctions_InvalidJSON(t *testing.T) {
	repo := &stubReportsRepo{}
	svc := NewService(reportsTestDeps(crud.NewCRUDPort(repo)))
	registry := functions.NewRegistry()
	RegisterFunctions(registry, svc)

	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	_, err := registry.Dispatch(ctx, "getTrialBalance", json.RawMessage(`{`))
	if err == nil {
		t.Fatal("expected invalid JSON error")
	}
}

func TestReportsFunctions_RejectsTenantScopeMismatch(t *testing.T) {
	repo := &stubReportsRepo{}
	svc := NewService(reportsTestDeps(crud.NewCRUDPort(repo)))
	registry := functions.NewRegistry()
	RegisterFunctions(registry, svc)

	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	_, err := registry.Dispatch(ctx, "getTrialBalance", json.RawMessage(`{"tenant_id":"t2","company_id":"c1"}`))
	if err == nil {
		t.Fatal("expected tenant scope mismatch error")
	}
	if !strings.Contains(err.Error(), "tenant_id mismatch with request scope") {
		t.Fatalf("expected tenant scope mismatch error, got: %v", err)
	}
}

func TestReportsFunctions_PlatformAdminCanUsePayloadScope(t *testing.T) {
	repo := &stubReportsRepo{}
	svc := NewService(reportsTestDeps(crud.NewCRUDPort(repo)))
	registry := functions.NewRegistry()
	RegisterFunctions(registry, svc)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "platform-1", Role: "platform_admin"})
	_, err := registry.Dispatch(
		ctx,
		"getTrialBalance",
		json.RawMessage(`{"tenant_id":"t-platform","company_id":"c-platform"}`),
	)
	if err != nil {
		t.Fatalf("expected platform_admin payload scope to be accepted, got %v", err)
	}
}

func TestReportsFunctions_GetBudgetVsActual(t *testing.T) {
	repo := &stubReportsRepo{}
	deps := reportsTestDeps(crud.NewCRUDPort(repo))
	svc := NewService(deps)
	deps.Registry.Register(plugincaps.CapBudgeting, &fakeBudgetLines{})
	registry := functions.NewRegistry()
	RegisterFunctions(registry, svc)

	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	payload := json.RawMessage(`{"fiscal_year":2024}`)
	result, err := registry.Dispatch(ctx, "getBudgetVsActual", payload)
	if err != nil {
		t.Fatalf("getBudgetVsActual: %v", err)
	}
	resp, ok := result.(*types.BudgetVsActualResponse)
	if !ok {
		t.Fatalf("expected *types.BudgetVsActualResponse; got %T", result)
	}
	if resp.FiscalYear != 2024 {
		t.Errorf("expected fiscal_year=2024 got %d", resp.FiscalYear)
	}
	if resp.Rows == nil {
		t.Errorf("expected rows slice to be initialized")
	}
}

type stubReportsRepo struct{ testutil.StubEntityRepository }

func (s *stubReportsRepo) Get(_ context.Context, _, _ string) (map[string]any, error) {
	return nil, errors.New("not found")
}

func (s *stubReportsRepo) Create(_ context.Context, _ string, payload map[string]any) (map[string]any, error) {
	out := make(map[string]any)
	for k, v := range payload {
		out[k] = v
	}
	if out["id"] == nil || out["id"] == "" {
		out["id"] = "gen-id"
	}
	return out, nil
}

func (s *stubReportsRepo) Update(_ context.Context, _, _ string, payload map[string]any) (map[string]any, error) {
	return payload, nil
}

func (s *stubReportsRepo) Delete(_ context.Context, _, _ string) (bool, error) { return true, nil }

func (s *stubReportsRepo) HardDelete(_ context.Context, _, _ string) (bool, error) { return true, nil }

var _ repository.EntityRepository = (*stubReportsRepo)(nil)
