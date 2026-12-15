package session

import (
	"context"
	"net/http"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Another account's session is refused as forbidden (403), not as a failed
// sign-in (401), which would sign the caller out.
func TestTrackSession_AnotherAccountIsForbidden(t *testing.T) {
	svc := newTestService(Deps{})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "admin", Role: "tenant_admin"})
	_, err := svc.TrackSession(ctx, types.TrackSessionRequest{UserID: "cashier-1", SessionID: "s1"})
	if apperr.HTTPStatus(err) != http.StatusForbidden {
		t.Fatalf("err = %v, want 403", err)
	}
}
