package mfa

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pquerna/otp/totp"

	"github.com/LinearBits/linear-erp/internal/modules/auth/auditscope"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

const (
	issuer        = "ERP Escape"
	attemptLimit  = 5
	attemptWindow = 15 * time.Minute
)

// Begin generates a pending TOTP secret and returns the provisioning URL.
func (s *Service) Begin(ctx context.Context, userID string) (*types.MFAEnrollmentBeginResponse, error) {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, types.ErrUserNotFound) {
			return nil, apperr.NotFound("user", userID)
		}
		return nil, apperr.Wrap("find user", err)
	}

	// An active authenticator is replaced only after it is turned off with a
	// code from it (or a recovery code): otherwise any session could swap in
	// its own authenticator and lock the owner out.
	settings, err := s.loadSettings(ctx, user)
	if err != nil {
		return nil, err
	}
	if twoFactorOn(settings) && s.storedSecret(ctx, user.ID, settings, keyTOTPSecret) != "" {
		return nil, apperr.Conflict("two-factor authentication is already on; turn it off with a code from your authenticator before setting up a new one")
	}

	account := strings.TrimSpace(user.Email)
	if account == "" {
		account = userID
	}
	key, err := totp.Generate(totp.GenerateOpts{Issuer: issuer, AccountName: account})
	if err != nil {
		return nil, apperr.Wrap("generate totp secret", err)
	}
	pending, err := s.sealSecret(user.ID, key.Secret())
	if err != nil {
		return nil, apperr.Internal("encrypt mfa secret", err)
	}
	if err := s.mergeSettings(ctx, user, map[string]any{keyTOTPPending: pending}); err != nil {
		return nil, err
	}

	s.audit.Write(auditscope.ContextForAudit(ctx, user), "Auth", userID, "mfa_enrollment_started", nil)
	return &types.MFAEnrollmentBeginResponse{OtpauthURL: key.URL(), Issuer: issuer, Account: account}, nil
}

// Confirm validates a TOTP code against the pending secret and activates MFA.
func (s *Service) Confirm(ctx context.Context, userID, code string) (*types.MFAEnrollmentStatus, error) {
	return s.confirm(ctx, userID, code, func() error { return nil })
}

// confirm is Confirm with a last step that can still refuse, run once the code
// is right and before the authenticator goes on.
func (s *Service) confirm(ctx context.Context, userID, code string, last func() error) (*types.MFAEnrollmentStatus, error) {
	user, settings, err := s.prepareCodeAction(ctx, userID, code, "confirm")
	if err != nil {
		return nil, err
	}
	if twoFactorOn(settings) && s.storedSecret(ctx, user.ID, settings, keyTOTPSecret) != "" {
		return nil, apperr.Conflict("two-factor authentication is already on")
	}
	pending := s.storedSecret(ctx, user.ID, settings, keyTOTPPending)
	if pending == "" {
		return nil, apperr.Validation("MFA setup has not been started")
	}
	if _, err := s.consumeCode(ctx, user, settings, pending, code); err != nil {
		return nil, err
	}
	// pending is decrypted plaintext; re-encrypt it as the active secret.
	secret, err := s.sealSecret(user.ID, pending)
	if err != nil {
		return nil, apperr.Internal("encrypt mfa secret", err)
	}
	if err := last(); err != nil {
		return nil, err
	}
	// The recovery codes are written with the secret: an authenticator never
	// goes live without a way back in.
	codes, err := s.issueRecoveryCodes(ctx, user, map[string]any{
		keyTwoFactor:   true,
		keyTOTPSecret:  secret,
		keyTOTPPending: nil,
	})
	if err != nil {
		return nil, err
	}

	s.audit.Write(auditscope.ContextForAudit(ctx, user), "Auth", userID, "mfa_enrolled", nil)
	return &types.MFAEnrollmentStatus{Enrolled: true, RecoveryCodes: codes, RecoveryCodesRemaining: len(codes)}, nil
}

// Disable turns off TOTP after verifying the current authenticator code.
func (s *Service) Disable(ctx context.Context, userID, code string) (*types.MFAEnrollmentStatus, error) {
	user, settings, err := s.prepareCodeAction(ctx, userID, code, "disable")
	if err != nil {
		return nil, err
	}
	secret := s.storedSecret(ctx, user.ID, settings, keyTOTPSecret)
	if secret == "" {
		return nil, errInvalidCode()
	}
	updates := map[string]any{
		keyTwoFactor:     false,
		keyTOTPSecret:    nil,
		keyTOTPPending:   nil,
		keyRecoveryCodes: nil,
	}
	if IsRecoveryCode(code) {
		// The authenticator is lost: a recovery code turns it off.
		if _, matched := remainingAfterUse(settings, user.ID, code); !matched ||
			!s.claimStep(ctx, user.ID, user.TenantID, recoveryClaimStep(user.ID, code)) {
			return nil, apperr.Validation("That recovery code is not valid or was already used.")
		}
	} else {
		step, err := s.consumeCode(ctx, user, settings, secret, code)
		if err != nil {
			return nil, err
		}
		updates[keyTOTPLastStep] = step
	}
	if err := s.mergeSettings(ctx, user, updates); err != nil {
		return nil, err
	}

	s.audit.Write(auditscope.ContextForAudit(ctx, user), "Auth", userID, "mfa_disabled", nil)
	return &types.MFAEnrollmentStatus{Enrolled: false}, nil
}

// Status returns whether the user has TOTP enrolled.
func (s *Service) Status(ctx context.Context, userID string) (*types.MFAEnrollmentStatus, error) {
	user, err := s.findUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	settings, err := s.loadSettings(ctx, user)
	if err != nil {
		return nil, err
	}
	enrolled := twoFactorOn(settings) && s.storedSecret(ctx, user.ID, settings, keyTOTPSecret) != ""
	out := &types.MFAEnrollmentStatus{Enrolled: enrolled}
	if enrolled {
		out.RecoveryCodesRemaining = len(storedRecoveryHashes(settings))
	}
	return out, nil
}

// Reset turns off the user's authenticator and drops its recovery codes, for
// an administrator helping someone who lost both. The caller checks that the
// administrator may manage the user.
func (s *Service) Reset(ctx context.Context, user *types.User) error {
	if user == nil {
		return apperr.Validation("user is required")
	}
	updates := map[string]any{
		keyTwoFactor:     false,
		keyTOTPSecret:    nil,
		keyTOTPPending:   nil,
		keyRecoveryCodes: nil,
	}
	if err := s.mergeSettings(ctx, user, updates); err != nil {
		return err
	}
	// An account invited into another workspace may keep its authenticator
	// under that workspace's preference row (see settingsTenantIDs); a reset
	// that left it there would change nothing at sign-in.
	seen := map[string]bool{"": true, s.prefs.TenantID(ctx, user): true}
	for _, tenantID := range s.settingsTenantIDs(ctx, user, "") {
		if seen[tenantID] {
			continue
		}
		seen[tenantID] = true
		settings := s.preferenceSettings(ctx, user, tenantID)
		if !twoFactorOn(settings) && settings[keyTOTPSecret] == nil && settings[keyRecoveryCodes] == nil {
			continue
		}
		raw, err := overlay(settings, updates, nil)
		if err != nil {
			return err
		}
		if _, err := s.users.MergeUserPreferences(ctx, tenantID, user.ID, types.UserPreferencesPatch{SecuritySettings: &raw}); err != nil {
			return apperr.Internal("reset mfa settings", err)
		}
	}
	return nil
}

// prepareCodeAction validates and rate-limits a code submission and loads the
// user with their security settings.
func (s *Service) prepareCodeAction(ctx context.Context, userID, code, action string) (*types.User, map[string]any, error) {
	if strings.TrimSpace(code) == "" {
		return nil, nil, apperr.Validation("code is required")
	}
	allowed, err := s.rateLimiter.Allow(ctx, fmt.Sprintf("mfa:%s:%s", action, userID), attemptLimit, attemptWindow)
	if err != nil {
		return nil, nil, apperr.Internal("mfa rate limit", err)
	}
	if !allowed {
		return nil, nil, apperr.RateLimited("too many MFA attempts; try again later")
	}
	user, err := s.findUser(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	settings, err := s.loadSettings(ctx, user)
	if err != nil {
		return nil, nil, err
	}
	return user, settings, nil
}

// findUser loads the user; an unknown id is a 404, not a 500.
func (s *Service) findUser(ctx context.Context, userID string) (*types.User, error) {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, types.ErrUserNotFound) {
			return nil, apperr.NotFound("user", userID)
		}
		return nil, apperr.Wrap("find user", err)
	}
	return user, nil
}
