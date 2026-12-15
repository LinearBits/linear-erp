package http

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
)

func TestAuthMiddleware_ProductVariantFilterRequiresJWT(t *testing.T) {
	jwtMgr := platformauth.NewJWTManager("test-secret", time.Hour)
	authMW := AuthMiddleware(jwtMgr)

	var claims *platformauth.Claims
	handler := authMW(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims = UserFromContext(r.Context())
		w.WriteHeader(http.StatusNoContent)
	}))

	t.Run("missing Authorization is rejected", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/entities/ProductVariant/filter", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 without auth, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("valid Bearer populates claims", func(t *testing.T) {
		token, err := jwtMgr.GenerateTokenFromClaims(platformauth.AccessClaims("user-1", "tenant-1", "user@test.com", "tenant_admin"))
		if err != nil {
			t.Fatalf("generate token: %v", err)
		}
		claims = nil
		req := httptest.NewRequest(http.MethodPost, "/api/v1/entities/ProductVariant/filter", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("expected 204 with valid token, got %d: %s", rec.Code, rec.Body.String())
		}
		if claims == nil || claims.TenantID != "tenant-1" {
			t.Fatalf("expected tenant claims in context, got %#v", claims)
		}
	})
}

func TestAuthMiddleware_AuthMeMissingAuthorization(t *testing.T) {
	jwtMgr := platformauth.NewJWTManager("test-secret", time.Hour)
	authMW := AuthMiddleware(jwtMgr)

	var reached bool
	handler := authMW(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = true
		w.WriteHeader(http.StatusOK)
	}))

	t.Run("GET /auth/me without Authorization returns 401", func(t *testing.T) {
		reached = false
		req := httptest.NewRequest(http.MethodGet, "/auth/me", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 without auth, got %d: %s", rec.Code, rec.Body.String())
		}
		if reached {
			t.Fatal("expected handler not to be reached")
		}
	})

	t.Run("GET /api/v1/auth/me without Authorization returns 401", func(t *testing.T) {
		reached = false
		req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 without auth, got %d: %s", rec.Code, rec.Body.String())
		}
		if reached {
			t.Fatal("expected handler not to be reached")
		}
	})
}

func TestIsAnonymousAuthMeProbe(t *testing.T) {
	tests := []struct {
		method string
		path   string
		want   bool
	}{
		{http.MethodGet, "/auth/me", true},
		{http.MethodGet, "/api/v1/auth/me", true},
		{http.MethodGet, "/api/v1/auth/me/", true},
		{http.MethodPost, "/auth/me", false},
		{http.MethodGet, "/auth/me/extra", false},
		{http.MethodGet, "/api/v1/entities/ProductVariant/filter", false},
	}
	for _, tt := range tests {
		if got := isAnonymousAuthMeProbe(tt.method, tt.path); got != tt.want {
			t.Fatalf("isAnonymousAuthMeProbe(%q, %q) = %v, want %v", tt.method, tt.path, got, tt.want)
		}
	}
}

func TestAuthMiddleware_WhitelistWS(t *testing.T) {
	jwtMgr := platformauth.NewJWTManager("test-secret", time.Hour)
	authMW := AuthMiddleware(jwtMgr)

	var reached bool
	handler := authMW(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = true
		w.WriteHeader(http.StatusNoContent)
	}))

	t.Run("WebSocket path /api/v1/ws bypasses AuthMiddleware", func(t *testing.T) {
		reached = false
		req := httptest.NewRequest(http.MethodGet, "/api/v1/ws", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("expected 204 for whitelisted ws path, got %d: %s", rec.Code, rec.Body.String())
		}
		if !reached {
			t.Fatal("expected handler to be reached")
		}
	})
}

func TestAuthMiddlewareWithSession_RejectsLegacyStandaloneExemptPaths(t *testing.T) {
	jwtMgr := platformauth.NewJWTManager("test-secret", time.Hour)
	resolver := func(*http.Request) (*platformauth.Claims, error) { return nil, nil }
	authMW := AuthMiddlewareWithSession(jwtMgr, resolver)
	handler := authMW(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	for _, path := range []string{
		"/api/v1/functions/requestPasswordReset",
		"/api/v1/functions/resetPasswordWithToken",
		"/api/v1/functions/verifyEmail",
		"/api/v1/functions/resendVerificationEmail",
		"/api/v1/functions/publicRegisterCustomer",
		"/api/v1/functions/acceptInvitation",
	} {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("embedded mode: %s returned %d, want 401", path, rec.Code)
		}
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/functions/validateInvitationToken", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("embedded mode: validateInvitationToken returned %d, want 204", rec.Code)
	}
}

func TestStandaloneKeepsPasswordInvitationAcceptPublic(t *testing.T) {
	if !isAuthExemptPathForMode("/api/v1/functions/acceptInvitation", false) {
		t.Fatal("standalone ERP: acceptInvitation must stay public for emailed invitations")
	}
	if isAuthExemptPathForMode("/api/v1/functions/acceptInvitation", true) {
		t.Fatal("embedded ERP: acceptInvitation must require a LinearBits session")
	}
}

func TestStandaloneKeepsCustomerSignUpPublic(t *testing.T) {
	if !isAuthExemptPathForMode("/api/v1/functions/publicRegisterCustomer", false) {
		t.Fatal("standalone ERP: publicRegisterCustomer must stay public for storefront sign-up")
	}
	if isAuthExemptPathForMode("/api/v1/functions/publicRegisterCustomer", true) {
		t.Fatal("embedded ERP: publicRegisterCustomer must require a LinearBits session")
	}
}
