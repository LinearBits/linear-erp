package pluginkit

import "strings"

// Catalog statuses that stay opt-in for fresh tenants even when a Spec still
// sets EnabledByDefault: true. Production (and empty non-promoted) statuses
// keep honouring the raw EnabledByDefault flag.
var optInCatalogStatuses = map[string]struct{}{
	"promoted": {},
	"scaffold": {},
	"planned":  {},
}

// EffectiveEnabledByDefault reports whether a plugin should be treated as
// enabled for a tenant that has no explicit tenant_modules row.
//
// Policy (selective runtime):
//   - Core → always true
//   - catalogStatus promoted|scaffold|planned → false (ignore Spec default-on)
//   - otherwise → Manifest.EnabledByDefault
func EffectiveEnabledByDefault(m Manifest) bool {
	if m.Core {
		return true
	}
	status := strings.ToLower(strings.TrimSpace(m.CatalogStatus))
	if _, optIn := optInCatalogStatuses[status]; optIn {
		return false
	}
	return m.EnabledByDefault
}
