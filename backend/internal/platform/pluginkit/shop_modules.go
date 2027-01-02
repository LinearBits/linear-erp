package pluginkit

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	ShopRoleEssential = "essential"
	ShopRoleProvider  = "provider"
	ShopRoleOptional  = "optional"
)

// Apps required to sell in a shop. Always on, and not toggleable. Finance and
// tax are here, not among the providers, because the owner sets them up
// (posting accounts, tax zone) before sales are taxed and booked, so they
// must be reachable from the shop's sidebar. Purchasing and receiving are the
// buy side: purchase orders and the receipts that put stock on the shelf.
// Workflow is the automation the shop runs (canvas, executions); it stays on
// the rail and cannot be turned off. HR holds Users, Roles, Sessions and the
// workspace security pages, without which nobody can be let in.
var shopEssentialIDs = map[string]struct{}{
	"pos": {}, "inventory": {}, "sales": {}, "customers": {}, "returns": {},
	"finance": {}, "tax": {}, "purchasing": {}, "receiving": {}, "workflow": {},
	"reports": {}, "hr": {},
}

// Checkout and shell runtime. Always on, hidden from both sidebars.
var shopProviderIDs = map[string]struct{}{
	"auth": {}, "catalog": {},
	"billing": {}, "pos_session": {}, "vendors": {}, "invitations": {},
	"dashboard": {}, "coderevision": {},
}

// ShopRole classifies a plugin for the shop shell.
// Essential apps stay on the left rail. Providers stay enabled for checkout
// without appearing as apps. All other apps start on and can be switched off.
func ShopRole(m Manifest) string {
	if m.ID == "" {
		return ShopRoleOptional
	}
	if _, ok := shopEssentialIDs[m.ID]; ok {
		return ShopRoleEssential
	}
	if IsPlatformSurfacePlugin(m.ID) {
		return ShopRoleProvider
	}
	if _, ok := shopProviderIDs[m.ID]; ok {
		return ShopRoleProvider
	}
	return ShopRoleOptional
}

func IsEssentialShopModule(m Manifest) bool {
	return ShopRole(m) == ShopRoleEssential
}

func IsShopProvider(m Manifest) bool {
	return ShopRole(m) == ShopRoleProvider
}

func ShopModuleEnabledByDefault(m Manifest) bool {
	return m.ID != "" && !IsShopProvider(m)
}

// ShopModuleEnabledForTenant applies the shop policy to tenant-wide overrides.
func ShopModuleEnabledForTenant(m Manifest, stored map[string]bool) bool {
	if IsEssentialShopModule(m) || IsShopProvider(m) {
		return true
	}
	if enabled, found := stored[m.ID]; found {
		return enabled
	}
	return ShopModuleEnabledByDefault(m)
}

// OptionalShopModuleCodes returns the installed apps a workspace can switch off.
func OptionalShopModuleCodes() []string {
	var codes []string
	for _, m := range All() {
		if CanToggleShopModule(m) {
			codes = append(codes, ModuleCodeFor(m.ID))
		}
	}
	sort.Strings(codes)
	return codes
}

// NormalizeOptionalStarterModuleCodes maps requested plugin IDs or module codes
// to deduplicated, sorted canonical modules.code values for optional ERP apps.
func NormalizeOptionalStarterModuleCodes(ids []string) []string {
	if ids == nil {
		return nil
	}
	seen := make(map[string]struct{}, len(ids))
	out := make([]string, 0, len(ids))
	for _, raw := range ids {
		clean := strings.ToLower(strings.TrimSpace(raw))
		if clean == "" {
			continue
		}
		pluginID := PluginIDForModuleCode(clean)
		if !CanToggleShopModule(Manifest{ID: pluginID}) {
			continue
		}
		code := ModuleCodeFor(pluginID)
		if code == "" {
			continue
		}
		if _, dup := seen[code]; dup {
			continue
		}
		seen[code] = struct{}{}
		out = append(out, code)
	}
	sort.Strings(out)
	return out
}

func CanToggleShopModule(m Manifest) bool {
	return m.ID != "" && ShopRole(m) == ShopRoleOptional
}

// shopShellSeedCodes stay on for a new company so settings and onboarding remain reachable.
var shopShellSeedCodes = map[string]struct{}{
	"settings": {}, "onboarding": {}, "core": {},
}

// Company rows for optional apps would mask the workspace setting.
func ShopCompanyModuleSeedEnabled(moduleCode string) bool {
	code := ModuleCodeFor(PluginIDForModuleCode(moduleCode))
	if code == "" {
		return false
	}
	if _, ok := shopShellSeedCodes[code]; ok {
		return true
	}
	return IsEssentialShopModule(Manifest{ID: PluginIDForModuleCode(code)})
}

// ShopCompanySeedEnabledModuleCodes lists modules.code values seeded enabled for a new company.
func ShopCompanySeedEnabledModuleCodes() []string {
	codes := make([]string, 0, len(shopEssentialIDs)+len(shopShellSeedCodes))
	seen := make(map[string]struct{}, len(shopEssentialIDs)+len(shopShellSeedCodes))
	add := func(code string) {
		if code == "" {
			return
		}
		if _, ok := seen[code]; ok {
			return
		}
		seen[code] = struct{}{}
		codes = append(codes, code)
	}
	for id := range shopEssentialIDs {
		add(ModuleCodeFor(id))
	}
	for code := range shopShellSeedCodes {
		add(code)
	}
	sort.Strings(codes)
	return codes
}

func (h *Host) IsModuleEnabled(ctx context.Context, reader EnablementReader, tenantID, pluginID string) (bool, error) {
	m, ok := h.Get(pluginID)
	if !ok {
		return false, fmt.Errorf("plugin host: unknown plugin %q", pluginID)
	}
	if IsEssentialShopModule(m) || IsShopProvider(m) {
		return true, nil
	}
	if reader == nil || tenantID == "" {
		return false, nil
	}
	scope := tenant.FromContext(ctx)
	if scope.TenantID == tenantID && scope.CompanyID != "" {
		overrides, err := reader.CompanyEnabledPlugins(ctx, tenantID, scope.CompanyID)
		if err != nil {
			return false, err
		}
		if enabled, found := overrides[pluginID]; found {
			return enabled, nil
		}
	}
	defaults, err := reader.EnabledPlugins(ctx, tenantID)
	if err != nil {
		return false, err
	}
	return ShopModuleEnabledForTenant(m, defaults), nil
}

func (h *Host) ValidateCompanyModules(stored map[string]bool, overrideID string, enabled bool) error {
	return h.ValidateEnabledSet(func(id string) bool {
		m, ok := h.Get(id)
		if !ok {
			return false
		}
		// Required shared providers and essential apps stay on when changing a workspace app.
		if IsEssentialShopModule(m) || IsShopProvider(m) {
			return true
		}
		if id == overrideID {
			return enabled
		}
		return ShopModuleEnabledForTenant(m, stored)
	})
}
