package app

import (
	"context"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// tenantToggleAllowAll is the allow-list entry that lets tenant administrators
// enable every optional module (the full-ERP edition).
const tenantToggleAllowAll = "*"

// errModuleNotInEdition is what a tenant administrator gets for a module the
// deployment does not offer to tenants.
const errModuleNotInEdition = "This app isn't included in your plan."

// withTenantToggleAllowList sets the optional plugin IDs a tenant administrator
// may enable (TENANT_TOGGLEABLE_PLUGINS). Empty means none: the shop edition,
// where phase-2 modules stay off. "*" allows every optional plugin. Platform
// administrators are never limited by the list.
func (h *pluginsHandler) withTenantToggleAllowList(ids []string) *pluginsHandler {
	allow := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if id = strings.ToLower(strings.TrimSpace(id)); id != "" {
			allow[id] = struct{}{}
		}
	}
	h.tenantToggleAllow = allow
	return h
}

// tenantMayEnable reports whether a tenant administrator may enable the plugin.
// An optional app the shop ships switched on (payroll) is always in the edition.
func (h *pluginsHandler) tenantMayEnable(pluginID string) bool {
	if pluginkit.IsShopDefaultOn(pluginkit.Manifest{ID: strings.ToLower(pluginID)}) {
		return true
	}
	if _, all := h.tenantToggleAllow[tenantToggleAllowAll]; all {
		return true
	}
	_, ok := h.tenantToggleAllow[strings.ToLower(pluginID)]
	return ok
}

// checkToggleFixed rejects a plugin the shop shell fixes: essential apps are
// always on, providers are built-in services. Neither ever toggles, for any
// caller. It is called only after pluginkit.CanToggleShopModule refuses.
func checkToggleFixed(m pluginkit.Manifest) error {
	switch pluginkit.ShopRole(m) {
	case pluginkit.ShopRoleEssential:
		return apperr.Forbidden("This app is part of the shop and is always on.")
	case pluginkit.ShopRoleProvider:
		return apperr.Forbidden("This is a built-in service and is always on.")
	}
	return apperr.Forbidden("This app can't be turned on or off.")
}

// checkEnableAllowed applies the edition policy to the state a toggle is about
// to write, for the tenant-wide and the company-scoped path alike. A tenant
// administrator may turn an optional module on only when it is allow-listed;
// turning one off is always permitted, so a tenant that already has a module on
// can remove it. A bare flip is judged by the state it would write. Platform
// administrators are exempt from the allow-list. Essential and provider modules
// never reach this check (see checkToggleFixed).
func (h *pluginsHandler) checkEnableAllowed(ctx context.Context, m pluginkit.Manifest, enabling bool) error {
	if !enabling || tenant.FromContext(ctx).IsSuperAdmin() {
		return nil
	}
	if !h.tenantMayEnable(m.ID) {
		return apperr.Forbidden(errModuleNotInEdition)
	}
	return nil
}
