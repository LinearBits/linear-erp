package app

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
)

func TestMountRealtimeRoutes_RegistersVersionedWSPath(t *testing.T) {
	r := chi.NewRouter()
	d := &authenticatedRouteDeps{
		wsHub:       adaptershttp.NewWSHub(),
		jwtMgr:      platformauth.NewJWTManager("test-secret", time.Hour),
		corsOrigins: []string{"http://localhost"},
	}
	r.Route("/api/v1", func(sub chi.Router) {
		mountRealtimeRoutes(sub, d)
	})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/ws", nil)
	req.Header.Set("Origin", "http://localhost")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code == http.StatusNotFound {
		t.Fatal("ws route not registered")
	}
}
