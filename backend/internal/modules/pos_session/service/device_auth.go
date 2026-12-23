package service

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// errDeviceCheckUnavailable marks a device check that could not run (the
// epoch or device store did not answer), as opposed to a device token or
// device that is not valid.
var errDeviceCheckUnavailable = errors.New("pos: device check unavailable")

func deviceCheckUnavailable() error {
	return apperr.ServiceUnavailable("POS device check is temporarily unavailable")
}

// authenticateDevice validates a till's device token, scopes ctx to the
// token's tenant and company, and loads the till's active device. A token or
// device that is not valid is 401, which a till reads as "unpaired"; a store
// outage is 503, so a till is not sent back to pairing by one.
func (s *service) authenticateDevice(
	ctx context.Context,
	deviceToken, operation string,
) (context.Context, *claims.Claims, *types.DeviceRecord, error) {
	if strings.TrimSpace(deviceToken) == "" {
		return ctx, nil, nil, apperr.Unauthorized("device_token required")
	}
	deviceClaims, err := s.validateDeviceToken(ctx, deviceToken)
	if errors.Is(err, errDeviceCheckUnavailable) {
		return ctx, nil, nil, deviceCheckUnavailable()
	}
	if err != nil {
		return ctx, nil, nil, apperr.Unauthorized("invalid device token")
	}
	ctx = tokenScopedContext(ctx, deviceClaims)
	device, err := s.store.LoadDevice(ctx, deviceClaims.TenantID, deviceClaims.CompanyID, deviceClaims.UserID)
	if err != nil {
		_ = logPOSSessionError(ctx, "pos_session.device.load_failed", operation, "load_device", err,
			slog.String("device_id", deviceClaims.UserID),
		)
		return ctx, nil, nil, deviceCheckUnavailable()
	}
	if device == nil || device.Status != "active" {
		return ctx, nil, nil, apperr.Unauthorized("device not bound or inactive")
	}
	return ctx, deviceClaims, device, nil
}

// issueTillSessionToken issues a cashier session token at a till and records
// it under the device, so unbinding the till ends the session along with the
// till's device tokens. deviceEpoch is the epoch of the device token the till
// presented; pin is what the person may do here.
func (s *service) issueTillSessionToken(
	ctx context.Context,
	device *types.DeviceRecord,
	deviceEpoch uint64,
	userID string,
	pin *types.PinRecord,
) (string, error) {
	tokenID := uuid.NewString()
	c := &claims.Claims{
		UserID:       userID,
		EmployeeID:   pin.EmployeeID,
		TenantID:     device.TenantID,
		CompanyID:    device.CompanyID,
		Role:         pinToSessionRole(pin.RoleTier),
		WarehouseIDs: pin.Branches,
		Person:       pin.Roles,
		DeviceID:     device.ID,
		RegisterID:   device.RegisterID,
	}
	c.ID = tokenID
	token, err := s.signSessionToken(c)
	if err != nil {
		return "", err
	}
	if err := s.store.TrackDeviceSession(ctx, device.ID, tokenID, time.Now().Add(s.sessionTTL)); err != nil {
		_ = logPOSSessionError(ctx, "pos_session.session.track_failed", "issue_till_session", "track_device_session", err,
			slog.String("device_id", device.ID),
		)
		return "", apperr.ServiceUnavailable("PIN login is temporarily unavailable")
	}
	// An unbind bumps the epoch before it revokes the till's sessions: one
	// that listed them before this token was recorded has bumped it by now.
	epoch, err := s.store.CurrentDeviceEpoch(ctx, device.ID)
	if err != nil {
		_ = logPOSSessionError(ctx, "pos_session.device.epoch_failed", "issue_till_session", "current_epoch", err)
		return "", deviceCheckUnavailable()
	}
	if epoch > deviceEpoch {
		return "", apperr.Unauthorized("device not bound or inactive")
	}
	return token, nil
}
