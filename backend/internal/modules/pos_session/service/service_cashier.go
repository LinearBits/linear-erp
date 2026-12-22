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
	platformidentity "github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *service) CashierLogin(
	ctx context.Context,
	req types.CashierLoginRequest,
	clientIP string,
) (*types.CashierLoginResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.service.CashierLogin")
	defer span.End()
	if !s.hasSessionBackend() {
		return nil, apperr.ServiceUnavailable("POS session backend offline")
	}
	// The device token is the credential: its tenant and company scope every
	// Postgres call below.
	ctx, deviceClaims, device, err := s.authenticateDevice(ctx, req.DeviceToken, "cashier_login")
	if err != nil {
		return nil, err
	}
	tenantID := device.TenantID

	tsc, err := s.loadTenantSecurity(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if !tsc.IsIPAllowed(clientIP) {
		observability.RecordPOSSecurityDenial("ip")
		return nil, apperr.Forbidden("cashier login not allowed from this network")
	}
	// Same check as verify and the cashier bundle: with a fingerprint policy a
	// copied device cookie plus a PIN must not log in from another client.
	if err := s.checkDeviceFingerprint(ctx, tsc, device, req.Fingerprint, "cashier_login"); err != nil {
		return nil, err
	}

	userID := strings.TrimSpace(req.UserID)
	badgeID := strings.TrimSpace(req.BadgeID)
	trimmedPIN := strings.TrimSpace(req.PIN)
	badgeLogin := false
	pinOnly := false
	devicePINKey := "device-pin:" + device.ID

	if badgeID != "" {
		resolvedUID, resolveErr := s.store.ResolveUserIDByBadge(ctx, tenantID, device.CompanyID, badgeID)
		if resolveErr != nil {
			return nil, logPOSSessionError(ctx, "pos_session.badge.resolve_failed", "cashier_login", "resolve_badge", resolveErr)
		}
		nextUserID, matchErr := matchResolvedBadgeUser(userID, resolvedUID, "badge not recognised", "badge does not match user_id")
		if matchErr != nil {
			return nil, matchErr
		}
		userID = nextUserID
		badgeLogin = true
	}

	// The badge (or user_id) says who; the PIN in the same request proves it.
	// A request without one is incomplete, not a failed PIN, so it is refused
	// before an attempt is counted.
	if trimmedPIN == "" {
		return nil, apperr.BadRequest("pin is required")
	}

	// Fast PIN-only quick sign-in: locate the unique company-scoped employee
	// via the keyed HMAC fingerprint, guarded by a per-device attempt limit.
	if userID == "" {
		fp := platformidentity.PINFingerprint(s.pinFingerprintKey, tenantID, trimmedPIN)
		if fp == "" {
			return nil, apperr.BadRequest("one of user_id or badge_id is required")
		}
		if err := s.store.BeginPINAttempt(ctx, tenantID, devicePINKey); err != nil {
			if errors.Is(err, types.ErrLockedOut) {
				return nil, types.ErrLockedOut
			}
			_ = logPOSSessionError(ctx, "pos_session.login.device_attempt_count_failed", "cashier_login", "begin_device_pin_attempt", err)
			return nil, apperr.ServiceUnavailable("PIN login is temporarily unavailable")
		}
		resolvedUID, resolveErr := s.store.ResolveUserIDByPINFingerprint(ctx, tenantID, device.CompanyID, fp)
		if resolveErr != nil {
			return nil, logPOSSessionError(ctx, "pos_session.pin.resolve_failed", "cashier_login", "resolve_pin_fingerprint", resolveErr)
		}
		if resolvedUID == "" {
			return nil, apperr.Unauthorized("invalid PIN")
		}
		userID = resolvedUID
		pinOnly = true
	}

	// Counted before the PIN is checked so concurrent guesses cannot overrun
	// the limit; a counter outage rejects the login.
	if err := s.store.BeginPINAttempt(ctx, tenantID, userID); err != nil {
		if errors.Is(err, types.ErrLockedOut) {
			return nil, types.ErrLockedOut
		}
		_ = logPOSSessionError(ctx, "pos_session.login.attempt_count_failed", "cashier_login", "begin_pin_attempt", err)
		return nil, apperr.ServiceUnavailable("PIN login is temporarily unavailable")
	}

	pin, pinErr := s.loadPin(ctx, tenantID, device.CompanyID, userID)
	if pinErr != nil {
		return nil, logPOSSessionError(ctx, "pos_session.pin.load_failed", "cashier_login", "load_pin", pinErr)
	}

	// A PIN is always required, also for badge login: the badge only selects
	// the cashier (badge ids are in the cashier bundle), the PIN authenticates.
	if pin == nil {
		return nil, types.ErrPinNotEnrolled
	}
	if !repository.VerifyPIN(pin.PinHash, req.PIN) {
		return nil, apperr.Unauthorized("invalid PIN")
	}
	if len(pin.AllowedWarehouseIDs) > 0 || len(pin.AllowedRegisterIDs) > 0 {
		whID, _, locErr := s.store.LoadRegisterLocation(ctx, tenantID, device.CompanyID, device.RegisterID)
		if locErr != nil {
			return nil, logPOSSessionError(ctx, "pos_session.login.register_location_failed", "cashier_login", "load_register_location", locErr)
		}
		if !pin.IsAllowedOn(whID, device.RegisterID) {
			return nil, apperr.Forbidden("cashier is not assigned to this location or register")
		}
	}
	s.store.ClearAttempts(ctx, tenantID, userID)
	if pinOnly {
		// The till's count is everyone's: this PIN being right says nothing
		// about the wrong ones typed before it.
		s.store.UncountPINAttempt(ctx, tenantID, devicePINKey)
	}
	roleTier := pin.RoleTier

	role := pinToSessionRole(roleTier)
	token, err := s.issueTillSessionToken(ctx, device, deviceClaims.DeviceEpoch, userID, pin.EmployeeID, role)
	if err != nil {
		return nil, logPOSSessionError(ctx, "pos_session.login.token_issue_failed", "cashier_login", "issue_session_token", err)
	}
	effectiveTTL := tsc.EffectiveDeviceTTL(s.deviceTTL)
	refreshedDeviceToken, err := s.issueDeviceToken(ctx, device.ID, device.TenantID, device.CompanyID, effectiveTTL)
	if err != nil {
		return nil, logPOSSessionError(ctx, "pos_session.login.device_token_issue_failed", "cashier_login", "issue_device_token", err)
	}
	device.LastSeenAt = time.Now().UTC()
	if err := s.store.SaveDevice(ctx, *device); err != nil {
		_ = logPOSSessionError(ctx, "pos_session.device.save_failed", "cashier_login", "save_device_last_seen", err,
			slog.String("device_id", device.ID),
		)
	}

	if err := s.store.RecordSignIn(ctx, tenantID, pin.EmployeeID); err != nil {
		_ = logPOSSessionError(ctx, "pos_session.login.record_failed", "cashier_login", "record_sign_in", err)
	}

	s.store.EmitAuditEvent(ctx, repository.PosAuditEntry{
		TenantID:   tenantID,
		EventType:  repository.AuditEventCashierLogin,
		DeviceID:   device.ID,
		RegisterID: device.RegisterID,
		CompanyID:  device.CompanyID,
		Actor:      userID,
		ClientIP:   clientIP,
		Meta: map[string]any{
			"role_tier":   roleTier,
			"badge_login": badgeLogin,
			"pin_only":    pinOnly,
		},
	})

	return &types.CashierLoginResponse{
		SessionToken:         token,
		ExpiresAt:            time.Now().Add(s.sessionTTL).Unix(),
		UserID:               userID,
		EmployeeID:           pin.EmployeeID,
		RoleTier:             roleTier,
		RoleName:             pin.RoleName,
		RegisterID:           device.RegisterID,
		CompanyID:            device.CompanyID,
		DeviceID:             device.ID,
		DeviceToken:          refreshedDeviceToken,
		DeviceExpiresAt:      time.Now().Add(effectiveTTL).Unix(),
		EffectivePermissions: s.resolveCashierEffectivePermissions(ctx, userID, roleTier, tenantID),
	}, nil
}

// resolveCashierEffectivePermissions computes the PIN-authenticated cashier's OWN
// effective permissions as a resource→action→granted map, so the POS terminal
// evaluates cashier-scoped permission checks against the cashier rather than the
// browser session identity. Resolved strictly from the cashier's own identity;
// returns an empty (fail-closed) map when no role resolves.
func (s *service) resolveCashierEffectivePermissions(ctx context.Context, userID, roleTier, tenantID string) map[string]map[string]bool {
	authPort := pluginkit.AuthorizationFromRegistry(s.deps.Registry)
	resolver, ok := authPort.(plugincaps.RolePermissionResolver)
	if !ok {
		return map[string]map[string]bool{}
	}
	role := rbacRoleForTier(roleTier)
	deviceScope := tenant.FromContext(ctx)
	permCtx := tenant.WithScope(ctx, tenant.Scope{
		TenantID: tenantID, CompanyID: deviceScope.CompanyID,
		UserID: userID, Role: role,
	})
	permissions := resolver.EffectivePermissionsForRole(permCtx, role, "", role)
	out := make(map[string]map[string]bool, len(permissions))
	for resource, actions := range permissions {
		out[resource] = make(map[string]bool, len(actions))
		for action, granted := range actions {
			out[resource][action] = granted && authPort.CheckPermission(permCtx, resource, action) == nil
		}
	}
	return out
}

// rbacRoleForTier maps a POS PIN role tier to its RBAC role name for static
// permission resolution.
func rbacRoleForTier(tier string) string {
	return pinToSessionRole(tier)
}

func (s *service) CashierLogout(ctx context.Context, req types.CashierLogoutRequest) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.service.CashierLogout")
	defer span.End()
	token := strings.TrimSpace(req.SessionToken)
	if token == "" {
		return nil
	}
	if !s.hasSessionBackend() {
		return nil
	}
	cl, err := s.deps.JWT.ValidateToken(ctx, token)
	if err != nil {
		return nil
	}
	if !isCashierSessionRole(cl.Role) {
		return apperr.Forbidden("token is not a cashier session token")
	}
	if cl.ExpiresAt == nil || time.Until(cl.ExpiresAt.Time) <= 0 {
		return nil
	}
	if err := s.revokeCashierToken(ctx, cl, token); err != nil {
		return logPOSSessionError(ctx, "pos_session.logout.revoke_failed", "cashier_logout", "redis_set_revoked", err)
	}

	s.store.EmitAuditEvent(tokenScopedContext(ctx, cl), repository.PosAuditEntry{
		TenantID:  cl.TenantID,
		EventType: repository.AuditEventCashierOut,
		Actor:     cl.UserID,
	})

	// Logout ends the cashier session only; the terminal stays paired (its
	// device epoch is bumped by an unbind alone).

	return nil
}

// revokeCashierToken blocklists a cashier session token until its own expiry.
func (s *service) revokeCashierToken(ctx context.Context, cl *claims.Claims, token string) error {
	if cl.ExpiresAt == nil {
		return nil
	}
	remaining := time.Until(cl.ExpiresAt.Time)
	if remaining <= 0 {
		return nil
	}
	return s.store.RevokeToken(ctx, cashierRevocationID(cl, token), remaining)
}

// cashierTokenOnDevice refuses to refresh a cashier token on a till other
// than the one it was issued on. Every cashier token names its till.
func cashierTokenOnDevice(cl *claims.Claims, deviceID string) error {
	issuedOn := strings.TrimSpace(cl.DeviceID)
	if issuedOn == "" || issuedOn != strings.TrimSpace(deviceID) {
		return apperr.Unauthorized("cashier session belongs to another till; sign in again")
	}
	return nil
}

func isCashierSessionRole(role string) bool {
	return role == types.RoleCashier || role == types.RoleSupervisor || role == types.RolePosAdmin
}

// CashierRefresh re-issues a live cashier session token on the till that
// holds it. The terminal calls it while the cashier is working at an unlocked
// till; the idle lock and sign-out stop those calls, so a token left alone
// still expires after POS_SESSION_TTL_MINUTES. Device, network and fingerprint
// are checked as at sign-in, and the PIN record is read again, so a terminated
// employee, a removed PIN or a role change applies at the next refresh.
func (s *service) CashierRefresh(
	ctx context.Context,
	req types.CashierRefreshRequest,
	clientIP string,
) (*types.CashierRefreshResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.service.CashierRefresh")
	defer span.End()
	token := strings.TrimSpace(req.SessionToken)
	if token == "" {
		return nil, apperr.Unauthorized("session_token required")
	}
	cl, err := s.deps.JWT.ValidateToken(ctx, token)
	if err != nil || !isCashierSessionRole(cl.Role) {
		return nil, apperr.Unauthorized("cashier session expired")
	}
	ctx, deviceClaims, device, err := s.authenticateDevice(ctx, req.DeviceToken, "cashier_refresh")
	if err != nil {
		return nil, err
	}
	if deviceClaims.TenantID != cl.TenantID || deviceClaims.CompanyID != cl.CompanyID {
		return nil, apperr.Unauthorized("cashier session belongs to another company")
	}
	if err := cashierTokenOnDevice(cl, device.ID); err != nil {
		return nil, err
	}
	tsc, err := s.loadTenantSecurity(ctx, device.TenantID)
	if err != nil {
		return nil, err
	}
	if !tsc.IsIPAllowed(clientIP) {
		observability.RecordPOSSecurityDenial("ip")
		return nil, apperr.Forbidden("cashier session refresh not allowed from this network")
	}
	if err := s.checkDeviceFingerprint(ctx, tsc, device, req.Fingerprint, "cashier_refresh"); err != nil {
		return nil, err
	}
	pin, err := s.loadPin(ctx, device.TenantID, device.CompanyID, cl.UserID)
	if err != nil {
		return nil, logPOSSessionError(ctx, "pos_session.pin.load_failed", "cashier_refresh", "load_pin", err)
	}
	if pin == nil {
		return nil, apperr.Unauthorized("cashier may no longer sign in at this till")
	}
	if len(pin.AllowedWarehouseIDs) > 0 || len(pin.AllowedRegisterIDs) > 0 {
		whID, _, locErr := s.store.LoadRegisterLocation(ctx, device.TenantID, device.CompanyID, device.RegisterID)
		if locErr != nil {
			return nil, logPOSSessionError(ctx, "pos_session.refresh.register_location_failed", "cashier_refresh", "load_register_location", locErr)
		}
		if !pin.IsAllowedOn(whID, device.RegisterID) {
			return nil, apperr.Forbidden("cashier is no longer assigned to this location or register")
		}
	}
	if !s.hasSessionBackend() {
		return nil, apperr.ServiceUnavailable("POS session backend offline")
	}
	// One sign-in holds one live token: the exchanged token stops working now
	// rather than at its own expiry. The terminal resends a request that was
	// already on its way with the old token once it holds the new one.
	release, err := s.claimCashierRefresh(ctx, cl, token)
	if err != nil {
		return nil, err
	}
	next, err := s.issueTillSessionToken(ctx, device, deviceClaims.DeviceEpoch, cl.UserID, pin.EmployeeID, pinToSessionRole(pin.RoleTier))
	if err != nil {
		release()
		return nil, logPOSSessionError(ctx, "pos_session.refresh.token_issue_failed", "cashier_refresh", "issue_session_token", err)
	}
	return &types.CashierRefreshResponse{
		SessionToken: next,
		ExpiresAt:    time.Now().Add(s.sessionTTL).Unix(),
		RoleTier:     pin.RoleTier,
	}, nil
}
