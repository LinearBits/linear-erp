package mfa

import (
	"context"
	"log/slog"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// sealSecret encrypts a TOTP seed at rest, bound to userID so a value copied
// onto another user's row does not verify.
func (s *Service) sealSecret(userID, seed string) (string, error) {
	return s.secrets.Seal(seed, userID)
}

// openSecret decrypts a stored TOTP seed; any failure yields "" so the code
// check fails closed.
func (s *Service) openSecret(ctx context.Context, userID, stored string) string {
	if stored == "" {
		return ""
	}
	seed, err := s.secrets.Open(stored, userID)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "auth.mfa_secret.decrypt_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "auth.mfa.openSecret"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
		)
		return ""
	}
	return strings.TrimSpace(seed)
}

// storedSecret decrypts the string stored under key in settings.
func (s *Service) storedSecret(ctx context.Context, userID string, settings map[string]any, key string) string {
	stored, _ := settings[key].(string)
	return s.openSecret(ctx, userID, stored)
}
