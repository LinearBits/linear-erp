package erp

import (
	"context"
	"errors"
	"net"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-bits/shared/erpcontract"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ResolveWorkspaceHost resolves a request hostname (such as
// "shop-alpha.linearbits.com", "shop-alpha.localhost:5173", or a bare slug
// "shop-alpha") to its active ERP workspace metadata. Safe for unauthenticated
// callers (login screen, standalone POS terminal) because it returns only the
// workspace's public identity and base domain.
func (r *Runtime) ResolveWorkspaceHost(ctx context.Context, rawHost string) (*erpcontract.WorkspaceHostInfo, error) {
	baseDomain := ""
	if r != nil {
		baseDomain = strings.TrimSpace(strings.ToLower(r.appBaseDomain))
	}
	info := &erpcontract.WorkspaceHostInfo{
		Matched:    false,
		BaseDomain: baseDomain,
	}
	if r == nil || r.app == nil || r.app.ModuleServices() == nil {
		return info, nil
	}
	host := strings.TrimSpace(strings.ToLower(rawHost))
	if idx := strings.Index(host, "://"); idx >= 0 {
		host = host[idx+3:]
	}
	if idx := strings.Index(host, "/"); idx >= 0 {
		host = host[:idx]
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if host == "" || host == baseDomain || host == "localhost" || net.ParseIP(host) != nil {
		return info, nil
	}

	subdomain := extractSubdomainLabel(host, baseDomain)
	if baseDomain != "" && strings.HasSuffix(host, "."+baseDomain) && tenant.IsReservedHost(subdomain) {
		return info, nil
	}
	if strings.HasSuffix(host, ".localhost") && tenant.IsReservedHost(subdomain) {
		return info, nil
	}

	candidates := []string{host}
	if subdomain != "" && subdomain != host && !tenant.IsReservedHost(subdomain) {
		candidates = append(candidates, subdomain)
	}
	if len(candidates) == 0 {
		return info, nil
	}

	// Check company-level host aliases (companies.settings->>'host') first so
	// multiple companies inside one tenant can each expose their own subdomain
	// (e.g. noor.linearbits.com and totsyjoy.linearbits.com).
	if matched, err := r.resolveCompanyHost(ctx, candidates, info); err != nil {
		return nil, err
	} else if matched {
		return info, nil
	}

	reg := r.app.ModuleServices().ServiceRegistry
	if reg == nil || !reg.Has(plugincaps.CapSystemLookup) {
		return info, nil
	}
	resolver := pluginkit.SystemLookupFromRegistry(reg)
	if resolver == nil {
		return info, nil
	}

	rec, err := resolver.GetTenantByHosts(ctx, candidates)
	if err != nil {
		return nil, err
	}
	if rec == nil {
		return info, nil
	}
	tenantID, _ := rec["id"].(string)
	tenantID = tenant.SanitizeID(strings.TrimSpace(tenantID))
	if tenantID == "" {
		return info, nil
	}
	resolvedHost, _ := rec["host"].(string)
	tenantName, _ := rec["name"].(string)
	info.Matched = true
	info.TenantID = tenantID
	info.Host = strings.TrimSpace(strings.ToLower(resolvedHost))
	info.TenantName = strings.TrimSpace(tenantName)
	return info, nil
}

func (r *Runtime) resolveCompanyHost(ctx context.Context, candidates []string, info *erpcontract.WorkspaceHostInfo) (bool, error) {
	if r == nil || r.app == nil || r.app.DBPool() == nil || len(candidates) == 0 {
		return false, nil
	}
	var tenantID, tenantName, companyID, companyName, companyHost string
	err := r.app.DBPool().QueryRow(tenant.BypassContext(ctx), `
		SELECT t.id::text, t.name, c.id, c.name, lower(btrim(c.settings->>'host'))
		  FROM companies c
		  JOIN tenants t ON t.id = c.tenant_id
		 WHERE lower(btrim(c.settings->>'host')) = ANY($1::text[])
		   AND c.deleted_at IS NULL
		   AND c.is_active = true
		   AND COALESCE(c.archived, false) = false
		   AND t.deleted_at IS NULL
		   AND t.is_active = true
		   AND COALESCE(t.archived, false) = false
		 ORDER BY c.created_at ASC
		 LIMIT 1`, candidates).Scan(&tenantID, &tenantName, &companyID, &companyName, &companyHost)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	tenantID = tenant.SanitizeID(strings.TrimSpace(tenantID))
	if tenantID == "" {
		return false, nil
	}
	info.Matched = true
	info.TenantID = tenantID
	info.TenantName = strings.TrimSpace(tenantName)
	info.CompanyID = strings.TrimSpace(companyID)
	info.CompanyName = strings.TrimSpace(companyName)
	info.Host = strings.TrimSpace(strings.ToLower(companyHost))
	return true, nil
}

func extractSubdomainLabel(host, baseDomain string) string {
	if host == "" {
		return ""
	}
	if baseDomain != "" && strings.HasSuffix(host, "."+baseDomain) {
		return strings.TrimSuffix(host, "."+baseDomain)
	}
	if strings.HasSuffix(host, ".localhost") {
		return strings.TrimSuffix(host, ".localhost")
	}
	if parts := strings.Split(host, "."); len(parts) > 1 {
		return parts[0]
	}
	return host
}
