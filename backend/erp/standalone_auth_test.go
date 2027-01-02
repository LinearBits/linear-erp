package erp

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/LinearBits/linear-bits/shared/serviceauth"

	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
)

func TestStandaloneCoreBrowserSession(t *testing.T) {
	t.Parallel()
	const origin = "https://shop.example.test"
	const loginBody = `{"email":"member@example.test","password":"example"}`
	core := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/core/api/internal/v1/flags":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"flags":{"erp":true}}`)
			return
		case "/core/api/internal/v1/auth/resolve-session":
			var req struct {
				Cookie string `json:"cookie"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Cookie != "session=browser" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"profile_id":"member","email_verified":true}`)
			return
		}
		if r.Method != http.MethodPost || r.URL.RawQuery != "" || r.Header.Get("Origin") != origin {
			t.Error("unexpected method, query, or browser origin")
		}
		for _, name := range []string{"Authorization", serviceauth.ScopeHeader, "X-Forwarded-Host", "X-LinearBits-Edge-Secret"} {
			if r.Header.Get(name) != "" {
				t.Errorf("unexpected header %s on a public request", name)
			}
		}
		w.Header().Set("X-Internal", "ignored")
		switch r.URL.Path {
		case "/core/api/auth/login":
			body, err := io.ReadAll(r.Body)
			if err != nil || string(body) != loginBody || r.Header.Get("Content-Type") != "application/json" {
				t.Error("login payload or media type changed")
			}
			w.Header().Add("Set-Cookie", "session=browser; Path=/; Secure; HttpOnly; SameSite=Lax")
			w.Header().Add("Set-Cookie", "legacy=; Path=/; Max-Age=0")
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"profile_id":"member"}`)
		case "/core/api/auth/logout":
			if r.Header.Get("Cookie") != "session=browser" {
				t.Error("logout missing the browser session")
			}
			w.Header().Add("Set-Cookie", "session=; Path=/; HttpOnly; Max-Age=0")
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected Core path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(core.Close)
	ports, err := NewStandalonePorts(StandalonePortsConfig{
		CorePlatformURL:  core.URL + "/core/",
		ServiceJWTSecret: "0123456789abcdef0123456789abcdef",
		HTTPClient:       core.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/public/auth/login" {
			t.Errorf("unexpected native path %s", r.URL.Path)
		}
		w.WriteHeader(http.StatusAccepted)
	})
	handler := BuildStandaloneHandler(&Runtime{}, app, platformcfg.Config{}, ports)
	login := httptest.NewRequest(http.MethodPost, origin+"/api/auth/login?ignore=yes", strings.NewReader(loginBody))
	login.Header.Set("Origin", origin)
	login.Header.Set("Content-Type", "application/json")
	login.Header.Set("Authorization", "not-forwarded")
	login.Header.Set(serviceauth.ScopeHeader, "forged")
	login.Header.Set("X-Forwarded-Host", "untrusted.example.test")
	login.Header.Set("X-LinearBits-Edge-Secret", "ignored")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, login)
	if rec.Code != http.StatusOK || rec.Body.String() != `{"profile_id":"member"}` ||
		rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("X-Internal") != "" {
		t.Fatalf("unexpected login response, status %d", rec.Code)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 2 || !cookies[0].HttpOnly || !cookies[0].Secure || cookies[0].SameSite != http.SameSiteLaxMode {
		t.Fatal("did not preserve Core cookies")
	}

	me := httptest.NewRequest(http.MethodGet, origin+"/api/auth/me", nil)
	me.AddCookie(cookies[0])
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, me)
	var profile customDomainUserView
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &profile) != nil || profile.ID != "member" {
		t.Fatalf("session lookup did not return the expected profile, status %d", rec.Code)
	}

	logout := httptest.NewRequest(http.MethodPost, origin+"/api/auth/logout", nil)
	logout.AddCookie(cookies[0])
	logout.Header.Set("Origin", origin)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, logout)
	expired := rec.Result().Cookies()
	if rec.Code != http.StatusNoContent || len(expired) != 1 || expired[0].MaxAge >= 0 {
		t.Fatal("Core logout did not clear the session cookie")
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, origin+"/api/v1/public/auth/login", nil))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("native ERP login returned %d", rec.Code)
	}
}

func TestStandaloneCoreAuthOnlyForwardsSessionRoutes(t *testing.T) {
	core := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("unexpected request to Core")
	}))
	defer core.Close()
	handler := forwardCoreAuth(StandalonePortsConfig{CorePlatformURL: core.URL}, "/api/auth/other")
	rec := httptest.NewRecorder()
	handler(rec, httptest.NewRequest(http.MethodPost, "/api/auth/other", nil))
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("unexpected route returned status %d", rec.Code)
	}
}

func TestStandaloneCoreAuthLimits(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name   string
		status int
		body   string
		want   int
	}{
		{"login rejected", http.StatusUnauthorized, "{}", http.StatusUnauthorized},
		{"origin rejected", http.StatusForbidden, "{}", http.StatusForbidden},
		{"rate limited", http.StatusTooManyRequests, "{}", http.StatusTooManyRequests},
		{"redirect refused", http.StatusTemporaryRedirect, "{}", http.StatusBadGateway},
		{"oversize response", http.StatusOK, "{}", http.StatusBadGateway},
		{"oversize request", http.StatusOK, strings.Repeat("x", maxCoreAuthRequest+1), http.StatusRequestEntityTooLarge},
	} {
		t.Run(tt.name, func(t *testing.T) {
			core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/auth/login" || tt.want == http.StatusRequestEntityTooLarge {
					t.Error("unexpected request reached Core")
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				if tt.status == http.StatusTemporaryRedirect {
					w.Header().Set("Location", "/unexpected")
				}
				if tt.status == http.StatusTooManyRequests {
					w.Header().Set("Retry-After", "60")
				}
				w.WriteHeader(tt.status)
				if tt.status == http.StatusOK {
					_, _ = io.WriteString(w, strings.Repeat("x", maxCoreAuthResponse+1))
				}
			}))
			t.Cleanup(core.Close)
			handler := forwardCoreAuth(StandalonePortsConfig{CorePlatformURL: core.URL}, "/api/auth/login")
			rec := httptest.NewRecorder()
			handler(rec, httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(tt.body)))
			if rec.Code != tt.want || rec.Header().Get("Location") != "" {
				t.Fatalf("got %d, want %d without redirect", rec.Code, tt.want)
			}
			if tt.status == http.StatusTooManyRequests && rec.Header().Get("Retry-After") != "60" {
				t.Error("missing rate limit retry delay")
			}
		})
	}
}

func TestStandaloneAuthWithoutCore(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, path string }{
		{"login", "/api/v1/public/auth/login"},
		{"logout", "/api/v1/auth/logout"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			mux := http.NewServeMux()
			app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != tt.path {
					t.Errorf("got path %s, want %s", r.URL.Path, tt.path)
				}
				w.WriteHeader(http.StatusAccepted)
			})
			mountCustomDomainRoutes(mux, nil, app, platformcfg.Config{}, nil)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/auth/"+tt.name, nil))
			if rec.Code != http.StatusAccepted {
				t.Fatalf("native auth returned %d", rec.Code)
			}
		})
	}
}
