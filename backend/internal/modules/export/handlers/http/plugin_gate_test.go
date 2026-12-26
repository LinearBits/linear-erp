package exporthttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestHandleExport_DisabledPluginRejected(t *testing.T) {
	const entity = "DisabledPluginExportTestEntity"
	entitypolicy.RegisterEntitySupport(entity, entitypolicy.SupportImplemented)
	pluginkit.Register(pluginkit.Manifest{
		ID:       "disabled_export_test_plugin",
		Version:  "1.0.0",
		Title:    "Disabled Export Test",
		Entities: []pluginkit.Entity{{Name: entity, Table: "disabled_export_test_entities"}},
	})

	svc := &stubExportService{}
	r := chi.NewRouter()
	r.Route("/export", func(r chi.Router) {
		NewRoutes(svc, allowAllAuthz{}).WithPluginEnabled(func(_ context.Context, _, pluginID string) bool {
			return pluginID != "disabled_export_test_plugin"
		}).Mount(r)
	})

	req := httptest.NewRequest(http.MethodPost, "/export/", strings.NewReader(`{"entity_name":"`+entity+`","format":"csv"}`))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{UserID: "u1", TenantID: "t1", CompanyID: "c1", Role: "tenant_admin"}))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (%s)", rec.Code, rec.Body.String())
	}
	if svc.calls != 0 {
		t.Fatalf("expected 0 export calls for disabled plugin, got %d", svc.calls)
	}
}
