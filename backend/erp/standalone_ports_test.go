package erp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNewStandalonePortsValidatesConfig(t *testing.T) {
	if _, err := NewStandalonePorts(StandalonePortsConfig{}); err == nil {
		t.Fatal("expected error for missing CORE_PLATFORM_URL")
	}
	if _, err := NewStandalonePorts(StandalonePortsConfig{CorePlatformURL: "http://localhost:8080"}); err == nil {
		t.Fatal("expected error for missing INTERNAL_SERVICE_JWT_SECRET")
	}
}

func TestStandalonePortsResolvesSessionAndPublishesEvent(t *testing.T) {
	var sawAuth, sawScope, sawEvent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawAuth = r.Header.Get("Authorization")
		sawScope = r.Header.Get("X-Linear-Scope")
		switch r.URL.Path {
		case "/api/internal/v1/auth/resolve-session":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["cookie"] == "lb_session=suspended" {
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(http.StatusForbidden)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"code":   "forbidden",
					"detail": "account suspended",
				})
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"profile_id": "prof-1",
				"email":      "ada@example.com",
			})
		case "/api/internal/v1/events/erp":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			sawEvent, _ = body["event_type"].(string)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	ports, err := NewStandalonePorts(StandalonePortsConfig{
		CorePlatformURL:  srv.URL,
		ServiceJWTSecret: "0123456789abcdef0123456789abcdef",
		HTTPClient:       srv.Client(),
	})
	if err != nil {
		t.Fatalf("NewStandalonePorts: %v", err)
	}

	ctx := context.Background()
	// Missing cookie skips remote call.
	emptyReq := httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
	if id, status, msg := ports.SessionResolver()(ctx, emptyReq); status != 0 || msg != "" || id != nil {
		t.Fatalf("empty cookie got (%+v, %d, %q), want (nil, 0, \"\")", id, status, msg)
	}

	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
	req.Header.Set("Cookie", "lb_session=tok")
	id, status, msg := ports.SessionResolver()(ctx, req)
	if status != 0 || msg != "" || id == nil || id.ProfileID != "prof-1" {
		t.Fatalf("resolve session got (%+v, %d, %q)", id, status, msg)
	}
	if !strings.HasPrefix(sawAuth, "Bearer ") || sawScope != "erp" {
		t.Fatalf("unexpected service auth headers: auth=%q scope=%q", sawAuth, sawScope)
	}

	if err := ports.PublishDomainEvent(ctx, "invoice.paid", "tenant-1", "inv-1", map[string]any{"total": 42}); err != nil {
		t.Fatalf("PublishDomainEvent: %v", err)
	}
	if sawEvent != "invoice.paid" {
		t.Fatalf("published event_type = %q, want invoice.paid", sawEvent)
	}

	suspReq := httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
	suspReq.Header.Set("Cookie", "lb_session=suspended")
	if id, status, msg := ports.SessionResolver()(ctx, suspReq); id != nil || status != http.StatusForbidden || msg != "account suspended" {
		t.Fatalf("suspended session got (%+v, %d, %q), want (nil, 403, account suspended)", id, status, msg)
	}
}
