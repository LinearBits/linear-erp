package app

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestBuildOpenAPIRouter_KeyRoutes(t *testing.T) {
	r, err := BuildOpenAPIRouter()
	if err != nil {
		t.Fatalf("BuildOpenAPIRouter: %v", err)
	}

	want := map[string]string{
		"GET /api/v1/plugins/":             "plugins catalogue",
		"POST /api/v1/plugins/toggle/{id}": "plugin toggle",
		"GET /api/v1/public/files/*":       "uploaded files",
	}

	found := make(map[string]bool, len(want))
	if err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		key := method + " " + route
		if _, ok := want[key]; ok {
			found[key] = true
		}
		return nil
	}); err != nil {
		t.Fatalf("chi.Walk: %v", err)
	}

	for key, desc := range want {
		if !found[key] {
			t.Errorf("missing %s route (%s)", key, desc)
		}
	}
}

func TestBuildOpenAPIRouter_ProductionParityRoutes(t *testing.T) {
	r, err := BuildOpenAPIRouter()
	if err != nil {
		t.Fatalf("BuildOpenAPIRouter: %v", err)
	}

	want := []string{
		"GET /api/v1/bootstrap/context",
		"GET /api/platform/pluginz",
		"GET /api/v1/platform/plugins/enablement",
	}
	found := make(map[string]bool, len(want))
	if err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		key := method + " " + route
		for _, w := range want {
			if key == w {
				found[w] = true
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("chi.Walk: %v", err)
	}
	for _, w := range want {
		if !found[w] {
			t.Errorf("missing production parity route %s", w)
		}
	}
}
