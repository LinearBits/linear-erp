package pos

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/pos/service"
	"github.com/LinearBits/linear-erp/internal/modules/pos/service/postest"
	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/platform/commands"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestPOSFunctions_ResolvePosRegisterContext(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Register", map[string]any{"id": "reg-1", "name": "Test types.Register", "tenant_id": "t1", "company_id": "c1"})
	svc := service.NewService(posTestDeps(crud.NewCRUDPort(repo)), postest.NewRepository(repo))
	registry := functions.NewRegistry()
	service.RegisterFunctions(registry, svc, posTestDeps(crud.NewCRUDPort(repo)))

	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "wrong", UserID: "u1", Role: "admin"},
	)
	payload := json.RawMessage(`{"register_id":"reg-1"}`)
	result, err := registry.Dispatch(ctx, "resolvePosRegisterContext", payload)
	if err != nil {
		t.Fatalf("resolvePosRegisterContext: %v", err)
	}
	res := result.(*types.ResolveRegisterResponse)
	if !res.Success {
		t.Fatalf("expected success; got %+v", res)
	}
	if res.Register == nil {
		t.Fatal("expected register to be non-nil")
	}
	if res.Register.CompanyID != "c1" || res.Register.TenantID != "t1" {
		t.Fatalf("expected home company/tenant in data (c1/t1); got %+v (types.Register: %+v)", res, res.Register)
	}
}

func TestPOSFunctions_ResolvePosRegisterContext_NotFound(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	svc := service.NewService(posTestDeps(crud.NewCRUDPort(repo)), postest.NewRepository(repo))
	registry := functions.NewRegistry()
	service.RegisterFunctions(registry, svc, posTestDeps(crud.NewCRUDPort(repo)))

	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	payload := json.RawMessage(`{"registerId":"missing"}`)
	_, err := registry.Dispatch(ctx, "resolvePosRegisterContext", payload)
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestPOSFunctions_GetPosInitData_RegisterNotFound(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed(
		"Employee",
		map[string]any{
			"id":                "emp-u1",
			"user_id":           "u1",
			"tenant_id":         "t1",
			"company_id":        "c1",
			"employment_status": "active",
		},
	)
	svc := posInitDataTestService(repo)
	registry := functions.NewRegistry()
	service.RegisterFunctions(registry, svc, posTestDeps(crud.NewCRUDPort(repo)))

	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	payload := json.RawMessage(`{"mode":"essential","register_id":"does-not-exist"}`)
	_, err := registry.Dispatch(ctx, "getPosInitData", payload)
	if err == nil {
		t.Fatal("expected error for unknown register")
	}
	if !apperr.IsNotFound(err) {
		t.Fatalf("expected not found; got %v", err)
	}
}

func TestPOSFunctions_GetPosInitData_RegisterScopeMismatch(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed(
		"Employee",
		map[string]any{
			"id":                "emp-u1",
			"user_id":           "u1",
			"tenant_id":         "t1",
			"company_id":        "c1",
			"employment_status": "active",
		},
	)
	repo.Seed(
		"Register",
		map[string]any{"id": "reg-1", "name": "Test types.Register", "tenant_id": "t1", "company_id": "other-co"},
	)
	svc := posInitDataTestService(repo)
	registry := functions.NewRegistry()
	service.RegisterFunctions(registry, svc, posTestDeps(crud.NewCRUDPort(repo)))

	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	payload := json.RawMessage(`{"mode":"register_only","register_id":"reg-1"}`)
	_, err := registry.Dispatch(ctx, "getPosInitData", payload)
	if err == nil {
		t.Fatal("expected scope mismatch error")
	}
	if !apperr.IsForbidden(err) {
		t.Fatalf("expected forbidden; got %v", err)
	}
}

func TestPOSFunctions_GetPosUsers(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	svc := posInitDataTestService(repo)
	registry := functions.NewRegistry()
	service.RegisterFunctions(registry, svc, posTestDeps(crud.NewCRUDPort(repo)))

	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	payload := json.RawMessage(`{}`)
	result, err := registry.Dispatch(ctx, "getPosUsers", payload)
	if err != nil {
		t.Fatalf("getPosUsers: %v", err)
	}
	res := result.(*types.PosUsersResponse)
	if !res.Success {
		t.Fatalf("expected success=true in response envelope; got %+v", res)
	}
	if res.Total != 0 {
		t.Errorf("expected total 0; got %v", res.Total)
	}
	if res.Page != 1 {
		t.Errorf("expected page 1; got %v", res.Page)
	}
	if res.Size != pagination.DefaultPageSize {
		t.Errorf("expected size %d; got %v", pagination.DefaultPageSize, res.Size)
	}
}

func TestPOSFunctions_GetPosInitData(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Register", map[string]any{"id": "reg-1", "name": "Test types.Register", "tenant_id": "t1", "company_id": "c1"})
	repo.Seed(
		"Employee",
		map[string]any{"id": "emp-u1", "user_id": "u1", "tenant_id": "t1", "company_id": "c1", "status": "active"},
	)
	svc := posInitDataTestService(repo)
	registry := functions.NewRegistry()
	service.RegisterFunctions(registry, svc, posTestDeps(crud.NewCRUDPort(repo)))

	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	payload := json.RawMessage(`{"mode":"register_only","register_id":"reg-1"}`)
	result, err := registry.Dispatch(ctx, "getPosInitData", payload)
	if err != nil {
		t.Fatalf("getPosInitData: %v", err)
	}
	res := result.(*types.PosInitResponse)
	if !res.Success {
		t.Fatalf("expected success=true; got %v", res.Success)
	}
	if res.Data.Register == nil {
		t.Fatalf("expected register key in data")
	}
}

func TestPOSFunctions_GetPosInitData_RejectsInvalidMode(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Register", map[string]any{"id": "reg-1", "name": "Test types.Register", "tenant_id": "t1", "company_id": "c1"})
	repo.Seed(
		"Employee",
		map[string]any{"id": "emp-u1", "user_id": "u1", "tenant_id": "t1", "company_id": "c1", "status": "active"},
	)
	svc := posInitDataTestService(repo)
	registry := functions.NewRegistry()
	service.RegisterFunctions(registry, svc, posTestDeps(crud.NewCRUDPort(repo)))

	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	payload := json.RawMessage(`{"mode":"not_supported","register_id":"reg-1"}`)
	if _, err := registry.Dispatch(ctx, "getPosInitData", payload); err == nil {
		t.Fatal("expected invalid mode error")
	}
}

func TestPOSFunctions_GetPosInitData_RequiresEmployeeProfile(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Register", map[string]any{"id": "reg-1", "name": "Test types.Register", "tenant_id": "t1", "company_id": "c1"})
	svc := posInitDataTestService(repo)
	registry := functions.NewRegistry()
	service.RegisterFunctions(registry, svc, posTestDeps(crud.NewCRUDPort(repo)))

	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	payload := json.RawMessage(`{"mode":"register_only","register_id":"reg-1"}`)
	_, err := registry.Dispatch(ctx, "getPosInitData", payload)
	if err == nil {
		t.Fatal("expected employee profile access error")
	}
	if !apperr.IsForbidden(err) {
		t.Fatalf("expected forbidden error; got %v", err)
	}
}

func newPOSRegistry() (*functions.Registry, context.Context) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Register", map[string]any{
		"id": "reg-1", "tenant_id": "t1", "company_id": "c1", "current_balance": 0.0,
	})
	crudPort := crud.NewCRUDPort(repo)
	deps := postest.Deps(crudPort)
	svc := postest.NewServiceFromDeps(deps, postest.NewRepository(repo))
	deps.Registry.Register(plugincaps.CapPOSSessionOps, NewSessionOpsPort(svc))
	svcRegistry := deps.Registry
	bus := commands.NewBus(nil)
	commands.WireBus(bus, commands.WireDeps{Registry: svcRegistry})
	reg := functions.NewRegistry()
	commands.AttachToRegistry(reg, bus)
	service.RegisterFunctions(reg, svc, deps)
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	return reg, ctx
}

func isDecodeError(err error) bool {
	return err != nil && strings.Contains(err.Error(), "invalid payload")
}

func TestAdjustRegisterCash_AcceptsTheTerminalPayload(t *testing.T) {
	reg, ctx := newPOSRegistry()
	payload := json.RawMessage(`{"register_id":"reg-1","movement_type":"cash_in","amount":100,"reason":"float","notes":"n","idempotency_key":"k1"}`)
	if _, err := reg.Dispatch(ctx, "adjustRegisterCash", payload); isDecodeError(err) {
		t.Fatalf("terminal payload rejected: %v", err)
	}
}

func TestAdjustRegisterCash_RejectsUnknownField(t *testing.T) {
	reg, ctx := newPOSRegistry()
	payload := json.RawMessage(`{"register_id":"r1","amount":100,"totally_unknown":"x"}`)
	_, err := reg.Dispatch(ctx, "adjustRegisterCash", payload)
	if !isDecodeError(err) {
		t.Fatal("expected unknown field to be rejected")
	}
}

func TestGetSessions_AcceptsCompanyID(t *testing.T) {
	reg, ctx := newPOSRegistry()
	payload := json.RawMessage(`{"company_id":"c1","status":"open"}`)
	_, err := reg.Dispatch(ctx, "getSessions", payload)
	if isDecodeError(err) {
		t.Fatalf("company_id rejected: %v", err)
	}
}

func TestGetSessions_AcceptsRegisterID(t *testing.T) {
	reg, ctx := newPOSRegistry()
	payload := json.RawMessage(`{"register_id":"r1","status":"open","size":10}`)
	_, err := reg.Dispatch(ctx, "getSessions", payload)
	if isDecodeError(err) {
		t.Fatalf("register_id rejected: %v", err)
	}
}

func TestGetSessions_RejectsUnknownField(t *testing.T) {
	reg, ctx := newPOSRegistry()
	payload := json.RawMessage(`{"status":"open","bogus":"x"}`)
	_, err := reg.Dispatch(ctx, "getSessions", payload)
	if !isDecodeError(err) {
		t.Fatal("expected unknown field to be rejected")
	}
}
