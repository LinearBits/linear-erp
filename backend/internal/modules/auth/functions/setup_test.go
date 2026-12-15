package functions

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestSetupFunctions_GetSetupAdminEligibility(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, stubDeps(&stubAuthServiceForFunctions{}))
	out, err := reg.Dispatch(context.Background(), "getSetupAdminEligibility", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	m := out.(map[string]any)
	if _, ok := m["allowed"]; !ok {
		t.Fatalf("out=%v", m)
	}
}

func TestSetupFunctions_AssignTenantAdmin_RequiresUser(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, stubDeps(&stubAuthServiceForFunctions{}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "admin", Role: "tenant_admin"})
	if _, err := reg.Dispatch(ctx, "assignTenantAdmin", json.RawMessage(`{}`)); err == nil {
		t.Fatal("expected user_id required")
	}
}

func TestSetupFunctions_AssignTenantAdmin_RefusesDelegatedOperator(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, stubDeps(&stubAuthServiceForFunctions{}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:                  "t1",
		UserID:                    "delegate-op",
		Role:                      "platform_admin",
		DelegatedPlatformOperator: true,
	})
	for _, fn := range []string{"assignTenantAdmin", "assignSuperAdmin"} {
		if _, err := reg.Dispatch(ctx, fn, json.RawMessage(`{"user_id":"u1"}`)); err == nil {
			t.Fatalf("expected delegated platform operator %s to be refused", fn)
		}
	}
}

func TestSetupFunctions_SetupAdmin_DisabledByDefault(t *testing.T) {
	t.Setenv("ALLOW_SETUP_ADMIN", "")
	reg := functions.NewRegistry()
	RegisterFunctions(reg, stubDeps(&stubAuthServiceForFunctions{}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "u1", Role: "tenant_admin"})
	if _, err := reg.Dispatch(ctx, "setupAdmin", json.RawMessage(`{}`)); err == nil {
		t.Fatal("expected setup admin disabled without explicit env")
	}
}

func TestSetupFunctions_SetupAdmin_WhenExplicitlyAllowed(t *testing.T) {
	t.Setenv("ALLOW_SETUP_ADMIN", "true")
	t.Setenv("APP_ENV", "development")
	reg := functions.NewRegistry()
	RegisterFunctions(reg, stubDeps(&stubAuthServiceForFunctions{}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "u1", Role: "tenant_admin"})
	out, err := reg.Dispatch(ctx, "setupAdmin", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Fatal("expected response")
	}
}
