package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestSubscriptionEndedStatuses(t *testing.T) {
	for _, s := range []string{"suspended", "cancelled", "canceled", "Expired", "incomplete_expired"} {
		if !SubscriptionEnded(s) {
			t.Errorf("%q must end the subscription", s)
		}
	}
	for _, s := range []string{"", "active", "trialing", "trial", "past_due", "unpaid", "paused", "incomplete"} {
		if SubscriptionEnded(s) {
			t.Errorf("%q must not end the subscription", s)
		}
	}
}

func gateRequest(t *testing.T, gate func(http.Handler) http.Handler, scope tenant.Scope, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	h := gate(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	req := httptest.NewRequest(method, path, strings.NewReader("{}"))
	req = req.WithContext(tenant.WithScope(req.Context(), scope))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// A workspace whose subscription ended is read-only: reads, reads sent as
// POST, signing out, billing and exports pass; every other write is refused.
func TestSubscriptionWriteGateMakesAnEndedWorkspaceReadOnly(t *testing.T) {
	tenantID := uuid.NewString()
	lookup := func(context.Context, string) (TenantSubscription, bool, error) {
		return TenantSubscription{Status: "canceled"}, true, nil
	}
	readOnly := func(fn string) bool { return fn == "salesDashboardSummary" || fn == "getCustomer" }
	gate := SubscriptionWriteGate(lookup, readOnly)
	member := tenant.Scope{TenantID: tenantID, UserID: "u1", Role: "tenant_admin"}
	t.Cleanup(func() { forgetTenantSubscription(tenantID) })

	open := []struct{ method, path string }{
		{http.MethodGet, "/api/v1/entities/Customer"},
		{http.MethodPost, "/api/v1/entities/Customer/filter"},
		{http.MethodPost, "/api/v1/entities/Customer/list"},
		{http.MethodPost, "/api/v1/functions/getCustomer"},
		{http.MethodPost, "/api/v1/functions/salesDashboardSummary"},
		{http.MethodPost, "/api/v1/auth/logout"},
		{http.MethodPost, "/api/v1/billing/checkout"},
		{http.MethodPost, "/api/v1/billing/portal"},
		{http.MethodPost, "/api/v1/export/"},
	}
	for _, c := range open {
		if rec := gateRequest(t, gate, member, c.method, c.path); rec.Code != http.StatusNoContent {
			t.Errorf("%s %s = %d, want it to pass", c.method, c.path, rec.Code)
		}
	}
	refused := []struct{ method, path string }{
		{http.MethodPost, "/api/v1/entities/Customer"},
		{http.MethodPut, "/api/v1/entities/Customer/c1"},
		{http.MethodDelete, "/api/v1/entities/Customer/c1"},
		{http.MethodPost, "/api/v1/functions/processSaleTransaction"},
		// Only the registry's read-only flag opens a function, not its name.
		{http.MethodPost, "/api/v1/functions/checkCreditLimit"},
		{http.MethodPost, "/api/v1/companies/c1/invitations"},
	}
	for _, c := range refused {
		rec := gateRequest(t, gate, member, c.method, c.path)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), strconv.Itoa(1111)) {
			t.Errorf("%s %s = %d %s, want 403 subscription_inactive", c.method, c.path, rec.Code, rec.Body.String())
		}
	}

	// Platform operators acting in the workspace are not held.
	operator := tenant.Scope{TenantID: tenantID, UserID: "op", Role: "tenant_admin", ImpersonatorID: "op", ImpersonatorRole: "platform_admin"}
	if rec := gateRequest(t, gate, operator, http.MethodPost, "/api/v1/entities/Customer"); rec.Code != http.StatusNoContent {
		t.Fatalf("operator write = %d, want it to pass", rec.Code)
	}
}

func TestSubscriptionWriteGateLeavesOtherWorkspacesAlone(t *testing.T) {
	cases := []struct {
		name     string
		tenantID string
		sub      TenantSubscription
		found    bool
	}{
		{"active", uuid.NewString(), TenantSubscription{Status: "active"}, true},
		{"trialing", uuid.NewString(), TenantSubscription{Status: "trialing"}, true},
		{"past due", uuid.NewString(), TenantSubscription{Status: "past_due"}, true},
		{"no subscription", uuid.NewString(), TenantSubscription{}, true},
		{"system tenant flagged", uuid.NewString(), TenantSubscription{Status: "canceled", System: true}, true},
		{"the system tenant id", tenant.SystemTenantID, TenantSubscription{Status: "canceled"}, true},
		{"gone (the account check refuses it)", uuid.NewString(), TenantSubscription{}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Cleanup(func() { forgetTenantSubscription(tc.tenantID) })
			gate := SubscriptionWriteGate(func(context.Context, string) (TenantSubscription, bool, error) {
				return tc.sub, tc.found, nil
			}, nil)
			scope := tenant.Scope{TenantID: tc.tenantID, UserID: "u1", Role: "tenant_admin"}
			if rec := gateRequest(t, gate, scope, http.MethodPost, "/api/v1/entities/Customer"); rec.Code != http.StatusNoContent {
				t.Fatalf("write = %d, want it to pass", rec.Code)
			}
		})
	}
}

func TestSubscriptionWriteGateCachesAndForgets(t *testing.T) {
	tenantID := uuid.NewString()
	t.Cleanup(func() { forgetTenantSubscription(tenantID) })
	status, calls := "active", 0
	gate := SubscriptionWriteGate(func(context.Context, string) (TenantSubscription, bool, error) {
		calls++
		return TenantSubscription{Status: status}, true, nil
	}, nil)
	scope := tenant.Scope{TenantID: tenantID, UserID: "u1", Role: "admin"}
	write := func() int {
		return gateRequest(t, gate, scope, http.MethodPost, "/api/v1/entities/Customer").Code
	}
	first := write()
	second := write()
	if first != http.StatusNoContent || second != http.StatusNoContent || calls != 1 {
		t.Fatalf("calls = %d, want one lookup for two writes", calls)
	}
	status = "canceled"
	forgetTenantLocally(tenantID)
	if got := write(); got != http.StatusForbidden {
		t.Fatalf("after invalidation write = %d, want 403", got)
	}
}

func TestSubscriptionWriteGateFailsClosedOnLookupError(t *testing.T) {
	tenantID := uuid.NewString()
	gate := SubscriptionWriteGate(func(context.Context, string) (TenantSubscription, bool, error) {
		return TenantSubscription{}, false, errors.New("db down")
	}, nil)
	scope := tenant.Scope{TenantID: tenantID, UserID: "u1", Role: "admin"}
	if rec := gateRequest(t, gate, scope, http.MethodPost, "/api/v1/entities/Customer"); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("write = %d, want 503", rec.Code)
	}
	if rec := gateRequest(t, gate, scope, http.MethodGet, "/api/v1/entities/Customer"); rec.Code != http.StatusNoContent {
		t.Fatalf("read = %d, want it to pass without a lookup", rec.Code)
	}
}
