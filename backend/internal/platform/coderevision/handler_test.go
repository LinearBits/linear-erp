package coderevision

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A tenant reaches a revision through the module that owns its resource, which
// validates a submission, applies an approval and masks what it returns. These
// routes took any content as a logic revision and published it as it was (and
// production executes the published revision), and returned stored content
// unmasked, to anyone holding the revision grants. Only a platform operator
// gets past the door now; a company's own revisions stay scoped by GetScoped.
func TestGenericRevisionRoutesArePlatformOperatorOnly(t *testing.T) {
	rev := baseRevision()
	rev.ResourceType = ResourceLogic
	rev.ResourceID = "pricing.resolve"
	rev.ScopeLevel = ScopeCompany
	rev.CompanyID = "company-a"
	pool := &fakePool{getRow: fakeRow{rev: rev}, execTag: pgconn.NewCommandTag("UPDATE 1")}
	handler := NewHandler(pool, nil, testutil.NoOpTxManager{}).WithAuthz(granting(
		revisionResource+"."+plugincaps.ActionView,
		revisionResource+"."+plugincaps.ActionPublish,
		revisionResource+"."+plugincaps.ActionApprove,
	))
	registerTestPublishTargets(handler.store)
	router := chi.NewRouter()
	handler.Mount(router)

	call := func(ctx context.Context, method, path, body string) int {
		req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec.Code
	}

	// A second tenant admin of the owning company: every grant, not the submitter.
	tenantAdmin := companyCtx("company-a")
	for _, route := range []struct{ method, path, body string }{
		{http.MethodGet, "/pending", ""},
		{http.MethodGet, "/logic/pricing.resolve/revisions", ""},
		{http.MethodGet, "/revisions/rev-1", ""},
		{http.MethodPost, "/logic/pricing.resolve/submit", `{"content":{"graph":{"nodes":[]},"tables":[]}}`},
		{http.MethodPost, "/revisions/rev-1/approve", ""},
		{http.MethodPost, "/revisions/rev-1/reject", `{"reason":"no"}`},
		{http.MethodPost, "/revisions/rev-1/request-live-restore", `{}`},
	} {
		if code := call(tenantAdmin, route.method, route.path, route.body); code != http.StatusForbidden {
			t.Errorf("%s %s as a tenant admin = %d, want 403", route.method, route.path, code)
		}
	}
	if pool.lastExec != "" {
		t.Fatalf("a refused request wrote: %s", pool.lastExec)
	}

	operator := tenant.WithScope(context.Background(), tenant.Scope{
		UserID: "operator-1", TenantID: "tenant-1", CompanyID: "company-a", Role: "platform_admin",
	})
	if code := call(operator, http.MethodGet, "/revisions/rev-1", ""); code != http.StatusOK {
		t.Fatalf("platform operator read = %d, want 200", code)
	}
	if code := call(operator, http.MethodPost, "/revisions/rev-1/approve", ""); code != http.StatusOK {
		t.Fatalf("platform operator approve = %d, want 200", code)
	}
	if pool.lastExec == "" {
		t.Fatal("the operator's approval wrote nothing")
	}
}
