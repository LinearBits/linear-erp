package http

import (
	"net/url"
	"strings"
)

// WorkspaceOrigin is the address a workspace is served at: its host label
// under the tenant base domain, with the scheme and port of the app's own
// address. With APP_BASE_URL https://app.erpescape.com and base domain
// erpescape.com, workspace "nile" is https://nile.erpescape.com; locally
// (http://localhost:5173, localhost) it is http://nile.localhost:5173.
// A host that already holds a dot is used as the full host name. It returns
// "" when the host or the app address is missing.
//
// An app address with a path is a single-origin mount: ERP embedded in
// LinearBits is served at https://linearbits.com/erp for every workspace (the
// session, not the host name, says which), so that address is returned as is.
func WorkspaceOrigin(appBaseURL, baseDomain, host string) string {
	host = strings.Trim(strings.ToLower(strings.TrimSpace(host)), ".")
	raw := strings.TrimSpace(appBaseURL)
	if host == "" || raw == "" {
		return ""
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	app, err := url.Parse(raw)
	if err != nil || app.Hostname() == "" {
		return ""
	}
	if mount := strings.TrimRight(app.EscapedPath(), "/"); mount != "" {
		return app.Scheme + "://" + app.Host + mount
	}
	full := host
	if !strings.Contains(host, ".") {
		domain := strings.Trim(strings.ToLower(strings.TrimSpace(baseDomain)), ".")
		if domain == "" {
			domain = TenantBaseDomain(appBaseURL)
		}
		full = host + "." + domain
	}
	if port := app.Port(); port != "" {
		full += ":" + port
	}
	return app.Scheme + "://" + full
}

// TenantBaseDomain is the domain workspaces sit under, read from the app's
// own address: a platform label in front (app., www., …) is dropped, so
// https://app.erpescape.com gives erpescape.com and http://localhost:5173
// gives localhost.
func TenantBaseDomain(appBaseURL string) string {
	raw := strings.TrimSpace(strings.ToLower(appBaseURL))
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	host := parsed.Hostname()
	parts := strings.Split(host, ".")
	if len(parts) >= 2 {
		switch parts[0] {
		case "app", "app-dev", "api", "api-dev", "www", "signup", "onboarding", "auth", "portal":
			return strings.Join(parts[1:], ".")
		}
	}
	return host
}
