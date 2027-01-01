package app

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entitlements"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// pluginsHandler serves the installed-plugin catalogue so the frontend can
// discover which plugins exist, what they contribute, and whether each is
// enabled for the current tenant.
type pluginsHandler struct {
	host         *pluginkit.Host
	enabled      pluginkit.EnablementReader
	pool         db.Pool
	otherServers pluginkit.InvalidationPublisher
	eventBus     *events.Bus
	outbox       events.OutboxWriter
	modules      []Module
	authz        plugincaps.AuthorizationPort
	// lifecycleHooked records that plugin enable/disable subscribers are registered.
	lifecycleHooked bool
	// tenantToggleAllow lists the optional plugin IDs a tenant administrator
	// may enable; see withTenantToggleAllowList.
	tenantToggleAllow map[string]struct{}
}

func newPluginsHandler(host *pluginkit.Host, enabled pluginkit.EnablementReader, pool db.Pool, otherServers pluginkit.InvalidationPublisher, authz plugincaps.AuthorizationPort) *pluginsHandler {
	return &pluginsHandler{host: host, enabled: enabled, pool: pool, otherServers: otherServers, authz: authz}
}

// withModules provides the wired modules so the toggle handler can invoke
// optional PluginLifecycle hooks (OnInstall/OnUninstall).
func (h *pluginsHandler) withModules(modules []Module) *pluginsHandler {
	h.modules = modules
	return h
}

func (h *pluginsHandler) withEventBus(bus *events.Bus) *pluginsHandler {
	h.eventBus = bus
	h.registerLifecycleSubscriber()
	return h
}

func (h *pluginsHandler) withOutbox(outbox events.OutboxWriter) *pluginsHandler {
	h.outbox = outbox
	return h
}

func (h *pluginsHandler) registerLifecycleSubscriber() {
	if h == nil || h.eventBus == nil || h.lifecycleHooked {
		return
	}
	h.lifecycleHooked = true
	h.eventBus.Subscribe(events.PluginEnabled, "plugin.lifecycle", h.onPluginLifecycle)
	h.eventBus.Subscribe(events.PluginDisabled, "plugin.lifecycle", h.onPluginLifecycle)
}

// pluginCatalogueEntry is a manifest annotated with this tenant's enablement.
type pluginCatalogueEntry struct {
	pluginkit.Manifest
	Enabled  bool   `json:"enabled"`
	ShopRole string `json:"shopRole"`
	// CanEnable is whether this caller may turn the module on (the edition
	// allow-list; platform administrators always may). Turning one off is
	// always allowed.
	CanEnable bool `json:"can_enable"`
}

func (h *pluginsHandler) handleList(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.host == nil {
		platformhttp.RespondError(w, r, apperr.ServiceUnavailable("plugin service is not fully wired"))
		return
	}
	ctx := r.Context()
	if err := h.authz.CheckPermission(ctx, "plugins", plugincaps.ActionView); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	scope := tenant.FromContext(ctx)
	tenantID := scope.TenantID
	unrestricted := scope.IsSuperAdmin() || scope.PlatformOwner || tenant.IsSystemTenant(tenantID)

	planModules := map[string]struct{}{}
	if h.pool != nil && !unrestricted {
		var err error
		if planModules, err = entitlements.PlanModules(ctx, h.pool, tenantID); err != nil {
			platformhttp.RespondError(w, r, err)
			return
		}
	}

	mans := h.host.Manifests()
	surface := r.URL.Query().Get("surface")
	mans = pluginkit.FilterManifestsBySurface(mans, surface)
	entries := make([]pluginCatalogueEntry, 0, len(mans))
	for _, m := range mans {
		on, err := h.host.IsModuleEnabled(ctx, h.enabled, tenantID, m.ID)
		if err != nil {
			platformhttp.RespondError(w, r, err)
			return
		}
		// Surface the effective default so the catalogue matches Host.IsEnabled
		// (promoted/scaffold/planned stay opt-in even if Spec still sets true).
		m.EnabledByDefault = pluginkit.ShopModuleEnabledByDefault(m)
		m.Core = pluginkit.IsEssentialShopModule(m)
		_, inPlan := planModules[pluginkit.ModuleCodeFor(m.ID)]
		entries = append(entries, pluginCatalogueEntry{
			Manifest:  m,
			Enabled:   on,
			ShopRole:  pluginkit.ShopRole(m),
			CanEnable: unrestricted || inPlan || h.tenantMayEnable(m.ID),
		})
	}

	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{
		"plugins": entries,
		"order":   pluginkit.FilterOrderBySurface(h.host.Order(), surface),
	})
}

func prospectivePredicate(host *pluginkit.Host, stored map[string]bool, overrideID string, overrideState bool) func(pluginID string) bool {
	return func(pluginID string) bool {
		if pluginID == overrideID {
			return overrideState
		}
		m, ok := host.Get(pluginID)
		if !ok {
			return false
		}
		if IsEssentialOrProvider(m) {
			return true
		}
		// An empty stored map means "no explicit configuration": fall back to
		// the shop effective default, matching Host.IsModuleEnabled.
		if len(stored) > 0 {
			if v, present := stored[pluginID]; present {
				return v
			}
		}
		return pluginkit.ShopModuleEnabledByDefault(m)
	}
}

func IsEssentialOrProvider(m pluginkit.Manifest) bool {
	return pluginkit.IsEssentialShopModule(m) || pluginkit.IsShopProvider(m)
}

// Mount registers the catalogue routes under the parent group.
// Toggle uses /toggle/{id} (not /{id}/toggle) so it does not collide with
// feature plugin REST mounts at /plugins/{id}/*.
func (h *pluginsHandler) Mount(r chi.Router) {
	r.Get("/", h.handleList)
	r.Post("/toggle/{id}", h.handleToggle)
	r.Get("/packs", h.handleListPacks)
	r.Post("/packs/{id}/apply", h.handleApplyPack)
}
