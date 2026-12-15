package app

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/storage"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

func TestMountAuthenticatedRoutes_Smoke(t *testing.T) {
	repo := testutil.StubEntityRepository{}
	crudPort := crud.NewCRUDPort(repo)
	fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{Repo: repo, Registry: functions.NewRegistry(), Authz: authztest.DenyAll{}})
	if err != nil {
		t.Fatalf("function handler: %v", err)
	}
	eh := adaptershttp.NewEntityHandler(crudPort, testutil.NoOpTxManager{}, nil, testutil.BusOutbox{}, testAuthz)
	reg := pluginkit.NewServiceRegistry()

	r := chi.NewRouter()
	if err := mountAuthenticatedRoutes(r, &authenticatedRouteDeps{
		funcHandler:         fh,
		entityHandler:       eh,
		integrationsHandler: adaptershttp.NewIntegrationsHandler(platformcfg.Config{}, nil, pluginkit.AIFromRegistry(reg), testAuthz),
		filesHandler:        platformhttp.NewFilesHandler(storage.NewLocalStorage(t.TempDir()), 1<<20),
		moduleRegistry:      NewModuleRegistry(),
		moduleServices:      &ModuleServices{ServiceRegistry: reg},
	}); err != nil {
		t.Fatalf("mount authenticated routes: %v", err)
	}

	paths := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/functions/health"},
		{http.MethodGet, "/entities/User"},
		{http.MethodPost, "/integrations/core/InvokeLLM"},
		{http.MethodPost, "/files"},
	}
	for _, tc := range paths {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		if tc.method == http.MethodPost {
			req.Header.Set("Content-Type", "application/json")
			req.Body = http.NoBody
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code == http.StatusNotFound {
			t.Fatalf("%s %s returned 404 — route not mounted", tc.method, tc.path)
		}
	}
}
