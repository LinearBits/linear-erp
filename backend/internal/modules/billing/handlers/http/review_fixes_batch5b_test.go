package billinghttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/billing/service"
	"github.com/LinearBits/linear-erp/internal/modules/billing/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type spyBillingService struct {
	service.Service
	listPlansCalls int
}

func (s *spyBillingService) ListPlans(context.Context) ([]types.Plan, error) {
	s.listPlansCalls++
	return []types.Plan{}, nil
}

func TestTenantScopedBillingRoutesRequireTenantID(t *testing.T) {
	spy := &spyBillingService{}
	h := NewRoutes(spy, "", testAuthPort{})
	noTenant := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u1", Role: "tenant_admin"})

	for _, tc := range []struct {
		name   string
		method string
		target string
		body   string
		handle http.HandlerFunc
	}{
		{"customer", http.MethodGet, "/billing/customer", "", h.HandleGetCustomer},
		{"subscription", http.MethodGet, "/billing/subscription", "", h.HandleGetSubscription},
		{"payment_methods", http.MethodGet, "/billing/payment-methods", "", h.HandleListPaymentMethods},
		{"invoices", http.MethodGet, "/billing/invoices?page=1&size=10", "", h.HandleListInvoices},
		{"checkout", http.MethodPost, "https://acme.example.com/api/v1/billing/checkout", `{"plan_code":"pro","cycle":"monthly","success_url":"https://acme.example.com/ok","cancel_url":"https://acme.example.com/no"}`, h.HandleCheckout},
		{"portal", http.MethodPost, "https://acme.example.com/api/v1/billing/portal", `{"return_url":"https://acme.example.com/billing"}`, h.HandlePortal},
	} {
		req := httptest.NewRequest(tc.method, tc.target, strings.NewReader(tc.body))
		req = req.WithContext(noTenant)
		rec := httptest.NewRecorder()
		tc.handle(rec, req)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%s without tenant_id: got status %d (body: %s), want 422", tc.name, rec.Code, rec.Body.String())
		}
	}

	plansReq := httptest.NewRequest(http.MethodGet, "/billing/plans", nil).WithContext(noTenant)
	plansRec := httptest.NewRecorder()
	h.HandleListPlans(plansRec, plansReq)
	if plansRec.Code != http.StatusOK || spy.listPlansCalls != 1 {
		t.Fatalf("HandleListPlans without tenant_id: status=%d calls=%d body=%s", plansRec.Code, spy.listPlansCalls, plansRec.Body.String())
	}
}
