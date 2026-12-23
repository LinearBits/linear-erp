package apikeys

import (
	apikeyshttp "github.com/LinearBits/linear-erp/internal/modules/apikeys/handlers/http"
	apikeysrepo "github.com/LinearBits/linear-erp/internal/modules/apikeys/repository"
	"github.com/LinearBits/linear-erp/internal/modules/apikeys/service"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// APIKeysModule implements pluginkit.Module for company API keys.
type APIKeysModule struct {
	deps pluginkit.ServiceDeps
	pluginkit.NoOpMethods
}

// NewModule creates a new API keys module.
func NewModule(deps pluginkit.ServiceDeps) *APIKeysModule {
	// The request-time key verifier is built before modules; it evaluates
	// key creators through the registry's authorization capability.
	if deps.Registry != nil {
		setCreatorAuthorization(pluginkit.AuthorizationFromRegistry(deps.Registry))
	}
	return &APIKeysModule{
		deps: deps,
	}
}

func buildHandler(deps pluginkit.ServiceDeps) *apikeyshttp.Routes {
	repo := apikeysrepo.NewRepository(deps.DB)
	svc := service.NewService(repo)
	auth := pluginkit.AuthorizationFromRegistry(deps.Registry)
	return apikeyshttp.NewRoutes(svc, auth).WithRequestsPerMinute(deps.Config.APIKeyRateLimitPerMin)
}

func init() {
	pluginkit.RegisterModule(apikeysManifest, func(deps pluginkit.ServiceDeps, _ any) pluginkit.Module {
		return NewModule(deps)
	})
}

func (m *APIKeysModule) Name() string { return "apikeys" }

func (m *APIKeysModule) RegisterRoutes(r any) {
	router := pluginkit.MustChiRouter(r, "apikeys")
	h := buildHandler(m.deps)
	router.Post("/companies/{companyId}/api-keys", h.HandleCreateAPIKey)
	router.Get("/companies/{companyId}/api-keys", h.HandleListAPIKeys)
	router.Get("/companies/{companyId}/api-keys/scopes", h.HandleListScopes)
	router.Delete("/companies/{companyId}/api-keys/{keyId}", h.HandleDeleteAPIKey)
	router.Post("/companies/{companyId}/api-keys/{keyId}/roll", h.HandleRollAPIKey)
}
