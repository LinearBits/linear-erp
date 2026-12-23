package apikeyshttp

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/modules/apikeys/service"
	"github.com/LinearBits/linear-erp/internal/modules/apikeys/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Routes handles HTTP requests for company API keys. It depends on the service
// layer for business logic (key generation/hashing, rotation); the handler only
// decodes, enforces scope/RBAC, and responds.
type Routes struct {
	svc  service.Service
	auth plugincaps.AuthorizationPort
	// requestsPerMinute is what the server allows one key, 0 for no limit.
	requestsPerMinute int
}

// NewRoutes creates a new API key HTTP handler over the API keys service.
func NewRoutes(svc service.Service, auth plugincaps.AuthorizationPort) *Routes {
	return &Routes{svc: svc, auth: auth}
}

// WithRequestsPerMinute tells the routes what the server allows one key.
func (h *Routes) WithRequestsPerMinute(limit int) *Routes {
	h.requestsPerMinute = max(limit, 0)
	return h
}

// HandleCreateAPIKey handles POST /api/v1/companies/{companyId}/api-keys.
func (h *Routes) HandleCreateAPIKey(w http.ResponseWriter, r *http.Request) {
	platformhttp.HandleJSON(platformhttp.HandleJSONOptions{
		Resource: "apikey", Action: plugincaps.ActionCreate,
		LogModule: "api_keys", LogAction: "create", Auth: h.auth,
		StrictDecode: true, SuccessStatus: http.StatusCreated,
	}, func(ctx context.Context, req struct {
		Name      string     `json:"name"`
		Scopes    []string   `json:"scopes"`
		ExpiresAt *time.Time `json:"expires_at"`
		// RateLimitPerMin is the key's own budget; left out, the server's.
		RateLimitPerMin *int `json:"rate_limit_per_min"`
	}) (any, error) {
		companyID := chi.URLParam(r, "companyId")
		if companyID == "" {
			return nil, apperr.BadRequest("company_id is required")
		}

		scope := tenant.FromContext(ctx)
		if scope.CompanyID != "" && scope.CompanyID != companyID {
			return nil, apperr.Forbidden("company scope mismatch")
		}
		// Fail closed: a company API key is always tenant-scoped — company_api_keys.tenant_id
		// is NOT NULL and the verify/list tenant filter relies on it. Reject when the tenant
		// cannot be resolved from scope rather than attempting an insert with an empty
		// tenant_id, which otherwise surfaces as an opaque 500.
		if scope.TenantID == "" {
			return nil, apperr.BadRequest("tenant scope is required to create an API key")
		}
		if err := requireTenantWideForUnscopedCompany(scope); err != nil {
			return nil, err
		}
		// A key may not carry more authority than its creator holds.
		if err := h.requireScopesHeldByCaller(ctx, req.Scopes); err != nil {
			return nil, err
		}

		req.Name = strings.TrimSpace(req.Name)
		if req.Name == "" {
			return nil, apperr.BadRequest("name is required")
		}
		if req.ExpiresAt != nil && !req.ExpiresAt.After(time.Now()) {
			return nil, apperr.BadRequest("expires_at must be in the future")
		}
		if err := h.checkKeyBudget(req.RateLimitPerMin); err != nil {
			return nil, err
		}

		key := &types.APIKey{
			CompanyID: companyID,
			TenantID:  scope.TenantID,
			Name:      req.Name,
			Scopes:    req.Scopes,
			ExpiresAt: req.ExpiresAt,
			CreatedBy: scope.UserID,

			RateLimitPerMin: req.RateLimitPerMin,
		}

		rawKey, err := h.svc.Create(ctx, key)
		if err != nil {
			logAPIKeyFailure(ctx, "api_keys.create.failed", "apikeys.HandleCreateAPIKey", "create", err)
			return nil, apperr.Wrap("failed to create API key", err)
		}

		// Return the raw key exactly once.
		type createResponse struct {
			ID        string     `json:"id"`
			Name      string     `json:"name"`
			KeyPrefix string     `json:"key_prefix"`
			Scopes    []string   `json:"scopes"`
			ExpiresAt *time.Time `json:"expires_at,omitempty"`
			Key       string     `json:"key"`

			RateLimitPerMin *int `json:"rate_limit_per_min,omitempty"`
		}
		return createResponse{
			ID:        key.ID,
			Name:      key.Name,
			KeyPrefix: key.KeyPrefix,
			Scopes:    key.Scopes,
			ExpiresAt: key.ExpiresAt,
			Key:       rawKey,

			RateLimitPerMin: key.RateLimitPerMin,
		}, nil
	})(w, r)
}

// HandleListAPIKeys handles GET /api/v1/companies/{companyId}/api-keys.
func (h *Routes) HandleListAPIKeys(w http.ResponseWriter, r *http.Request) {
	platformhttp.HandleJSONNoBody(platformhttp.HandleJSONOptions{
		Resource: "apikey", Action: plugincaps.ActionView,
		LogModule: "api_keys", LogAction: "list", Auth: h.auth,
	}, func(ctx context.Context, req *http.Request) (any, error) {
		companyID := chi.URLParam(req, "companyId")
		if companyID == "" {
			return nil, apperr.BadRequest("company_id is required")
		}
		scope := tenant.FromContext(ctx)
		if scope.CompanyID != "" && scope.CompanyID != companyID {
			return nil, apperr.Forbidden("company scope mismatch")
		}
		if scope.CompanyID == "" && scope.TenantID == "" {
			return nil, apperr.Forbidden("company or tenant scope required")
		}
		if err := requireTenantWideForUnscopedCompany(scope); err != nil {
			return nil, err
		}
		query := req.URL.Query()
		if query.Get("view") == "page" {
			page, _ := strconv.Atoi(query.Get("page"))
			size, _ := strconv.Atoi(query.Get("size"))
			paging := pagination.Resolve(page, size)
			status := query.Get("status")
			if status != "" && status != "active" && status != "expired" {
				return nil, apperr.BadRequest("status must be active or expired")
			}
			search := strings.TrimSpace(query.Get("q"))
			if utf8.RuneCountInString(search) > 128 {
				return nil, apperr.BadRequest("search must be at most 128 characters")
			}
			result, err := h.svc.ListPage(ctx, companyID, types.ListFilter{
				Query: search, Status: status, Size: paging.Size, Offset: paging.Offset,
			})
			if err != nil {
				logAPIKeyFailure(ctx, "api_keys.list.failed", "apikeys.HandleListAPIKeys", "list_page", err)
				return nil, apperr.Wrap("failed to list API keys", err)
			}
			return result, nil
		}
		keys, err := h.svc.ListByCompany(pagination.WithQuery(ctx, query), companyID)
		if err != nil {
			logAPIKeyFailure(ctx, "api_keys.list.failed", "apikeys.HandleListAPIKeys", "list", err)
			return nil, apperr.Wrap("failed to list API keys", err)
		}
		if keys == nil {
			keys = []types.APIKey{}
		}
		return keys, nil
	})(w, r)
}

// HandleDeleteAPIKey handles DELETE /api/v1/companies/{companyId}/api-keys/{keyId}.
func (h *Routes) HandleDeleteAPIKey(w http.ResponseWriter, r *http.Request) {
	platformhttp.HandleJSONNoBody(platformhttp.HandleJSONOptions{
		Resource: "apikey", Action: plugincaps.ActionDelete,
		LogModule: "api_keys", LogAction: "delete", Auth: h.auth,
	}, func(ctx context.Context, req *http.Request) (any, error) {
		companyID := chi.URLParam(req, "companyId")
		keyID := chi.URLParam(req, "keyId")
		if companyID == "" || keyID == "" {
			return nil, apperr.BadRequest("company_id and key_id are required")
		}

		scope := tenant.FromContext(ctx)
		if scope.CompanyID != "" && scope.CompanyID != companyID {
			return nil, apperr.Forbidden("company scope mismatch")
		}
		if scope.CompanyID == "" && scope.TenantID == "" {
			return nil, apperr.Forbidden("company or tenant scope required")
		}
		if err := requireTenantWideForUnscopedCompany(scope); err != nil {
			return nil, err
		}

		if err := h.svc.Delete(ctx, keyID, companyID); err != nil {
			logAPIKeyFailure(ctx, "api_keys.delete.failed", "apikeys.HandleDeleteAPIKey", "delete", err)
			return nil, apperr.Wrap("failed to revoke API key", err)
		}

		return map[string]string{"status": "revoked"}, nil
	})(w, r)
}

// HandleRollAPIKey handles POST /api/v1/companies/{companyId}/api-keys/{keyId}/roll.
func (h *Routes) HandleRollAPIKey(w http.ResponseWriter, r *http.Request) {
	platformhttp.HandleJSONNoBody(platformhttp.HandleJSONOptions{
		Resource: "apikey", Action: plugincaps.ActionCreate,
		LogModule: "api_keys", LogAction: "roll", Auth: h.auth,
	}, func(ctx context.Context, req *http.Request) (any, error) {
		companyID := chi.URLParam(req, "companyId")
		keyID := chi.URLParam(req, "keyId")
		if companyID == "" || keyID == "" {
			return nil, apperr.BadRequest("company_id and key_id are required")
		}

		scope := tenant.FromContext(ctx)
		if scope.CompanyID != "" && scope.CompanyID != companyID {
			return nil, apperr.Forbidden("company scope mismatch")
		}
		if scope.CompanyID == "" && scope.TenantID == "" {
			return nil, apperr.Forbidden("company or tenant scope required")
		}
		if err := requireTenantWideForUnscopedCompany(scope); err != nil {
			return nil, err
		}

		// Rolling hands the caller a working key, so like a new key it may
		// not carry more authority than the caller holds.
		scopes, err := h.svc.Scopes(ctx, keyID, companyID)
		if err != nil {
			logAPIKeyFailure(ctx, "api_keys.roll.failed", "apikeys.HandleRollAPIKey", "read_scopes", err)
			return nil, apperr.Wrap("failed to rotate API key", err)
		}
		if err := h.requireScopesHeldByCaller(ctx, scopes); err != nil {
			return nil, err
		}

		rawKey, err := h.svc.Roll(ctx, keyID, companyID)
		if err != nil {
			logAPIKeyFailure(ctx, "api_keys.roll.failed", "apikeys.HandleRollAPIKey", "roll", err)
			return nil, apperr.Wrap("failed to rotate API key", err)
		}

		// Return the new raw key exactly once.
		keyPrefix := ""
		if len(rawKey) > 11 {
			keyPrefix = rawKey[:11]
		}
		type rollResponse struct {
			ID        string `json:"id"`
			Key       string `json:"key"`
			KeyPrefix string `json:"key_prefix"`
		}
		return rollResponse{
			ID:        keyID,
			Key:       rawKey,
			KeyPrefix: keyPrefix,
		}, nil
	})(w, r)
}

// logAPIKeyFailure records a failed API key operation; a request refused for
// the caller's own reasons (validation, missing key, no permission) is not an
// infrastructure error.
func logAPIKeyFailure(ctx context.Context, event, location, step string, err error) {
	if apperr.HTTPStatus(err) < http.StatusInternalServerError {
		return
	}
	logging.LogInfraFailure(ctx, event, location, step, err)
}

// requireTenantWideForUnscopedCompany: a caller without a company in scope
// may name any company in the URL, so only tenant-level administrators may do
// that; everyone else must act inside their own company scope.
func requireTenantWideForUnscopedCompany(scope tenant.Scope) error {
	if strings.TrimSpace(scope.CompanyID) != "" || scope.IsPlatformSuperUser() {
		return nil
	}
	if tenant.IsTenantAdminRole(scope.Role) {
		return nil
	}
	return apperr.Forbidden("company scope is required to manage API keys")
}
