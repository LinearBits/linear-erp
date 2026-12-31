package erp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-bits/shared/erpcontract"
	erphttpport "github.com/LinearBits/linear-bits/shared/erpcontract/httpport"
	sharedlogging "github.com/LinearBits/linear-bits/shared/logging"
	"github.com/LinearBits/linear-bits/shared/serviceauth"

	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
)

func testCoreFederationServer(t *testing.T, flags map[string]bool) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/internal/v1/flags":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"flags":      flags,
				"fetched_at": time.Now().UTC(),
			})
		case "/api/internal/v1/auth/resolve-session":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"profile_id":     "prof-1",
				"email":          "ada@example.com",
				"display_name":   "Ada",
				"email_verified": true,
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

func TestStandaloneMuxServiceAuthAndCustomDomain(t *testing.T) {
	const secret = "0123456789abcdef0123456789abcdef"
	coreSrv := testCoreFederationServer(t, map[string]bool{"erp": true, "erp_self_serve_workspaces": true})
	defer coreSrv.Close()

	ports, err := NewStandalonePorts(StandalonePortsConfig{
		CorePlatformURL:  coreSrv.URL,
		ServiceJWTSecret: secret,
		HTTPClient:       coreSrv.Client(),
	})
	if err != nil {
		t.Fatalf("NewStandalonePorts: %v", err)
	}
	if _, err := ports.Flags.Refresh(t.Context()); err != nil {
		t.Fatalf("flags refresh: %v", err)
	}

	appStub := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := BuildStandaloneHandler(&Runtime{appBaseDomain: "linearbits.com"}, appStub, platformcfg.Config{AppName: "Shop Ops"}, ports)

	// Unauthenticated internal call is rejected.
	unauthReq := httptest.NewRequest(http.MethodPost, "/api/internal/v1/mcp/discover", bytes.NewReader([]byte(`{"profile_id":"p1","verified_email":"a@b.c"}`)))
	unauthRec := httptest.NewRecorder()
	handler.ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated internal request got %d, want 401", unauthRec.Code)
	}

	// Wrong issuer is rejected.
	badSigner, err := serviceauth.NewSigner(secret, "linear-jobs", time.Minute)
	if err != nil {
		t.Fatalf("badSigner: %v", err)
	}
	badTok, _ := badSigner.Sign(serviceauth.IdentityClaims{Audience: "linear-erp", Scope: sharedlogging.ScopeERP})
	badReq := httptest.NewRequest(http.MethodPost, "/api/internal/v1/mcp/discover", bytes.NewReader([]byte(`{"profile_id":"p1","verified_email":"a@b.c"}`)))
	badReq.Header.Set("Authorization", "Bearer "+badTok)
	badRec := httptest.NewRecorder()
	handler.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong issuer request got %d, want 401", badRec.Code)
	}

	// Valid linear-core service token succeeds for MCP discovery and webhook intake.
	coreSigner, err := serviceauth.NewSigner(secret, "linear-core", time.Minute)
	if err != nil {
		t.Fatalf("coreSigner: %v", err)
	}
	erpTok, _ := coreSigner.Sign(serviceauth.IdentityClaims{Audience: "linear-erp", Scope: sharedlogging.ScopeERP})
	discReq := httptest.NewRequest(http.MethodPost, "/api/internal/v1/mcp/discover", bytes.NewReader([]byte(`{"profile_id":"p1","verified_email":"a@b.c"}`)))
	discReq.Header.Set("Authorization", "Bearer "+erpTok)
	discRec := httptest.NewRecorder()
	handler.ServeHTTP(discRec, discReq)
	if discRec.Code != http.StatusOK {
		t.Fatalf("mcp discover status = %d body=%s", discRec.Code, discRec.Body.String())
	}
	var contrib erphttpport.MCPContribution
	if err := json.Unmarshal(discRec.Body.Bytes(), &contrib); err != nil || len(contrib.Tools) != 2 {
		t.Fatalf("unexpected mcp contribution: %+v err=%v", contrib, err)
	}

	platTok, _ := coreSigner.Sign(serviceauth.IdentityClaims{Audience: "linear-erp", Scope: sharedlogging.ScopePlatform})
	whReq := httptest.NewRequest(http.MethodPost, "/api/internal/v1/events/webhook", bytes.NewReader([]byte(`{"id":9,"topic":"course.started","profile_id":"p1"}`)))
	whReq.Header.Set("Authorization", "Bearer "+platTok)
	whReq.Header.Set("X-Event-ID", "9")
	whReq.Header.Set("X-Event-Topic", "course.started")
	whRec := httptest.NewRecorder()
	handler.ServeHTTP(whRec, whReq)
	if whRec.Code != http.StatusNoContent {
		t.Fatalf("webhook status = %d body=%s", whRec.Code, whRec.Body.String())
	}

	// Custom-domain site config returns ETag and respects If-None-Match.
	siteRec := httptest.NewRecorder()
	handler.ServeHTTP(siteRec, httptest.NewRequest(http.MethodGet, "/api/config/site", nil))
	if siteRec.Code != http.StatusOK {
		t.Fatalf("site config status = %d", siteRec.Code)
	}
	etag := siteRec.Header().Get("ETag")
	if etag == "" {
		t.Fatal("missing ETag header on /api/config/site")
	}
	cachedReq := httptest.NewRequest(http.MethodGet, "/api/config/site", nil)
	cachedReq.Header.Set("If-None-Match", etag)
	cachedRec := httptest.NewRecorder()
	handler.ServeHTTP(cachedRec, cachedReq)
	if cachedRec.Code != http.StatusNotModified {
		t.Fatalf("site config cached status = %d, want 304", cachedRec.Code)
	}

	// /api/auth/me returns 204 without cookie and 200 with Core session cookie.
	anonRec := httptest.NewRecorder()
	handler.ServeHTTP(anonRec, httptest.NewRequest(http.MethodGet, "/api/auth/me", nil))
	if anonRec.Code != http.StatusNoContent {
		t.Fatalf("anon /api/auth/me status = %d, want 204", anonRec.Code)
	}
	meReq := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	meReq.Header.Set("Cookie", "lb_session=tok")
	meRec := httptest.NewRecorder()
	handler.ServeHTTP(meRec, meReq)
	if meRec.Code != http.StatusOK {
		t.Fatalf("authed /api/auth/me status = %d body=%s", meRec.Code, meRec.Body.String())
	}
}

func TestStandaloneFlagGateDisablesERPAndBridgeRoutes(t *testing.T) {
	const secret = "0123456789abcdef0123456789abcdef"
	coreSrv := testCoreFederationServer(t, map[string]bool{"erp": false, "erp_self_serve_workspaces": false})
	defer coreSrv.Close()

	ports, err := NewStandalonePorts(StandalonePortsConfig{
		CorePlatformURL:  coreSrv.URL,
		ServiceJWTSecret: secret,
		HTTPClient:       coreSrv.Client(),
	})
	if err != nil {
		t.Fatalf("NewStandalonePorts: %v", err)
	}
	if _, err := ports.Flags.Refresh(t.Context()); err != nil {
		t.Fatalf("flags refresh: %v", err)
	}

	appStub := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := BuildStandaloneHandler(&Runtime{}, appStub, platformcfg.Config{}, ports)

	for _, path := range []string{"/api/v1/entities/Customer", "/api/erp/workspaces"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") != "60" {
			t.Fatalf("%s with erp=false got (%d, Retry-After=%q), want (503, 60)", path, rec.Code, rec.Header().Get("Retry-After"))
		}
	}
	for _, openPath := range []string{"/healthz", "/readyz", "/api/erp/status"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, openPath, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s expected 200 even with erp=false, got %d", openPath, rec.Code)
		}
	}
}

func TestRevenueWorkerClaimAndAckRoundTrip(t *testing.T) {
	const secret = "0123456789abcdef0123456789abcdef"
	var ackedCount int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/internal/v1/billing/revenue-postings/claim":
			_ = json.NewEncoder(w).Encode(erphttpport.RevenuePostingBatch{
				LeaseToken: "lease-1",
				Jobs: []erphttpport.RevenuePostingJob{
					{
						ID: "job-1",
						Event: erpcontract.PlatformRevenueEvent{
							Kind:           erpcontract.PlatformRevenueCharge,
							StripeObjectID: "ch_1",
							AmountMinor:    2900,
							Currency:       "USD",
						},
					},
				},
			})
		case "/api/internal/v1/billing/revenue-postings/ack":
			var req struct {
				Results []erphttpport.RevenuePostingAck `json:"results"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			ackedCount = len(req.Results)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	ports, err := NewStandalonePorts(StandalonePortsConfig{
		CorePlatformURL:  srv.URL,
		ServiceJWTSecret: secret,
		HTTPClient:       srv.Client(),
	})
	if err != nil {
		t.Fatalf("NewStandalonePorts: %v", err)
	}
	if err := pollAndBookRevenueBatch(context.Background(), &Runtime{}, ports.Client, "test-worker", 10); err != nil {
		t.Fatalf("pollAndBookRevenueBatch: %v", err)
	}
	if ackedCount != 1 {
		t.Fatalf("ackedCount = %d, want 1", ackedCount)
	}
}

func TestStandaloneSPADistDirServesERPClientRoutes(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<!doctype html><html><body>ERP SPA</body></html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SPA_DIST_DIR", dir)

	r := chi.NewRouter()
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := BuildStandaloneHandler(&Runtime{appBaseDomain: "linearbits.com"}, r, platformcfg.Config{AppName: "Shop Ops"}, nil)

	req := httptest.NewRequest(http.MethodGet, "/erp/workspace", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "ERP SPA") {
		t.Fatalf("/erp/workspace status=%d body=%q", rec.Code, rec.Body.String())
	}

	reqAPI := httptest.NewRequest(http.MethodGet, "/api/v1/unknown", nil)
	recAPI := httptest.NewRecorder()
	handler.ServeHTTP(recAPI, reqAPI)
	if recAPI.Code != http.StatusNotFound {
		t.Fatalf("/api/v1/unknown status=%d, want 404", recAPI.Code)
	}
}
