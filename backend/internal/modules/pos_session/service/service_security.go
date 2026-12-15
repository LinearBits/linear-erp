package service

import (
	"context"
	"net"
	"strings"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/pos_session/repository"
	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// requireTenantSecurityAdmin lets only a workspace owner (a tenant-wide admin)
// change POS security: pairing, device lifetime, networks and fingerprinting
// apply to every company's tills. One company's admin and a pos_admin PIN
// session at a till both hold pos manage, so the permission alone let either
// loosen the policy for the whole workspace.
func requireTenantSecurityAdmin(ctx context.Context) error {
	if tenant.IsTenantAdminRole(tenant.FromContext(ctx).Role) {
		return nil
	}
	return apperr.Forbidden("only a workspace owner can change POS security")
}

func (s *service) GetTenantSecurity(ctx context.Context, tenantID string) (*types.TenantSecurityResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.service.GetTenantSecurity")
	defer span.End()
	cfg, err := s.loadTenantSecurity(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	resp := &types.TenantSecurityResponse{
		PairingMode:         string(cfg.PairingMode),
		DeviceTTLDays:       cfg.DeviceTTLDays,
		AllowedCIDRs:        cfg.AllowedCIDRs,
		FingerprintRequired: cfg.FingerprintRequired,
		UpdatedBy:           cfg.UpdatedBy,
	}
	// A tenant with no saved settings has no update time (not year 1).
	if !cfg.UpdatedAt.IsZero() {
		resp.UpdatedAt = cfg.UpdatedAt.Unix()
	}
	return resp, nil
}

func (s *service) UpdateTenantSecurity(
	ctx context.Context,
	tenantID, updatedBy string,
	req types.TenantSecurityRequest,
) (*types.TenantSecurityResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.service.UpdateTenantSecurity")
	defer span.End()
	if err := requireTenantSecurityAdmin(ctx); err != nil {
		return nil, err
	}
	mode := types.PairingMode(strings.TrimSpace(req.PairingMode))
	if mode == "" {
		mode = types.PairingModeAny
	}
	if !mode.IsValid() {
		return nil, apperr.BadRequest("invalid pairing_mode — must be 'any', 'code_only', or 'admin_only'")
	}
	if req.DeviceTTLDays < 0 || req.DeviceTTLDays > 3650 {
		return nil, apperr.BadRequest("device_ttl_days must be between 0 and 3650")
	}
	// Validate CIDRs.
	for _, cidr := range req.AllowedCIDRs {
		if _, _, err := net.ParseCIDR(strings.TrimSpace(cidr)); err != nil {
			return nil, apperr.BadRequest("invalid CIDR: " + cidr)
		}
	}

	cfg := types.TenantSecurityConfig{
		TenantID:            tenantID,
		PairingMode:         mode,
		DeviceTTLDays:       req.DeviceTTLDays,
		AllowedCIDRs:        req.AllowedCIDRs,
		FingerprintRequired: req.FingerprintRequired,
		UpdatedBy:           updatedBy,
	}
	err := s.inTx(ctx, func(txCtx context.Context) error {
		if err := s.store.SaveTenantSecurity(txCtx, cfg); err != nil {
			return err
		}
		return s.publishRecordEvent(txCtx, tenantID, recordEvent{
			eventType: events.EntityUpdated, entityType: recordPosTenantSecurity, id: tenantID,
			change: events.RecordUpdated,
			payload: map[string]any{
				"pairing_mode":         string(mode),
				"device_ttl_days":      req.DeviceTTLDays,
				"fingerprint_required": req.FingerprintRequired,
				"allowed_cidrs":        req.AllowedCIDRs,
				"updated_by":           updatedBy,
			},
		})
	})
	if err != nil {
		return nil, logPOSSessionError(ctx, "pos_session.security.save_failed", "update_tenant_security", "save_security_config", err)
	}
	s.store.InvalidateTenantSecurity(ctx, tenantID)

	// Audit.
	s.store.EmitAuditEvent(ctx, repository.PosAuditEntry{
		TenantID:  tenantID,
		EventType: repository.AuditEventSecurityConfigUpdate,
		Actor:     updatedBy,
		Meta: map[string]any{
			"pairing_mode":         string(mode),
			"device_ttl_days":      req.DeviceTTLDays,
			"fingerprint_required": req.FingerprintRequired,
			"allowed_cidrs_count":  len(req.AllowedCIDRs),
		},
	})

	return s.GetTenantSecurity(ctx, tenantID)
}
