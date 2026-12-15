package app

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type stubPublicModule struct {
	called bool
}

func (m *stubPublicModule) Name() string { return "stub_public" }

func (m *stubPublicModule) RegisterFunctions(_ any) {}

func (m *stubPublicModule) RegisterRoutes(_ any) {}

func (m *stubPublicModule) RegisterPublicRoutes(r any) {
	m.called = true
	router, ok := r.(chi.Router)
	if !ok {
		return
	}
	router.Get("/public/ping", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	router.Post("/auth/login", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
}

func (m *stubPublicModule) RegisterSubscribers(_ *events.Bus) {}

func TestMountPublicModuleRoutes_InvokesModuleHooks(t *testing.T) {
	mod := &stubPublicModule{}
	reg := NewModuleRegistry()
	reg.Register(mod)

	r := chi.NewRouter()
	if err := mountPublicModuleRoutes(r, &authenticatedRouteDeps{moduleRegistry: reg}); err != nil {
		t.Fatalf("mount public module routes: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/public/ping", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code == http.StatusNotFound {
		t.Fatal("public module route not mounted")
	}
	if !mod.called {
		t.Fatal("RegisterPublicRoutes was not invoked")
	}
}

func TestMountPublicRoutes_PrefixesPublicModuleRoutes(t *testing.T) {
	mod := &stubPublicModule{}
	reg := NewModuleRegistry()
	reg.Register(mod)

	r := chi.NewRouter()
	r.Route("/api/v1/public", func(r chi.Router) {
		if err := mountPublicModuleRoutes(r, &authenticatedRouteDeps{moduleRegistry: reg}); err != nil {
			t.Fatalf("mount public module routes: %v", err)
		}
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/public/public/ping", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code == http.StatusNotFound {
		t.Fatal("scoped public module route not mounted at /api/v1/public")
	}
	if !mod.called {
		t.Fatal("RegisterPublicRoutes was not invoked for scoped mount")
	}

	loginReq := httptest.NewRequest(http.MethodPost, "/api/v1/public/auth/login", nil)
	loginRec := httptest.NewRecorder()
	r.ServeHTTP(loginRec, loginReq)
	if loginRec.Code == http.StatusNotFound {
		t.Fatal("auth login route not mounted at /api/v1/public/auth/login")
	}
}

func TestMountsPluginRoutesAtAPIRoot_EdgeCases(t *testing.T) {
	if mountsPluginRoutesAtAPIRoot(pluginkit.Manifest{ID: "pos", MountAtRoot: false, Core: false}) {
		t.Fatal("non-core plugin without MountAtRoot should stay namespaced")
	}
	if mountsPluginRoutesAtAPIRoot(pluginkit.Manifest{ID: "custom_plugin", MountAtRoot: false, Core: false}) {
		t.Fatal("unknown plugin should stay namespaced")
	}
	if !mountsPluginRoutesAtAPIRoot(pluginkit.Manifest{ID: "custom_plugin", MountAtRoot: true, Core: false}) {
		t.Fatal("MountAtRoot should opt into API root")
	}
	if !mountsPluginRoutesAtAPIRoot(pluginkit.Manifest{ID: "core_mod", MountAtRoot: false, Core: true}) {
		t.Fatal("core modules should mount at API root")
	}
	if !mountsPluginRoutesAtAPIRoot(pluginkit.Manifest{ID: "pos", MountAtRoot: false, Core: true}) {
		t.Fatal("core POS module should mount at API root")
	}
}
