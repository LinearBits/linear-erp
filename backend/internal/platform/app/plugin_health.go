package app

import (
	"net/http"
	"sort"
	"time"

	"github.com/go-chi/chi/v5"

	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// PluginHealthResponse is the JSON body returned by GET /pluginz.
type PluginHealthResponse struct {
	GeneratedAt  time.Time                `json:"generated_at"`
	TotalPlugins int                      `json:"total_plugins"`
	Plugins      []PluginHealthEntry      `json:"plugins"`
	Capabilities []pluginkit.ProviderInfo `json:"capabilities"`
}

// PluginHealthEntry describes a single plugin's health.
type PluginHealthEntry struct {
	ID               string   `json:"id"`
	Core             bool     `json:"core"`
	EnabledByDefault bool     `json:"enabled_by_default"`
	Provides         []string `json:"provides"`
	Requires         []string `json:"requires"`
	Order            int      `json:"boot_order"`
}

// RegisterPluginHealthEndpoint mounts GET /pluginz on router.
// The endpoint is internal/admin only — callers should protect it with
// auth middleware before mounting.
func RegisterPluginHealthEndpoint(
	router chi.Router,
	host *pluginkit.Host,
	reg pluginkit.ServiceRegistry,
) {
	router.Get("/pluginz", pluginHealthHandler(host, reg))
}

func pluginHealthHandler(
	host *pluginkit.Host,
	reg pluginkit.ServiceRegistry,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		resp := PluginHealthResponse{
			GeneratedAt: time.Now().UTC(),
		}

		// Plugin manifest data.
		if host != nil {
			order := host.Order()
			orderIdx := make(map[string]int, len(order))
			for i, id := range order {
				orderIdx[id] = i
			}

			manifests := host.Manifests()
			resp.TotalPlugins = len(manifests)
			for _, m := range manifests {
				provides := make([]string, len(m.Provides))
				for i, p := range m.Provides {
					provides[i] = string(p)
				}
				requires := make([]string, len(m.Requires))
				for i, p := range m.Requires {
					requires[i] = string(p)
				}
				sort.Strings(provides)
				sort.Strings(requires)
				resp.Plugins = append(resp.Plugins, PluginHealthEntry{
					ID:               m.ID,
					Core:             m.Core,
					EnabledByDefault: pluginkit.EffectiveEnabledByDefault(m),
					Provides:         provides,
					Requires:         requires,
					Order:            orderIdx[m.ID],
				})
			}
			sort.Slice(resp.Plugins, func(i, j int) bool {
				return resp.Plugins[i].Order < resp.Plugins[j].Order
			})
		}

		// Service registry capability data.
		if reg != nil {
			resp.Capabilities = reg.ListProviders()
		}

		platformhttp.RespondJSON(w, http.StatusOK, resp)
	}
}
