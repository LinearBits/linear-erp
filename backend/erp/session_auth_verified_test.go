package erp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	erpapp "github.com/LinearBits/linear-erp/internal/platform/app"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// Platform access lets an unverified email through to the operator routes
// only: a member's own workspace accounts are found by email, so a delegate
// whose email is unverified does not open an account under that address.
func TestUnverifiedPlatformDelegateOpensNoMemberAccount(t *testing.T) {
	viewer := &PadIdentity{Email: "someone@example.com", CanViewERPPlatform: true}
	rt := &Runtime{
		app:          &erpapp.Application{},
		sessionCache: newSessionClaimsCache(),
		padSessionResolver: func(context.Context, *http.Request) (*PadIdentity, int, string) {
			return viewer, http.StatusOK, ""
		},
	}
	for _, tenantID := range []string{"8d0b6a4e-1c3f-4b7a-9e2d-5f6a7b8c9d0e", ""} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/entities/Customer", nil)
		if tenantID != "" {
			req.Header.Set("X-Tenant-ID", tenantID)
		}
		cl, err := rt.resolveRequestSessionClaims(req)
		if err == nil || apperr.HTTPStatus(err) != http.StatusForbidden || !strings.Contains(apperr.ClientMessage(err), "verify your email") {
			t.Fatalf("tenant %q: got claims=%v err=%v, want 403 asking to verify the email", tenantID, cl, err)
		}
	}
	if !actsAsPlatformOperator(viewer, httptest.NewRequest(http.MethodGet, "/api/platform/tenants", nil), "") {
		t.Fatal("the operator routes stay open to the delegate")
	}
}
