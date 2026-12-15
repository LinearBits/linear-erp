package tenant

import "strings"

var reservedTenantHosts = map[string]struct{}{
	// Core platform routing
	"":           {},
	"www":        {},
	"api":        {},
	"api-dev":    {},
	"admin":      {},
	"app":        {},
	"app-dev":    {},
	"signup":     {},
	"onboarding": {},
	"portal":     {},
	"welcome":    {},
	"auth":       {},
	"platform":   {},
	"setup":      {},
	"onboard":    {},
	"customer":   {},
	// Infrastructure / networking
	"mail":    {},
	"smtp":    {},
	"mx":      {},
	"pop":     {},
	"imap":    {},
	"webmail": {},
	"ftp":     {},
	"sftp":    {},
	"cdn":     {},
	"assets":  {},
	"static":  {},
	"media":   {},
	"ns1":     {},
	"ns2":     {},
	"dns":     {},
	"vpn":     {},
	"proxy":   {},
	// Development / staging
	"dev":     {},
	"staging": {},
	"stage":   {},
	"test":    {},
	"sandbox": {},
	"preview": {},
	"beta":    {},
	"qa":      {},
	// Documentation / support
	"docs":      {},
	"help":      {},
	"support":   {},
	"status":    {},
	"blog":      {},
	"changelog": {},
	"wiki":      {},
	// Operations / security / CI
	"dashboard": {},
	"monitor":   {},
	"secure":    {},
	"git":       {},
	"ci":        {},
	"deploy":    {},
	"ops":       {},
}

// IsReservedHost reports whether a host label is reserved for platform routing.
func IsReservedHost(value string) bool {
	value = strings.TrimSpace(strings.ToLower(value))
	_, reserved := reservedTenantHosts[value]
	return reserved
}
