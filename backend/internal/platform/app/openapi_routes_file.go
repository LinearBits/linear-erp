package app

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"

	"github.com/go-chi/chi/v5"
)

type openAPIRouteEntry struct {
	Method  string `json:"method"`
	Pattern string `json:"pattern"`
}

// WriteRoutesFile walks the production router and writes docs/routes.json.
func WriteRoutesFile() (int, error) {
	r, err := BuildOpenAPIRouter()
	if err != nil {
		return 0, err
	}
	var routes []openAPIRouteEntry
	if err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		routes = append(routes, openAPIRouteEntry{Method: method, Pattern: route})
		return nil
	}); err != nil {
		return 0, err
	}
	sort.Slice(routes, func(i, j int) bool {
		if routes[i].Pattern == routes[j].Pattern {
			return routes[i].Method < routes[j].Method
		}
		return routes[i].Pattern < routes[j].Pattern
	})
	out := filepath.Join("docs", "routes.json")
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return 0, err
	}
	f, err := os.Create(out)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err := enc.Encode(routes); err != nil {
		return 0, err
	}
	return len(routes), nil
}
