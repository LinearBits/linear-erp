package functions

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestSecurityFunctions_RequestPasswordReset(t *testing.T) {
	reg := functions.NewRegistry()
	stub := &stubAuthServiceForFunctions{}
	RegisterFunctions(reg, stubDeps(stub))

	payload, _ := json.Marshal(map[string]any{
		"email":   "user@example.com",
		"app_url": "http://localhost:5173",
	})
	out, err := reg.Dispatch(context.Background(), "requestPasswordReset", payload)
	if err != nil {
		t.Fatal(err)
	}
	m := out.(map[string]any)
	if m["success"] != true {
		t.Fatalf("out=%v", m)
	}
}

func TestSecurityFunctions_VerifyEmail(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, stubDeps(&stubAuthServiceForFunctions{}))

	payload, _ := json.Marshal(map[string]any{"token": "tok"})
	out, err := reg.Dispatch(context.Background(), "verifyEmail", payload)
	if err != nil {
		t.Fatal(err)
	}
	if m := out.(map[string]any); m["status"] != "verified" || m["email"] != "verified@example.com" {
		t.Fatalf("out=%v", out)
	}
}

func TestSecurityFunctions_ValidatePermission_NormalizesFields(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, stubDeps(&stubAuthServiceForFunctions{}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "u1", Role: "admin"})

	payload, _ := json.Marshal(map[string]any{"permission": "view", "resource_id": "sale"})
	out, err := reg.Dispatch(ctx, "validatePermission", payload)
	if err != nil {
		t.Fatal(err)
	}
	res := out.(types.AuthActionResponse)
	if !res.Success {
		t.Fatalf("out=%v", out)
	}
}

func TestSecurityFunctions_SendPasswordResetEmail_RequiresUserID(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, stubDeps(&stubAuthServiceForFunctions{}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "u1", Role: "admin"})
	if _, err := reg.Dispatch(ctx, "sendPasswordResetEmail", json.RawMessage(`{}`)); err == nil {
		t.Fatal("expected error")
	}
}

func TestSecurityFunctions_ResendVerificationEmail(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, stubDeps(&stubAuthServiceForFunctions{}))
	payload, _ := json.Marshal(map[string]any{"email": "user@example.com"})
	out, err := reg.Dispatch(context.Background(), "resendVerificationEmail", payload)
	if err != nil {
		t.Fatal(err)
	}
	if out.(map[string]any)["status"] != "sent" {
		t.Fatalf("out=%v", out)
	}
}
