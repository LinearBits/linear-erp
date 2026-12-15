package functions

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Embedded in LinearBits, people sign in with their LinearBits account: ERP's
// password tools refuse with managed_by_linearbits, and a new member gets no
// ERP set-up email.
func TestCredentialToolsWhenSignInIsManagedByLinearBits(t *testing.T) {
	svc := &stubAuthServiceForFunctions{}
	deps := stubDeps(svc)
	deps.ManagedByLinearBits = true
	reg := functions.NewRegistry()
	RegisterFunctions(reg, deps)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "admin", Role: "tenant_admin"})

	for name, payload := range map[string]map[string]string{
		"sendPasswordResetEmail": {"user_id": "u2"},
		"resetUserPassword":      {"user_id": "u2", "new_password": "newpass123!"},
	} {
		raw, _ := json.Marshal(payload)
		_, err := reg.Dispatch(ctx, name, raw)
		if apperr.HTTPStatus(err) != http.StatusConflict || apperr.ToCode(err) != codeManagedByLinearBits {
			t.Fatalf("%s = %v (status %d, code %q), want 409 %s", name, err, apperr.HTTPStatus(err), apperr.ToCode(err), codeManagedByLinearBits)
		}
	}

	raw, _ := json.Marshal(map[string]any{"email": "new@example.com", "full_name": "New User", "role": "cashier"})
	out, err := reg.Dispatch(ctx, "createUserWithDetails", raw)
	if err != nil {
		t.Fatal(err)
	}
	if out.(map[string]any)["setup_email_sent"] != false || svc.lastSetupEmailUser != nil {
		t.Fatalf("an ERP set-up email was sent to a LinearBits member: out=%v", out)
	}
}
