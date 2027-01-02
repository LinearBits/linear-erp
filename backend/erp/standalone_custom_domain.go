package erp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-bits/shared/httputil"

	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const maxExtStorageBytes = 64 << 10

// BuildStandaloneHandler wraps ERP's core chi Router with standalone internal,
// /api/erp/* bridge, custom-domain config, extension-storage, and auth routes.
func BuildStandaloneHandler(rt *Runtime, appRouter http.Handler, cfg platformcfg.Config, ports *StandalonePorts) http.Handler {
	mux := http.NewServeMux()
	mountStandaloneInternalAPI(mux, rt, ports)
	mountStandaloneBridgeRoutes(mux, rt, ports)
	mountCustomDomainRoutes(mux, rt, appRouter, cfg, ports)

	spa := httputil.NewSPAHandler(
		strings.TrimSpace(os.Getenv("SPA_DIST_DIR")),
		"/api/", "/internal/", "/healthz", "/readyz", "/health", "/version", "/workerz", "/metrics", "/openapi.json", "/docs",
	)

	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if !isPublicHealthPath(p) && ports != nil && !ports.FeatureEnabled(r.Context(), "erp") {
			writeStandaloneERPDisabled(w)
			return
		}
		if appRouter != nil {
			if spa != nil && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
				if routes, ok := appRouter.(chi.Routes); ok && !routes.Match(chi.NewRouteContext(), r.Method, p) {
					spa.ServeHTTP(w, r)
					return
				}
			}
			appRouter.ServeHTTP(w, r)
			return
		}
		if spa != nil {
			spa.ServeHTTP(w, r)
			return
		}
		http.NotFound(w, r)
	}))
	return mux
}

func isPublicHealthPath(path string) bool {
	switch path {
	case "/healthz", "/readyz", "/health", "/api/health", "/version":
		return true
	default:
		return false
	}
}

func mountCustomDomainRoutes(mux *http.ServeMux, rt *Runtime, appRouter http.Handler, cfg platformcfg.Config, ports *StandalonePorts) {
	mux.HandleFunc("GET /api/config/site", handleCustomDomainSiteConfig(cfg, ports))
	mux.HandleFunc("GET /api/extension-storage/{extension}/{key}", handleExtStorageGet(rt, ports))
	mux.HandleFunc("PUT /api/extension-storage/{extension}/{key}", handleExtStoragePut(rt, ports))
	mux.HandleFunc("DELETE /api/extension-storage/{extension}/{key}", handleExtStorageDelete(rt, ports))
	mux.HandleFunc("GET /api/auth/me", handleCustomDomainMe(rt, ports))
	if ports != nil && ports.Client != nil {
		// The workspace bridge resolves a Core session cookie, not the native ERP access token.
		mux.HandleFunc("POST /api/auth/login", forwardCoreAuth(ports.cfg, "/api/auth/login"))
		mux.HandleFunc("POST /api/auth/logout", forwardCoreAuth(ports.cfg, "/api/auth/logout"))
	} else {
		mux.HandleFunc("POST /api/auth/login", forwardAuthPath(appRouter, "/api/v1/public/auth/login"))
		mux.HandleFunc("POST /api/auth/logout", forwardAuthPath(appRouter, "/api/v1/auth/logout"))
	}
	mux.HandleFunc("POST /api/auth/exchange", handleCustomDomainExchange(rt, ports))
}

func handleCustomDomainSiteConfig(cfg platformcfg.Config, ports *StandalonePorts) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		siteName := strings.TrimSpace(cfg.AppName)
		if siteName == "" || siteName == "linear-erp-backend" {
			siteName = "Linear ERP"
		}
		flags := map[string]bool{"erp": true, "erp_self_serve_workspaces": false}
		if ports != nil {
			flags = ports.PublicFeatureFlags(r.Context())
		}
		raw, err := json.Marshal(struct {
			SiteName        string          `json:"siteName"`
			FeatureFlags    map[string]bool `json:"featureFlags"`
			ERPCustomDomain bool            `json:"erpCustomDomain"`
		}{
			SiteName:        siteName,
			FeatureFlags:    flags,
			ERPCustomDomain: true,
		})
		if err != nil {
			httputil.LogAndWriteErrForRequest(w, r, err, http.StatusInternalServerError, "site config failed")
			return
		}
		sum := sha256.Sum256(raw)
		etag := `"erp-site-` + hex.EncodeToString(sum[:10]) + `"`
		w.Header().Set("Cache-Control", "no-cache, must-revalidate")
		w.Header().Set("ETag", etag)
		if strings.TrimSpace(r.Header.Get("If-None-Match")) == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(append(raw, '\n'))
	}
}

func resolveCustomDomainAccountID(ctx context.Context, r *http.Request, rt *Runtime, ports *StandalonePorts) (string, *customDomainUserView) {
	if ports != nil {
		if id, status, _ := ports.SessionResolver()(ctx, r); status == 0 && id != nil && !id.IsAnonymous {
			return id.ProfileID, &customDomainUserView{
				ID:            id.ProfileID,
				DisplayName:   id.DisplayName,
				Email:         id.Email,
				IsAdmin:       id.IsPlatformOwner || id.CanViewERPPlatform,
				AdminRole:     boolToAdminRole(id.IsPlatformOwner),
				EmailVerified: id.EmailVerified,
				IsAnonymous:   false,
			}
		}
	}
	if rt != nil && rt.app != nil && rt.app.JWTManager() != nil {
		tok := bearerTokenFromRequest(r)
		if tok != "" {
			if cl, err := rt.app.JWTManager().ValidateToken(ctx, tok); err == nil && cl != nil && cl.UserID != "" {
				return cl.UserID, &customDomainUserView{
					ID:          cl.UserID,
					DisplayName: cl.Email,
					Email:       cl.Email,
					IsAdmin:     cl.Role == "tenant_admin" || cl.Role == "platform_admin",
					AdminRole:   cl.Role,
					IsAnonymous: false,
				}
			}
		}
	}
	return "", nil
}

type customDomainUserView struct {
	ID            string `json:"id"`
	DisplayName   string `json:"display_name"`
	Email         string `json:"email,omitempty"`
	IsAdmin       bool   `json:"is_admin"`
	AdminRole     string `json:"admin_role,omitempty"`
	EmailVerified bool   `json:"email_verified"`
	IsAnonymous   bool   `json:"is_anonymous"`
}

func boolToAdminRole(owner bool) string {
	if owner {
		return "owner"
	}
	return ""
}

func bearerTokenFromRequest(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if tok, ok := strings.CutPrefix(auth, "Bearer "); ok {
		return strings.TrimSpace(tok)
	}
	return ""
}

func handleCustomDomainMe(rt *Runtime, ports *StandalonePorts) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, view := resolveCustomDomainAccountID(r.Context(), r, rt, ports)
		if view == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		httputil.WriteJSON(w, http.StatusOK, view)
	}
}

func handleCustomDomainExchange(rt *Runtime, ports *StandalonePorts) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, view := resolveCustomDomainAccountID(r.Context(), r, rt, ports)
		if view == nil {
			httputil.WriteErrForRequest(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		httputil.WriteJSON(w, http.StatusOK, view)
	}
}

func forwardAuthPath(appRouter http.Handler, targetPath string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if appRouter == nil {
			httputil.WriteErrForRequest(w, r, http.StatusServiceUnavailable, "unavailable", "auth router unavailable")
			return
		}
		cloned := r.Clone(r.Context())
		cloned.URL.Path = targetPath
		cloned.URL.RawPath = targetPath
		appRouter.ServeHTTP(w, cloned)
	}
}

func sanitizeExtStoragePart(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 128 || trimmed == "." || trimmed == ".." {
		return "", false
	}
	for _, r := range trimmed {
		if !((r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == ':' || r == '-') {
			return "", false
		}
	}
	return trimmed, true
}

func handleExtStorageGet(rt *Runtime, ports *StandalonePorts) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		accountID, _ := resolveCustomDomainAccountID(r.Context(), r, rt, ports)
		if accountID == "" {
			httputil.WriteErrForRequest(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
			return
		}
		ext, ok1 := sanitizeExtStoragePart(r.PathValue("extension"))
		key, ok2 := sanitizeExtStoragePart(r.PathValue("key"))
		if !ok1 || !ok2 {
			httputil.WriteErrForRequest(w, r, http.StatusBadRequest, "invalid_key", "invalid extension or storage key")
			return
		}
		optional := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("optional")), "true")
		if rt == nil || rt.app == nil || rt.app.DBPool() == nil {
			httputil.WriteErrForRequest(w, r, http.StatusServiceUnavailable, "unavailable", "storage unavailable")
			return
		}
		var raw json.RawMessage
		err := rt.app.DBPool().QueryRow(
			tenant.BypassContext(r.Context()),
			`SELECT value FROM extension_storage WHERE account_id = $1 AND extension_id = $2 AND storage_key = $3`,
			accountID, ext, key,
		).Scan(&raw)
		if errors.Is(err, pgx.ErrNoRows) {
			if optional {
				w.Header().Set("Cache-Control", "no-store")
				httputil.WriteJSON(w, http.StatusOK, map[string]any{"value": nil})
				return
			}
			httputil.WriteErrForRequest(w, r, http.StatusNotFound, "not_found", "storage entry not found")
			return
		}
		if err != nil {
			httputil.LogAndWriteErrForRequest(w, r, err, http.StatusInternalServerError, "storage read failed")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		httputil.WriteJSON(w, http.StatusOK, map[string]any{"value": raw})
	}
}

func handleExtStoragePut(rt *Runtime, ports *StandalonePorts) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		accountID, _ := resolveCustomDomainAccountID(r.Context(), r, rt, ports)
		if accountID == "" {
			httputil.WriteErrForRequest(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
			return
		}
		ext, ok1 := sanitizeExtStoragePart(r.PathValue("extension"))
		key, ok2 := sanitizeExtStoragePart(r.PathValue("key"))
		if !ok1 || !ok2 {
			httputil.WriteErrForRequest(w, r, http.StatusBadRequest, "invalid_key", "invalid extension or storage key")
			return
		}
		var body struct {
			Value json.RawMessage `json:"value"`
		}
		if !decodeInternalJSON(w, r, maxExtStorageBytes, &body) {
			return
		}
		if len(body.Value) == 0 {
			body.Value = json.RawMessage("null")
		}
		if rt == nil || rt.app == nil || rt.app.DBPool() == nil {
			httputil.WriteErrForRequest(w, r, http.StatusServiceUnavailable, "unavailable", "storage unavailable")
			return
		}
		_, err := rt.app.DBPool().Exec(
			tenant.BypassContext(r.Context()),
			`INSERT INTO extension_storage (account_id, extension_id, storage_key, value, updated_at)
			 VALUES ($1, $2, $3, $4::jsonb, now())
			 ON CONFLICT (account_id, extension_id, storage_key)
			 DO UPDATE SET value = EXCLUDED.value, updated_at = now()`,
			accountID, ext, key, string(body.Value),
		)
		if err != nil {
			httputil.LogAndWriteErrForRequest(w, r, err, http.StatusInternalServerError, "storage write failed")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleExtStorageDelete(rt *Runtime, ports *StandalonePorts) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		accountID, _ := resolveCustomDomainAccountID(r.Context(), r, rt, ports)
		if accountID == "" {
			httputil.WriteErrForRequest(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
			return
		}
		ext, ok1 := sanitizeExtStoragePart(r.PathValue("extension"))
		key, ok2 := sanitizeExtStoragePart(r.PathValue("key"))
		if !ok1 || !ok2 {
			httputil.WriteErrForRequest(w, r, http.StatusBadRequest, "invalid_key", "invalid extension or storage key")
			return
		}
		if rt == nil || rt.app == nil || rt.app.DBPool() == nil {
			httputil.WriteErrForRequest(w, r, http.StatusServiceUnavailable, "unavailable", "storage unavailable")
			return
		}
		if _, err := rt.app.DBPool().Exec(
			tenant.BypassContext(r.Context()),
			`DELETE FROM extension_storage WHERE account_id = $1 AND extension_id = $2 AND storage_key = $3`,
			accountID, ext, key,
		); err != nil {
			httputil.LogAndWriteErrForRequest(w, r, err, http.StatusInternalServerError, "storage delete failed")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
