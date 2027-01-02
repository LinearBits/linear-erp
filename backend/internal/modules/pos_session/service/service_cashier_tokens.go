package service

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/pos_session/repository"
	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *service) issueDeviceToken(ctx context.Context, deviceID, tenantID, companyID string, ttl time.Duration) (string, error) {
	epoch, err := s.store.CurrentDeviceEpoch(ctx, deviceID)
	if err != nil {
		return "", logPOSSessionError(ctx, "pos_session.device.epoch_failed", "issue_device_token", "current_epoch", err)
	}
	c := claims.Claims{
		UserID:      deviceID,
		TenantID:    tenantID,
		CompanyID:   companyID,
		Role:        types.RoleDevice,
		DeviceID:    deviceID,
		DeviceEpoch: epoch,
	}
	return s.deps.JWT.GenerateTokenFromClaimsWithTTL(&c, ttl)
}

// POS tokens carry purpose-specific lifetimes (deviceTTL ~30d, sessionTTL
// POS_SESSION_TTL_MINUTES) instead of the global user-session JWT expiry, so
// terminals do not churn re-pairing when device tokens die at the user expiry.
// The claims name the acting cashier's employee record, which server code
// recording who did something (returns, approvals) reads from the scope, and
// the till the token is issued on; only that till may refresh it.
func (s *service) signSessionToken(c *claims.Claims) (string, error) {
	if strings.TrimSpace(c.CompanyID) == "" {
		return "", apperr.Unauthorized("device company scope is missing")
	}
	c.DeviceID, c.RegisterID = strings.TrimSpace(c.DeviceID), strings.TrimSpace(c.RegisterID)
	return s.deps.JWT.GenerateTokenFromClaimsWithTTL(c, s.sessionTTL)
}

func (s *service) validateDeviceToken(ctx context.Context, token string) (*claims.Claims, error) {
	cl, err := s.deps.JWT.ValidateToken(ctx, token)
	if err != nil {
		if errors.Is(err, claims.ErrAuthInfraFailure) {
			_ = logPOSSessionError(ctx, "pos_session.device.auth_infra_failed", "validate_device_token", "validate_token", err)
			return nil, errors.Join(errDeviceCheckUnavailable, err)
		}
		return nil, err
	}
	if cl.Role != types.RoleDevice {
		return nil, errors.New("not a device token")
	}
	deviceID := strings.TrimSpace(cl.DeviceID)
	if deviceID == "" {
		return nil, errors.New("missing device_id claim")
	}
	if deviceID != cl.UserID {
		return nil, errors.New("device_id claim mismatch")
	}
	currentEpoch, err := s.store.CurrentDeviceEpoch(ctx, deviceID)
	if err != nil {
		_ = logPOSSessionError(ctx, "pos_session.device.epoch_failed", "validate_device_token", "current_epoch", err)
		return nil, errors.Join(errDeviceCheckUnavailable, err)
	}
	if cl.DeviceEpoch < currentEpoch {
		return nil, errors.New("device token revoked")
	}
	return cl, nil
}

// tokenScopedContext scopes a public terminal request to the tenant and
// company of the POS token just validated. Such a request carries no tenant
// scope of its own, and pos_devices, pos_tenant_security, pos_audit_log, users
// and employees are FORCE ROW LEVEL SECURITY: unscoped, every read comes back
// empty and every audit row is refused.
func tokenScopedContext(ctx context.Context, cl *claims.Claims) context.Context {
	return tenant.WithScope(ctx, tenant.Scope{TenantID: cl.TenantID, CompanyID: cl.CompanyID})
}

func (s *service) VerifyDevice(
	ctx context.Context,
	deviceToken string,
	clientIP string,
	fingerprint *types.DeviceFingerprint,
) (*types.VerifyDeviceResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.service.VerifyDevice")
	defer span.End()
	ctx, _, device, err := s.authenticateDevice(ctx, deviceToken, "verify_device")
	if err != nil {
		return nil, err
	}

	tsc, err := s.loadTenantSecurity(ctx, device.TenantID)
	if err != nil {
		return nil, err
	}
	if !tsc.IsIPAllowed(clientIP) {
		observability.RecordPOSSecurityDenial("ip")
		return nil, apperr.Forbidden("device verification not allowed from this network")
	}

	if err := s.checkDeviceFingerprint(ctx, tsc, device, fingerprint, "verify_device"); err != nil {
		return nil, err
	}

	effectiveTTL := tsc.EffectiveDeviceTTL(s.deviceTTL)
	refreshedToken, err := s.issueDeviceToken(ctx, device.ID, device.TenantID, device.CompanyID, effectiveTTL)
	if err != nil {
		return nil, logPOSSessionError(ctx, "pos_session.device.token_issue_failed", "verify_device", "issue_device_token", err)
	}

	s.store.EmitAuditEvent(ctx, repository.PosAuditEntry{
		TenantID:   device.TenantID,
		EventType:  repository.AuditEventVerify,
		DeviceID:   device.ID,
		RegisterID: device.RegisterID,
		CompanyID:  device.CompanyID,
		ClientIP:   clientIP,
	})

	whID, regName, err := s.store.LoadRegisterLocation(ctx, device.TenantID, device.CompanyID, device.RegisterID)
	if err != nil {
		return nil, logPOSSessionError(ctx, "pos_session.device.location_failed", "verify_device", "load_register_location", err)
	}

	return &types.VerifyDeviceResponse{
		DeviceID:        device.ID,
		RegisterID:      device.RegisterID,
		RegisterName:    regName,
		WarehouseID:     whID,
		TenantID:        device.TenantID,
		CompanyID:       device.CompanyID,
		Status:          device.Status,
		DeviceToken:     refreshedToken,
		DeviceExpiresAt: time.Now().Add(effectiveTTL).Unix(),
	}, nil
}

func (s *service) CashierBundle(ctx context.Context, deviceToken string, clientIP string, fingerprint *types.DeviceFingerprint) (*types.CashierBundleResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.service.CashierBundle")
	defer span.End()
	ctx, _, device, err := s.authenticateDevice(ctx, deviceToken, "cashier_bundle")
	if err != nil {
		return nil, err
	}

	// SECURITY: the cashier roster is sensitive (enables targeted PIN/badge
	// brute force), so apply the same tenant IP policy and fingerprint binding
	// checks as device verification rather than trusting the device token alone.
	tsc, err := s.loadTenantSecurity(ctx, device.TenantID)
	if err != nil {
		return nil, err
	}
	if !tsc.IsIPAllowed(clientIP) {
		observability.RecordPOSSecurityDenial("ip")
		return nil, apperr.Forbidden("cashier bundle not allowed from this network")
	}
	if err := s.checkDeviceFingerprint(ctx, tsc, device, fingerprint, "cashier_bundle"); err != nil {
		return nil, err
	}

	whID, _, err := s.store.LoadRegisterLocation(ctx, device.TenantID, device.CompanyID, device.RegisterID)
	if err != nil {
		return nil, logPOSSessionError(ctx, "pos_session.cashier_bundle.location_failed", "cashier_bundle", "load_register_location", err)
	}
	items, err := s.store.LoadCashierBundleForRegister(ctx, device.TenantID, device.CompanyID, whID, device.RegisterID)
	if err != nil {
		return nil, logPOSSessionError(ctx, "pos_session.cashier_bundle.load_failed", "cashier_bundle", "load_bundle", err)
	}
	_, clockEnabled, err := pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.HRTillClockCapability)
	if err != nil {
		return nil, logPOSSessionError(ctx, "pos_session.cashier_bundle.clock_resolve_failed", "cashier_bundle", "resolve_till_clock", err)
	}
	return &types.CashierBundleResponse{
		DeviceID:        device.ID,
		RegisterID:      device.RegisterID,
		CompanyID:       device.CompanyID,
		TenantID:        device.TenantID,
		IssuedAt:        time.Now().Unix(),
		TTLSeconds:      int64((7 * 24 * time.Hour).Seconds()),
		QuickPinEnabled: len(s.pinFingerprintKeys) > 0,
		ClockEnabled:    clockEnabled,
		Cashiers:        items,
	}, nil
}

// checkDeviceFingerprint re-validates the presented fingerprint against the
// bound device when the tenant requires fingerprinting, so a stolen device
// token cannot be used from another client. A device bound before the tenant
// required it stores the first fingerprint it presents and must present it
// from then on.
func (s *service) checkDeviceFingerprint(
	ctx context.Context,
	tsc types.TenantSecurityConfig,
	device *types.DeviceRecord,
	fingerprint *types.DeviceFingerprint,
	operation string,
) error {
	if !tsc.FingerprintRequired {
		return nil
	}
	if fingerprint == nil || fingerprint.IsEmpty() {
		return apperr.Forbidden("device fingerprint required")
	}
	presented := fingerprint.Hash()
	if device.FingerprintHash != "" {
		if presented != device.FingerprintHash {
			return apperr.Forbidden("device fingerprint mismatch")
		}
		return nil
	}
	stored, err := s.store.BindDeviceFingerprint(ctx, device.TenantID, device.ID, presented)
	if err != nil {
		return logPOSSessionError(ctx, "pos_session.device.save_failed", operation, "save_fingerprint", err,
			slog.String("device_id", device.ID),
		)
	}
	if stored == "" {
		return apperr.Unauthorized("device not bound or inactive")
	}
	device.FingerprintHash = stored
	if stored != presented {
		return apperr.Forbidden("device fingerprint mismatch")
	}
	return nil
}

// pinToSessionRole maps a PIN role tier (pos_admin, supervisor, cashier) to
// the session role.
func pinToSessionRole(tier string) string {
	switch tier {
	case "supervisor":
		return types.RoleSupervisor
	case "pos_admin":
		return types.RolePosAdmin
	default:
		return types.RoleCashier
	}
}
