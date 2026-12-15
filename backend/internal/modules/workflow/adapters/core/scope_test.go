package core

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	testTenantID      = "3fe04af4-c111-55e1-950d-90b8d9fd3534"
	testOtherTenantID = "7c9e6679-7425-40de-944b-e07fc1f90ae7"
)

func withTenantParam(r *http.Request, tenantID string) *http.Request {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("tenantId", tenantID)
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
}

func TestVerifyTenant_AllowsMatchingScope(t *testing.T) {
	req := httptest.NewRequest("GET", "/tenants/t1/workflows", nil)
	req = withTenantParam(req, "t1")
	req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{TenantID: "t1"}))

	if err := VerifyTenant(req); err != nil {
		t.Fatalf("VerifyTenant: %v", err)
	}
}

func TestVerifyTenant_ForbidsMismatchedScope(t *testing.T) {
	req := httptest.NewRequest("GET", "/t2/workflows", nil)
	req = withTenantParam(req, "t2")
	req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{TenantID: "t1"}))

	if err := VerifyTenant(req); err == nil {
		t.Fatal("expected forbidden for tenant mismatch")
	}
}

func TestVerifyTenant_AllowsEmptyPathTenant(t *testing.T) {
	req := httptest.NewRequest("GET", "/workflows", nil)
	req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{TenantID: "t1"}))

	if err := VerifyTenant(req); err != nil {
		t.Fatalf("VerifyTenant: %v", err)
	}
}

func TestScopeTriggerRequest_SetsTenantOnContext(t *testing.T) {
	req := httptest.NewRequest("POST", "/trigger/"+testTenantID+"/workflows/x", nil)
	req = withTenantParam(req, testTenantID)

	updated, err := ScopeTriggerRequest(req)
	if err != nil {
		t.Fatalf("ScopeTriggerRequest: %v", err)
	}
	if got := tenant.FromContext(updated.Context()).TenantID; got != testTenantID {
		t.Fatalf("tenant_id = %q, want %s", got, testTenantID)
	}
}

// The tenant segment of a public URL is caller input bound to a uuid column.
// A value that is not a tenant id used to reach the query, where PostgreSQL
// fails the statement, and came back as 500 internal_error.
func TestScopeTriggerRequest_RefusesWhatIsNotATenantID(t *testing.T) {
	segments := map[string]string{
		"free text":           "not-a-uuid",
		"short id":            "t1",
		"one character short": testTenantID[:len(testTenantID)-1],
		"trailing input":      testTenantID + "'--",
		"upper case":          strings.ToUpper(testTenantID),
		"urn form":            "urn:uuid:" + testTenantID,
		"braces":              "{" + testTenantID + "}",
		"no hyphens":          strings.ReplaceAll(testTenantID, "-", ""),
	}
	for name, segment := range segments {
		t.Run(name, func(t *testing.T) {
			req := withTenantParam(httptest.NewRequest("POST", "/trigger/x/workflows/wf-1", nil), segment)

			updated, err := ScopeTriggerRequest(req)
			var appErr *apperr.AppError
			if !errors.As(err, &appErr) || appErr.Code != CodeWorkflowNotFound || appErr.Status != http.StatusNotFound {
				t.Fatalf("err = %v, want 404 %s", err, CodeWorkflowNotFound)
			}
			if got := tenant.FromContext(updated.Context()).TenantID; got != "" {
				t.Fatalf("a refused segment scoped the request to tenant %q", got)
			}
		})
	}
}

func TestScopeTriggerRequest_RejectsMissingTenantID(t *testing.T) {
	req := httptest.NewRequest("POST", "/triggers/x", nil)
	if _, err := ScopeTriggerRequest(req); err == nil {
		t.Fatal("expected error for missing tenantId")
	}
}

func TestScopeTriggerRequest_RejectsScopeMismatch(t *testing.T) {
	req := httptest.NewRequest("POST", "/trigger/"+testOtherTenantID+"/workflows/x", nil)
	req = withTenantParam(req, testOtherTenantID)
	req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{TenantID: testTenantID}))

	if _, err := ScopeTriggerRequest(req); !apperr.IsForbidden(err) {
		t.Fatalf("err = %v, want forbidden when the host's tenant differs", err)
	}
}

// companyResolverStub is a minimal Service fake that only overrides
// ResolveWorkflowCompanyID; every other method panics if called.
type companyResolverStub struct {
	stubWorkflowCoreSvc
	companyID string
	err       error
	calledFor string
}

func (c *companyResolverStub) ResolveWorkflowCompanyID(_ context.Context, workflowID string) (string, error) {
	c.calledFor = workflowID
	return c.companyID, c.err
}

// Public bot/email/HTTP webhook triggers only know (workflow id, tenant id)
// from the URL. Without the company from the workflow's own row, every
// company-scoped read of the request filters on an empty company_id and finds
// nothing.
func TestScopeTriggerRequestCompany_ResolvesCompanyFromWorkflowRow(t *testing.T) {
	req := httptest.NewRequest("POST", "/bot/slack/t1/workflows/wf-1", nil)
	req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{TenantID: "t1"}))

	svc := &companyResolverStub{companyID: "company-1"}
	updated, err := ScopeTriggerRequestCompany(req, svc, "wf-1")
	if err != nil {
		t.Fatalf("ScopeTriggerRequestCompany: %v", err)
	}
	if svc.calledFor != "wf-1" {
		t.Fatalf("expected ResolveWorkflowCompanyID called with wf-1, got %q", svc.calledFor)
	}
	want := tenant.Scope{TenantID: "t1", CompanyID: "company-1"}
	if got := tenant.FromContext(updated.Context()); got != want {
		t.Fatalf("scope = %+v, want %+v", got, want)
	}
}

func TestScopeTriggerRequestCompany_KeepsAPinnedCompany(t *testing.T) {
	req := httptest.NewRequest("POST", "/bot/slack/t1/workflows/wf-1", nil)
	req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{TenantID: "t1", CompanyID: "company-existing"}))

	svc := &companyResolverStub{companyID: "company-1"}
	updated, err := ScopeTriggerRequestCompany(req, svc, "wf-1")
	if err != nil {
		t.Fatalf("ScopeTriggerRequestCompany: %v", err)
	}
	if svc.calledFor != "" {
		t.Fatal("expected ResolveWorkflowCompanyID not called when scope already has a company")
	}
	if got := tenant.FromContext(updated.Context()).CompanyID; got != "company-existing" {
		t.Fatalf("company_id = %q, want company-existing (unchanged)", got)
	}
}

// A public caller is never a user: whatever identity reached the public
// router is dropped before anything runs, and no role is pinned in its place
// (the run service makes the run act as the workflow owner).
func TestScopeTriggerRequestCompany_DropsTheCallerIdentity(t *testing.T) {
	req := httptest.NewRequest("POST", "/trigger/t1/workflows/wf-1", nil)
	req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{
		TenantID: "t1", UserID: "owner-1", Role: "tenant_admin", BaseRoleType: "admin", RoleID: "role-9",
		EmployeeID: "emp-1", CustomerID: "cust-1", SignupMode: tenant.SignupModeCustomer,
		ImpersonatorID: "platform-admin-1", ImpersonatorRole: "platform_admin",
	}))

	updated, err := ScopeTriggerRequestCompany(req, &companyResolverStub{companyID: "company-1"}, "wf-1")
	if err != nil {
		t.Fatalf("ScopeTriggerRequestCompany: %v", err)
	}
	want := tenant.Scope{TenantID: "t1", CompanyID: "company-1"}
	if got := tenant.FromContext(updated.Context()); got != want {
		t.Fatalf("scope = %+v, want %+v", got, want)
	}
}

func TestScopeTriggerRequestCompany_UnknownWorkflowIsAnError(t *testing.T) {
	req := httptest.NewRequest("POST", "/bot/slack/t1/workflows/wf-missing", nil)
	req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{TenantID: "t1"}))

	lookupErr := errors.New("workflow not found")
	if _, err := ScopeTriggerRequestCompany(req, &companyResolverStub{err: lookupErr}, "wf-missing"); !errors.Is(err, lookupErr) {
		t.Fatalf("err = %v, want the lookup error", err)
	}
	if _, err := ScopeTriggerRequestCompany(req, &companyResolverStub{}, "wf-missing"); err == nil {
		t.Fatal("a workflow without a company must not be scoped")
	}
}
