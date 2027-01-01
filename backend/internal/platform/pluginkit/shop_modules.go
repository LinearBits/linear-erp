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

// Optional apps a new shop starts with; the owner may turn them off and on
// again in Settings -> Apps whatever the edition allow-list says. Payroll is
// part of the essential HR offer but stays a separate app, so a shop that pays
// people elsewhere can switch it off. Collaboration (tasks, task templates,
// comments) and knowledge (documents) lived in the always-on system module
// until they became apps of their own: on by default, so a workspace with no
// row for them keeps them (migration 000254 turned on any row that said off).
// Tips, loyalty, gift cards and the rest start off.
var shopDefaultOnIDs = map[string]struct{}{"payroll": {}, "collaboration": {}, "knowledge": {}}

// Checkout and shell runtime. Always on, hidden from both sidebars.
var shopProviderIDs = map[string]struct{}{
	"auth": {}, "catalog": {},
	"billing": {}, "pos_session": {}, "vendors": {}, "invitations": {},
	"dashboard": {}, "coderevision": {},
}

// ShopRole classifies a plugin for the shop shell.
// Essential apps stay on the left rail. Providers stay enabled for checkout
// without appearing as apps. Everything else is optional and starts off.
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
	if _, ok := shopDefaultOnIDs[m.ID]; ok {
		return true
	}
	return IsEssentialShopModule(m)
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

// ShopModuleEnabledForSystemTenant unlocks all optional ERP modules by default
// inside the internal LinearBits Platform system workspace while still honoring
// any explicit stored override.
func ShopModuleEnabledForSystemTenant(m Manifest, stored map[string]bool) bool {
	if IsEssentialShopModule(m) || IsShopProvider(m) {
		return true
	}
	if enabled, found := stored[m.ID]; found {
		return enabled
	}
	return true
}

// IndustryStarterPluginIDs returns the optional ERP plugin IDs enabled by
// default when a new workspace is provisioned with the named industry preset.
func IndustryStarterPluginIDs(industry string) []string {
	switch strings.ToLower(strings.TrimSpace(industry)) {
	case "retail", "fashion", "clothing", "shoes":
		return []string{"promotions", "loyalty", "giftcards"}
	case "fnb", "cafe", "restaurant", "bar":
		return []string{"promotions", "tips", "reservations", "scheduling"}
	case "wholesale", "b2b":
		return []string{"b2b", "commissions"}
	case "ecommerce", "online":
		return []string{"promotions", "rma", "subscriptions", "support"}
	case "services", "hospitality", "salon":
		return []string{"bookings", "reservations", "timesheets", "scheduling", "support"}
	case "grocery", "convenience", "supermarket":
		return []string{"promotions"}
	case "electronics", "phones", "appliances":
		return []string{"rma", "support"}
	case "repair", "workshop", "garage":
		return []string{"bookings", "support"}
	case "consulting", "agency", "office":
		return []string{"timesheets"}
	default:
		return nil
	}
}

// NormalizeOptionalStarterModuleCodes maps requested plugin IDs or module codes
// to deduplicated, sorted canonical modules.code values for optional ERP apps.
func NormalizeOptionalStarterModuleCodes(ids []string) []string {
	if len(ids) == 0 {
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

// IsShopDefaultOn reports an optional app the shop edition ships switched on.
func IsShopDefaultOn(m Manifest) bool {
	_, ok := shopDefaultOnIDs[m.ID]
	return ok
}

func CanToggleShopModule(m Manifest) bool {
	return m.ID != "" && ShopRole(m) == ShopRoleOptional
}

// shopShellSeedCodes stay on for a new company so settings and onboarding remain reachable.
var shopShellSeedCodes = map[string]struct{}{
	"settings": {}, "onboarding": {}, "core": {},
}

// ShopCompanyModuleSeedEnabled is true for apps a new shop should start with.
func ShopCompanyModuleSeedEnabled(moduleCode string) bool {
	code := ModuleCodeFor(PluginIDForModuleCode(moduleCode))
	if code == "" {
		return false
	}
	if _, ok := shopShellSeedCodes[code]; ok {
		return true
	}
	return ShopModuleEnabledByDefault(Manifest{ID: PluginIDForModuleCode(code)})
}

// ShopTenantModuleSeedEnabled is true when a new shop's tenant-wide row for
// moduleCode starts enabled: the apps a company is seeded with, plus the
// checkout and platform providers. Optional apps start off tenant-wide, so a
// company without its own row inherits "off" until the owner or a platform
// admin turns the app on.
func ShopTenantModuleSeedEnabled(moduleCode string) bool {
	if ShopCompanyModuleSeedEnabled(moduleCode) {
		return true
	}
	return ShopRole(Manifest{ID: PluginIDForModuleCode(moduleCode)}) == ShopRoleProvider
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
	for id := range shopDefaultOnIDs {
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
	if tenant.IsSystemTenant(tenantID) {
		return ShopModuleEnabledForSystemTenant(m, defaults), nil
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
		if value, found := stored[id]; found {
			return value
		}
		return ShopModuleEnabledByDefault(m)
	})
}
