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

// A session row is reported by its own account: a manager may not write one
// for an employee, which would list a device and role that employee never used.
func TestTrackSession_OnlyTheCallersOwn(t *testing.T) {
	reg := functions.NewRegistry()
	svc := &stubAuthServiceForFunctions{}
	RegisterFunctions(reg, stubDeps(svc))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "mgr", Role: "manager"})

	other, _ := json.Marshal(map[string]string{"user_id": "cashier-1", "session_id": "s1"})
	if _, err := reg.Dispatch(ctx, "trackSession", other); apperr.HTTPStatus(err) != http.StatusForbidden {
		t.Fatalf("another user's session: err = %v, want 403", err)
	}
	own, _ := json.Marshal(map[string]string{"session_id": "s1"})
	if _, err := reg.Dispatch(ctx, "trackSession", own); err != nil {
		t.Fatalf("own session: %v", err)
	}
}
