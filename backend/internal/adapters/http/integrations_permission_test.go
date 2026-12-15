package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// grantAuthz grants exactly the listed resource:action pairs.
type grantAuthz struct {
	plugincaps.AuthorizationPort
	grants map[string]bool
}

func (g grantAuthz) CheckPermission(_ context.Context, resource, action string) error {
	if g.grants[resource+":"+action] {
		return nil
	}
	return apperr.Forbidden("denied")
}

// The raw email and SMS endpoints send anything to anyone from the
// platform's sender: a cashier's sale:create, and a manager's
// integration:create, do not open them; integration:manage (owners, admins)
// does.
func TestAllowIntegrationMessaging_requiresIntegrationManage(t *testing.T) {
	ctx := context.Background()
	cashier := grantAuthz{grants: map[string]bool{"sale:create": true, "payment:create": true}}
	if allowIntegrationMessaging(ctx, cashier) {
		t.Fatal("sale:create opened /SendEmail and /SendSMS")
	}
	manager := grantAuthz{grants: map[string]bool{"integration:create": true, "integration:view": true}}
	if allowIntegrationMessaging(ctx, manager) {
		t.Fatal("integration:create opened /SendEmail and /SendSMS")
	}
	admin := grantAuthz{grants: map[string]bool{"integration:manage": true}}
	if !allowIntegrationMessaging(ctx, admin) {
		t.Fatal("integration:manage refused /SendEmail and /SendSMS")
	}
}

func TestRequireIntegrationCapability_allowsWhenTrue(t *testing.T) {
	h := RequireIntegrationCapability(func(context.Context) bool { return true })(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusTeapot) }),
	)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(testutil.AdminContext(t))
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusTeapot {
		t.Fatalf("code %d", rec.Code)
	}
}

func TestRequireIntegrationCapability_blocksWhenFalse(t *testing.T) {
	h := RequireIntegrationCapability(func(context.Context) bool { return false })(
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("next must not run") }),
	)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(testutil.AdminContext(t))
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("code %d", rec.Code)
	}
}
