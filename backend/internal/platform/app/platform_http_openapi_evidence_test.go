package app

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"
)

// Platform block evidence: http-openapi-drift — key platform routes stay registered.
func TestHttpOpenapiDrift_KeyRoutesStable(t *testing.T) {
	r, err := BuildOpenAPIRouter()
	if err != nil {
		t.Fatalf("BuildOpenAPIRouter: %v", err)
	}
	required := []string{
		"GET /api/v1/plugins/",
		"POST /api/v1/plugins/toggle/{id}",
	}
	found := map[string]bool{}
	_ = chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		key := method + " " + route
		for _, req := range required {
			if key == req {
				found[req] = true
			}
		}
		return nil
	})
	for _, req := range required {
		if !found[req] {
			t.Fatalf("openapi router drift: missing %s", req)
		}
	}
}
