package entityplugin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestNewPromotedModuleRegistersHooksAndRoutes(t *testing.T) {
	prevRegistry := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	t.Cleanup(func() {
		crud.SetDefaultRegistryForTest(prevRegistry)
	})

	serviceRegistry := pluginkit.NewServiceRegistry()

	deps := depstest.New(crud.NewCRUDPort(testutil.NewMockEntityRepository()))
	deps.Registry = serviceRegistry
	spec := Spec{
		ID:    "demo",
		Title: "Demo",
		Entities: []EntitySpec{
			{Name: "DemoEntity", Table: "demo_entities"},
		},
	}

	var extraRouteMounted bool
	var publicRoutesCalled bool
	var registerFunctionsCalled bool
	var subscribersCalled bool

	mod := NewPromotedModule(deps, spec, BuildPromotedManifest(spec), PromotedOptions{
		Configurers: map[string]EntityConfigMutator{
			"DemoEntity": WithCreateUpdateNormalizers(
				func(context.Context, map[string]any) error { return nil },
				func(context.Context, map[string]any) error { return nil },
			),
		},
		StatusPath: "/health",
		Routes: func(router chi.Router) {
			extraRouteMounted = true
			router.Get("/extra", func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			})
		},
		PublicRoutes: func(any) {
			publicRoutesCalled = true
		},
		Functions: WithFunctionRegistry(func(*functions.Registry) {
			registerFunctionsCalled = true
		}),
		Subscribers: func(*events.Bus) {
			subscribersCalled = true
		},
	})

	router := chi.NewRouter()
	mod.RegisterRoutes(router)

	if !extraRouteMounted {
		t.Fatal("expected extra routes to be mounted")
	}

	svc := crud.Get("DemoEntity")
	if svc == nil {
		t.Fatal("expected DemoEntity CRUD service to be registered")
	}

	cfgProvider, ok := svc.(interface{ Config() crud.EntityConfig })
	if !ok {
		t.Fatal("expected registered service to expose Config")
	}
	cfg := cfgProvider.Config()
	if cfg.NormalizeCreate == nil {
		t.Fatal("expected NormalizeCreate hook to be wired")
	}
	if cfg.NormalizeUpdate == nil {
		t.Fatal("expected NormalizeUpdate hook to be wired")
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /health = %d, want 200", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/extra", nil)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("GET /extra = %d, want 204", rec.Code)
	}

	mod.RegisterPublicRoutes(nil)
	if !publicRoutesCalled {
		t.Fatal("expected public routes callback to run")
	}

	mod.RegisterFunctions(functions.NewRegistry())
	if !registerFunctionsCalled {
		t.Fatal("expected functions callback to run")
	}

	mod.RegisterSubscribers(nil)
	if !subscribersCalled {
		t.Fatal("expected subscribers callback to run")
	}

}

func TestWithFunctionRegistryIgnoresWrongRegistryType(t *testing.T) {
	called := false
	WithFunctionRegistry(func(*functions.Registry) {
		called = true
	})(nil)
	if called {
		t.Fatal("expected helper to ignore non-functions registry values")
	}
}
