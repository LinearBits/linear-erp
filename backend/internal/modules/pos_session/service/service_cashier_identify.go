package service

import (
	"context"
	"errors"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/pos_session/repository"
	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformidentity "github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

// tillPerson is somebody who proved who they are at a paired till. ctx carries
// the scope of the till's device.
type tillPerson struct {
	ctx            context.Context
	device         *types.DeviceRecord
	deviceClaims   *claims.Claims
	security       types.TenantSecurityConfig
	pin            *types.PinRecord
	userID         string
	badge, pinOnly bool
}

// identifyAtTill proves the person at a paired till by PIN, with their user id
// or badge or with the PIN alone. Every way in goes through here, so guesses
// made to sign in and to clock in count against the same limits.
func (s *service) identifyAtTill(
	ctx context.Context, req types.CashierLoginRequest, clientIP, operation string,
) (*tillPerson, error) {
	if !s.hasSessionBackend() {
		return nil, apperr.ServiceUnavailable("POS session backend offline")
	}
	// The device token is the credential: its tenant and company scope every
	// Postgres call below.
	ctx, deviceClaims, device, err := s.authenticateDevice(ctx, req.DeviceToken, operation)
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
	if err := s.checkDeviceFingerprint(ctx, tsc, device, req.Fingerprint, operation); err != nil {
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
			return nil, logPOSSessionError(ctx, "pos_session.badge.resolve_failed", operation, "resolve_badge", resolveErr)
		}
		nextUserID, matchErr := matchResolvedBadgeUser(userID, resolvedUID, "badge not recognized", "badge does not match user_id")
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
		fingerprints := platformidentity.PINFingerprints(s.pinFingerprintKeys, tenantID, trimmedPIN)
		if len(fingerprints) == 0 {
			return nil, apperr.BadRequest("one of user_id or badge_id is required")
		}
		if err := s.store.BeginPINAttempt(ctx, tenantID, devicePINKey); err != nil {
			if errors.Is(err, types.ErrLockedOut) {
				return nil, types.ErrLockedOut
			}
			_ = logPOSSessionError(ctx, "pos_session.login.device_attempt_count_failed", operation, "begin_device_pin_attempt", err)
			return nil, apperr.ServiceUnavailable("PIN login is temporarily unavailable")
		}
		resolvedUID, resolveErr := s.store.ResolveUserIDByPINFingerprint(ctx, tenantID, device.CompanyID, fingerprints)
		if resolveErr != nil {
			return nil, logPOSSessionError(ctx, "pos_session.pin.resolve_failed", operation, "resolve_pin_fingerprint", resolveErr)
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
		_ = logPOSSessionError(ctx, "pos_session.login.attempt_count_failed", operation, "begin_pin_attempt", err)
		return nil, apperr.ServiceUnavailable("PIN login is temporarily unavailable")
	}

	pin, pinErr := s.loadPin(ctx, device, userID)
	if pinErr != nil {
		return nil, logPOSSessionError(ctx, "pos_session.pin.load_failed", operation, "load_pin", pinErr)
	}

	// A PIN is always required, also for badge login: the badge only selects
	// the cashier (badge ids are in the cashier bundle), the PIN authenticates.
	if pin == nil {
		return nil, types.ErrPinNotEnrolled
	}
	if !repository.VerifyPIN(pin.PinHash, trimmedPIN) {
		return nil, apperr.Unauthorized("invalid PIN")
	}
	if len(pin.AllowedWarehouseIDs) > 0 || len(pin.AllowedRegisterIDs) > 0 {
		whID, _, locErr := s.store.LoadRegisterLocation(ctx, tenantID, device.CompanyID, device.RegisterID)
		if locErr != nil {
			return nil, logPOSSessionError(ctx, "pos_session.login.register_location_failed", operation, "load_register_location", locErr)
		}
		if !pin.IsAllowedOn(whID, device.RegisterID) {
			// The PIN is valid, just unassigned to this register: undo the
			// attempt counter so an accidental tap elsewhere does not lock out.
			if pinOnly {
				s.store.UncountPINAttempt(ctx, tenantID, devicePINKey)
			} else {
				s.store.UncountPINAttempt(ctx, tenantID, userID)
			}
			return nil, apperr.Forbidden("cashier is not assigned to this location or register")
		}
	}
	s.store.ClearAttempts(ctx, tenantID, userID)
	if pinOnly {
		// The till's count is everyone's: this PIN being right says nothing
		// about the wrong ones typed before it.
		s.store.UncountPINAttempt(ctx, tenantID, devicePINKey)
	}
	return &tillPerson{
		ctx: ctx, device: device, deviceClaims: deviceClaims, security: tsc, pin: pin,
		userID: userID, badge: badgeLogin, pinOnly: pinOnly,
	}, nil
}
