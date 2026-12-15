package possessionhttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	postypes "github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
)

type stubSessionHTTPService struct {
	postypes.Service
	logoutCalled bool
}

func (s *stubSessionHTTPService) CashierLogout(_ context.Context, _ postypes.CashierLogoutRequest) error {
	s.logoutCalled = true
	return nil
}

func (s *stubSessionHTTPService) GetTenantSecurity(_ context.Context, _ string) (*postypes.TenantSecurityResponse, error) {
	return &postypes.TenantSecurityResponse{}, nil
}

func (s *stubSessionHTTPService) ListDevices(_ context.Context, _, _ string) ([]postypes.DeviceListItem, error) {
	return []postypes.DeviceListItem{{DeviceID: "dev-1"}}, nil
}

func (s *stubSessionHTTPService) DeviceTTL() time.Duration {
	return time.Hour
}

func TestHandleCashierLogout(t *testing.T) {
	svc := &stubSessionHTTPService{}
	h := NewRoutes(svc, testAuthPort{})
	r := httptest.NewRequest(http.MethodPost, "/pos/sessions/cashier-logout", strings.NewReader(`{}`))
	w := httptest.NewRecorder()
	h.handleCashierLogout(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	if !svc.logoutCalled {
		t.Fatal("expected logout delegation")
	}
}

func TestHandleGetTenantSecurity(t *testing.T) {
	svc := &stubSessionHTTPService{}
	h := NewRoutes(svc, testAuthPort{})
	r := httptest.NewRequest(http.MethodGet, "/pos/tenant-security", nil)
	r = withScopeAndPerm(r, "tenant-A")
	w := httptest.NewRecorder()
	h.handleGetTenantSecurity(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestHandleListDevices(t *testing.T) {
	svc := &stubSessionHTTPService{}
	h := NewRoutes(svc, testAuthPort{})
	r := httptest.NewRequest(http.MethodGet, "/pos/devices", nil)
	r = withScopeAndPerm(r, "tenant-A")
	w := httptest.NewRecorder()
	h.handleListDevices(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}
