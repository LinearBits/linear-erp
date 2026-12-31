package mfa

import (
	"context"
	"crypto/subtle"
	"math"
	"strings"
	"time"

	"github.com/pquerna/otp/totp"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// totpPeriodSeconds / totpSkewSteps mirror the defaults used by totp.Validate
// (period 30s, ±1 step). They are also used to detect which time-step a code
// matched so a consumed code cannot be replayed within its validity window.
const (
	totpPeriodSeconds = 30
	totpSkewSteps     = 1
	// stepClaimWindow outlives a code's whole acceptance window (±1 step).
	stepClaimWindow = 3 * time.Minute
)

// matchedTOTPStep returns the time-step counter a passcode validates against
// within the accepted skew window, and whether any step matched. It lets the
// caller record the consumed step for replay protection.
func matchedTOTPStep(token, secret string, now time.Time) (int64, bool) {
	current := int64(math.Floor(float64(now.Unix()) / float64(totpPeriodSeconds)))
	for offset := int64(0); offset <= totpSkewSteps; offset++ {
		for _, step := range []int64{current - offset, current + offset} {
			at := time.Unix(step*totpPeriodSeconds, 0)
			code, err := totp.GenerateCode(secret, at)
			// Constant-time comparison: `==` leaks how many characters match
			// through timing, which narrows the 6-digit code space.
			if err == nil && subtle.ConstantTimeCompare([]byte(code), []byte(token)) == 1 {
				return step, true
			}
			if offset == 0 {
				break // current-0 == current+0; avoid double-check
			}
		}
	}
	return 0, false
}

// lastStep reads the last-consumed TOTP time-step from settings.
func lastStep(settings map[string]any) int64 {
	switch v := settings[keyTOTPLastStep].(type) {
	case float64: // JSON numbers decode to float64
		return int64(v)
	case int64:
		return v
	case int:
		return int64(v)
	default:
		return 0
	}
}

// errInvalidCode is a 422, not a 403: a mistyped code is a field error, and
// clients read 403 as "you lack permission".
func errInvalidCode() error {
	return apperr.Validation("That code is not valid. Enter the current code from your authenticator app.")
}

// consumeCode checks code against secret and claims its time-step, so one
// code authorizes one action.
func (s *Service) consumeCode(ctx context.Context, user *types.User, settings map[string]any, secret, code string) (int64, error) {
	step, ok := matchedTOTPStep(code, secret, time.Now())
	if !ok {
		return 0, errInvalidCode()
	}
	// Replay protection: reject a code whose time-step was already consumed,
	// then claim the step atomically since that check is read-then-write.
	if step <= lastStep(settings) || !s.claimStep(ctx, user.ID, user.TenantID, step) {
		return 0, apperr.Validation("That code was already used. Wait for the next code in your authenticator app.")
	}
	return step, nil
}

// VerifyToken checks a login or approval code against the user's
// authenticator (or one of their recovery codes) and consumes it.
func (s *Service) VerifyToken(ctx context.Context, user *types.User, expectedTenantID, token string) bool {
	token = strings.TrimSpace(token)
	if user == nil || token == "" {
		return false
	}
	sourceTenant, settings := s.resolveLoginSettingsSource(ctx, user, expectedTenantID)
	if IsRecoveryCode(token) {
		// A lost authenticator: one of the recovery codes issued with it.
		return twoFactorOn(settings) && s.consumeRecoveryCode(ctx, user, sourceTenant, settings, token)
	}
	secret := s.storedSecret(ctx, user.ID, settings, keyTOTPSecret)
	if secret == "" {
		// Users must enroll before they can authenticate with a code.
		return false
	}
	step, err := s.consumeCode(ctx, user, settings, secret, token)
	if err != nil {
		return false
	}
	// Record the consumed step. Best-effort: the claim above already blocks
	// replay, and a persistence failure must not lock the user out.
	_ = s.mergeSettingsForTenant(ctx, user, sourceTenant, map[string]any{keyTOTPLastStep: step})
	return true
}
