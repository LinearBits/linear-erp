package exporthttp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

type allowAllAuthz struct{ authztest.DenyAll }

func (allowAllAuthz) CheckPermission(context.Context, string, string) error { return nil }

type stubExportService struct {
	calls     int
	rows      int64
	failWrite bool
}

func (s *stubExportService) Count(context.Context, string, map[string]any) (int64, int64, error) {
	return s.rows, 100, nil
}

func (s *stubExportService) ExportCSV(_ context.Context, _ string, _ map[string]any, _ []string, w io.Writer) error {
	s.calls++
	if s.failWrite {
		_, _ = io.WriteString(w, "id\n1\n")
		return errors.New("database went away")
	}
	return nil
}

func (s *stubExportService) ExportJSON(context.Context, string, map[string]any, io.Writer) error {
	s.calls++
	return nil
}

// A tenant admin's "*" wildcard passes the export permission check, so a
// platform-only entity must still be refused to anyone but a platform operator.
func TestHandleExport_PlatformOnlyEntity(t *testing.T) {
	const entity = "PlatformOnlyExportRouteTestEntity"
	entitypolicy.Register(entity, entitypolicy.Behavior{Global: true, PlatformOnly: true})
	entitypolicy.RegisterEntitySupport(entity, entitypolicy.SupportImplemented)

	for _, tc := range []struct {
		role     string
		tenantID string
		wantCode int
	}{
		{role: "tenant_admin", tenantID: "t1", wantCode: http.StatusForbidden},
		{role: "company_admin", tenantID: "t1", wantCode: http.StatusForbidden},
		{role: "platform_admin", wantCode: http.StatusOK},
	} {
		t.Run(tc.role, func(t *testing.T) {
			svc := &stubExportService{}
			r := chi.NewRouter()
			r.Route("/export", func(r chi.Router) {
				NewRoutes(svc, allowAllAuthz{}).Mount(r)
			})
			req := httptest.NewRequest(http.MethodPost, "/export/", strings.NewReader(`{"entity_name":"`+entity+`","format":"csv"}`))
			req.Header.Set("Content-Type", "application/json")
			req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{UserID: "u1", TenantID: tc.tenantID, Role: tc.role}))
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != tc.wantCode {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, tc.wantCode, rec.Body.String())
			}
			if wantCalls := map[bool]int{true: 1, false: 0}[tc.wantCode == http.StatusOK]; svc.calls != wantCalls {
				t.Fatalf("export service calls = %d, want %d", svc.calls, wantCalls)
			}
		})
	}
}

// An export over the row limit is refused before anything is written; a
// CSV that fails after its header says so at its end.
func TestHandleExport_LimitAndIncompleteMarker(t *testing.T) {
	const entity = "ExportLimitRouteTestEntity"
	entitypolicy.RegisterEntitySupport(entity, entitypolicy.SupportImplemented)
	run := func(svc *stubExportService) *httptest.ResponseRecorder {
		r := chi.NewRouter()
		r.Route("/export", func(r chi.Router) { NewRoutes(svc, allowAllAuthz{}).Mount(r) })
		req := httptest.NewRequest(http.MethodPost, "/export/", strings.NewReader(`{"entity_name":"`+entity+`","format":"csv"}`))
		req.Header.Set("Content-Type", "application/json")
		req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{UserID: "u1", TenantID: "t1", CompanyID: "c1", Role: "tenant_admin"}))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}
	if rec := run(&stubExportService{rows: 101}); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("over-limit export: status %d, want 413 (%s)", rec.Code, rec.Body.String())
	}
	rec := run(&stubExportService{rows: 2, failWrite: true})
	if !strings.Contains(rec.Body.String(), "EXPORT INCOMPLETE") {
		t.Fatalf("failed export body = %q, want the incomplete marker", rec.Body.String())
	}
}
