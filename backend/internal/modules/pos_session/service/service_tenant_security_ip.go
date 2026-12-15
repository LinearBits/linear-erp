package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

// loadTenantSecurity fails closed: a database or decode error is returned
// instead of a permissive default.
func (s *service) loadTenantSecurity(ctx context.Context, tenantID string) (types.TenantSecurityConfig, error) {
	cfg, err := s.store.LoadTenantSecurity(ctx, tenantID)
	if err != nil {
		return types.TenantSecurityConfig{}, logPOSSessionError(ctx, "pos_session.security.load_failed", "tenant_security", "load", err)
	}
	return cfg, nil
}

// isClientIPAllowed checks the tenant's POS device allowlist (pairing, device
// verification and cashier login). The ERP-wide allowlist is enforced by the
// request pipeline for authenticated calls. A security-config load failure
// denies the request.
func (s *service) isClientIPAllowed(ctx context.Context, tenantID, clientIP string) (bool, error) {
	cfg, err := s.loadTenantSecurity(ctx, tenantID)
	if err != nil {
		return false, err
	}
	allowed := cfg.IsIPAllowed(clientIP)
	if !allowed {
		observability.RecordPOSSecurityDenial("ip")
	}
	return allowed, nil
}
