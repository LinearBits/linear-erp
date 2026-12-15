package functions

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestSecurityFunctions_ValidateSecurityAction(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, stubDeps(&stubAuthServiceForFunctions{}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "u1", Role: "manager"})
	payload, _ := json.Marshal(map[string]string{"user_id": "u1", "action": "void_sale"})
	out, err := reg.Dispatch(ctx, "validateSecurityAction", payload)
	if err != nil {
		t.Fatal(err)
	}
	if out.(types.AuthActionResponse).Success != true {
		t.Fatalf("out=%v", out)
	}
}

func TestSecurityFunctions_ResetUserPassword_AdminSetsOtherUser(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, stubDeps(&stubAuthServiceForFunctions{}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "admin", Role: "tenant_admin"})
	payload, _ := json.Marshal(map[string]string{"user_id": "u2", "new_password": "newpass123!"})
	out, err := reg.Dispatch(ctx, "resetUserPassword", payload)
	if err != nil {
		t.Fatal(err)
	}
	if out.(map[string]any)["status"] != "ok" {
		t.Fatalf("out=%v", out)
	}
}

func TestSecurityFunctions_ResetUserPassword_RejectsSelf(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, stubDeps(&stubAuthServiceForFunctions{}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "admin", Role: "tenant_admin"})
	payload, _ := json.Marshal(map[string]string{"user_id": "admin", "new_password": "newpass123!"})
	if _, err := reg.Dispatch(ctx, "resetUserPassword", payload); err == nil {
		t.Fatal("expected self password reset to be rejected")
	}
}
