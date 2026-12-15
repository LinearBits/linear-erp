package config

import (
	"fmt"
	"strings"
)

func validateLogConsoleMode(mode string) error {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", "full", "concise", "silent":
		return nil
	default:
		return fmt.Errorf(
			"LOG_CONSOLE_MODE must be one of full, concise, or silent, got %q",
			mode,
		)
	}
}

func validateLogLevelEnv(name, value string) error {
	level := strings.ToLower(strings.TrimSpace(value))
	if level == "" {
		return nil
	}
	switch level {
	case "debug", "info", "warn", "warning", "error":
		return nil
	default:
		return fmt.Errorf("%s must be one of debug, info, warn, warning, or error; got %q", name, value)
	}
}

// maybeAppendTenantWildcardCORS adds https://*.<domain> (tenant subdomains) to the
// CORS allow-list when APP_BASE_DOMAIN is a real hostname (skips localhost, dedupes).
// The POS is no longer served on a subdomain, so no pos.* wildcard is added.
func maybeAppendTenantWildcardCORS(origins []string, baseDomain string) []string {
	d := strings.TrimSpace(baseDomain)
	if d == "" || strings.EqualFold(d, "localhost") || strings.EqualFold(d, "127.0.0.1") ||
		strings.EqualFold(d, "::1") {
		return origins
	}
	if strings.ContainsAny(d, "/:") {
		return origins
	}
	domain := strings.ToLower(d)
	apex := "https://" + domain
	wildcard := "https://*." + domain

	existing := make(map[string]bool, len(origins))
	for _, o := range origins {
		existing[strings.ToLower(strings.TrimSpace(o))] = true
	}

	out := append([]string(nil), origins...)
	if !existing[apex] {
		out = append(out, apex)
	}
	if !existing[wildcard] {
		out = append(out, wildcard)
	}
	return out
}

// ParseCSV splits a comma-separated string into trimmed non-empty parts.
// Used by config load and by app for scheduled report recipients.
func ParseCSV(value string) []string {
	raw := strings.Split(value, ",")
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		out = append(out, item)
	}
	return out
}

// IsDangerousCORSWildcard reports origins that match any host (*), not tenant-scoped
// patterns like https://*.example.com.
func IsDangerousCORSWildcard(origin string) bool {
	o := strings.TrimSpace(origin)
	if o == "*" {
		return true
	}
	if !strings.Contains(o, "*") {
		return false
	}
	return !strings.Contains(o, "://*.")
}
