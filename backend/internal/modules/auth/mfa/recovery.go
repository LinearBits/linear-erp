package mfa

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"log/slog"
	"math/big"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/auth/auditscope"
	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Recovery codes let a person who lost their authenticator still sign in (and
// then turn the authenticator off or replace it). Ten single-use codes are
// issued when an authenticator is activated; only their hashes are stored, in
// the same security settings as the authenticator secret.
const (
	keyRecoveryCodes = "mfa_recovery_codes"

	recoveryCodeCount  = 10
	recoveryCodeLength = 10
	// No 0/o, 1/l/i: a code is read off paper and typed by hand.
	recoveryAlphabet = "abcdefghjkmnpqrstuvwxyz23456789"
)

// NormalizeRecoveryCode lower-cases a typed recovery code and drops the
// spaces and dashes people type or paste with it.
func NormalizeRecoveryCode(code string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(code) {
		if r == '-' || r == ' ' || r == '\t' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// IsRecoveryCode reports whether code has the shape of a recovery code (an
// authenticator code is six digits, so the two never overlap).
func IsRecoveryCode(code string) bool {
	normalized := NormalizeRecoveryCode(code)
	if len(normalized) != recoveryCodeLength {
		return false
	}
	for _, r := range normalized {
		if !strings.ContainsRune(recoveryAlphabet, r) {
			return false
		}
	}
	return true
}

// recoveryCodeHash binds a code to its user, so a hash copied onto another
// account matches nothing.
func recoveryCodeHash(userID, code string) string {
	sum := sha256.Sum256([]byte(userID + ":" + NormalizeRecoveryCode(code)))
	return hex.EncodeToString(sum[:])
}

func newRecoveryCodes(userID string) (codes []string, hashes []any, err error) {
	limit := big.NewInt(int64(len(recoveryAlphabet)))
	for range recoveryCodeCount {
		raw := make([]byte, recoveryCodeLength)
		for i := range raw {
			n, err := rand.Int(rand.Reader, limit)
			if err != nil {
				return nil, nil, err
			}
			raw[i] = recoveryAlphabet[n.Int64()]
		}
		code := string(raw[:5]) + "-" + string(raw[5:])
		codes = append(codes, code)
		hashes = append(hashes, recoveryCodeHash(userID, code))
	}
	return codes, hashes, nil
}

func storedRecoveryHashes(settings map[string]any) []string {
	var out []string
	switch v := settings[keyRecoveryCodes].(type) {
	case []any:
		for _, h := range v {
			if s, ok := h.(string); ok && s != "" {
				out = append(out, s)
			}
		}
	case []string:
		out = append(out, v...)
	}
	return out
}

// remainingAfterUse returns the stored hashes without the one code matches,
// and whether it matched.
func remainingAfterUse(settings map[string]any, userID, code string) ([]any, bool) {
	want := []byte(recoveryCodeHash(userID, code))
	matched := false
	rest := []any{}
	for _, h := range storedRecoveryHashes(settings) {
		if !matched && subtle.ConstantTimeCompare([]byte(h), want) == 1 {
			matched = true
			continue
		}
		rest = append(rest, h)
	}
	return rest, matched
}

// recoveryClaimStep turns a code into a ledger key: a code used twice at the
// same moment is claimed once, before the stored hash is removed.
func recoveryClaimStep(userID, code string) int64 {
	sum := sha256.Sum256([]byte("recovery:" + recoveryCodeHash(userID, code)))
	// Negative: TOTP steps are positive time counters.
	return -int64(binary.BigEndian.Uint64(sum[:8]) >> 1)
}

// issueRecoveryCodes generates a fresh set, replacing any earlier one, and
// returns the codes to show once.
func (s *Service) issueRecoveryCodes(ctx context.Context, user *types.User, extra map[string]any) ([]string, error) {
	codes, hashes, err := newRecoveryCodes(user.ID)
	if err != nil {
		return nil, apperr.Internal("generate recovery codes", err)
	}
	updates := map[string]any{keyRecoveryCodes: hashes}
	for k, v := range extra {
		updates[k] = v
	}
	if err := s.mergeSettings(ctx, user, updates); err != nil {
		return nil, err
	}
	return codes, nil
}

// RegenerateRecoveryCodes replaces the user's recovery codes after checking a
// current authenticator code; the earlier codes stop working.
func (s *Service) RegenerateRecoveryCodes(ctx context.Context, userID, code string) (*types.MFAEnrollmentStatus, error) {
	user, settings, err := s.prepareCodeAction(ctx, userID, code, "recovery_codes")
	if err != nil {
		return nil, err
	}
	secret := s.storedSecret(ctx, user.ID, settings, keyTOTPSecret)
	if !twoFactorOn(settings) || secret == "" {
		return nil, apperr.Validation("turn on two-factor authentication first")
	}
	step, err := s.consumeCode(ctx, user, settings, secret, code)
	if err != nil {
		return nil, err
	}
	codes, err := s.issueRecoveryCodes(ctx, user, map[string]any{keyTOTPLastStep: step})
	if err != nil {
		return nil, err
	}
	s.audit.Write(auditscope.ContextForAudit(ctx, user), "Auth", userID, "mfa_recovery_codes_regenerated", nil)
	return &types.MFAEnrollmentStatus{Enrolled: true, RecoveryCodes: codes, RecoveryCodesRemaining: len(codes)}, nil
}

// consumeRecoveryCode spends one recovery code held in settings, which were
// read from the preferences of tenantID ("" = the user's own preference
// tenant). The code is crossed off the stored list in one conditional update
// before it counts: a code the store could not cross off, or one another
// request crossed off first, is refused rather than left reusable.
func (s *Service) consumeRecoveryCode(ctx context.Context, user *types.User, tenantID string, settings map[string]any, code string) bool {
	if _, matched := remainingAfterUse(settings, user.ID, code); !matched {
		return false
	}
	store, ok := s.users.(authrepo.SecurityListStore)
	if !ok {
		logging.InfraEvent(ctx, slog.LevelError, "auth.mfa.recovery_code_store_unsupported",
			slog.String("user_id", user.ID))
		return false
	}
	if !s.claimStep(ctx, user.ID, user.TenantID, recoveryClaimStep(user.ID, code)) {
		return false
	}
	if tenantID == "" {
		tenantID = s.prefs.TenantID(ctx, user)
	}
	if tenantID == "" {
		return false
	}
	// Sign-in is anonymous: without a tenant in scope row security refuses
	// the write (the code was then burned and the sign-in still refused). The
	// row is this user's own, in the tenant the settings were read from.
	writeCtx := ctx
	if scope := tenant.FromContext(ctx); scope.TenantID == "" && !scope.IsSuperAdmin() {
		writeCtx = tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, UserID: user.ID})
	}
	remaining, removed, err := store.RemoveSecurityListItem(writeCtx, tenantID, user.ID, keyRecoveryCodes, recoveryCodeHash(user.ID, code))
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "auth.mfa.recovery_code_store_failed",
			slog.String("user_id", user.ID), logging.ErrorAttr(err))
		return false
	}
	if !removed {
		return false
	}
	s.audit.Write(auditscope.ContextForAudit(ctx, user), "Auth", user.ID, "mfa_recovery_code_used", map[string]any{"remaining": remaining})
	return true
}
