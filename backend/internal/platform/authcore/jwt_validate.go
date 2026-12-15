package authcore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ValidateToken parses and validates a JWT string. It returns the embedded
// [Claims] on success or [ErrInvalidToken] if the token is malformed, expired,
// signed with a different key, or revoked. ctx is optional; when a RevocationStore
// is set, pass context for revocation lookup (e.g. r.Context()).
func (m *JWTManager) ValidateToken(ctx context.Context, tokenString string) (*claims.Claims, error) {
	// Every token this service issues expires: one without an expiry is not ours.
	token, err := jwt.ParseWithClaims(tokenString, &claims.Claims{}, m.keyFunc, jwt.WithExpirationRequired())
	if err != nil {
		return nil, ErrInvalidToken
	}
	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, ErrInvalidToken
	}
	if m.revokeStore != nil {
		if ctx == nil {
			ctx = logging.RootContext("auth", "validate_token")
		}
		tokenID := tokenRevocationID(claims, tokenString)
		userID := strings.TrimSpace(claims.UserID)
		if userID == "" {
			userID = strings.TrimSpace(claims.Subject)
		}
		if batch, ok := m.revokeStore.(RevocationBatchChecker); ok && m.userEpochStore != nil && userID != "" {
			revoked, revokeBefore, err := batch.LookupRevocationState(ctx, tokenID, userID)
			if err != nil {
				logging.LogInfraFailure(ctx, "auth.jwt.revocation_lookup_failed", "auth.JWTManager.ValidateToken", "lookup_revocation_state", err)
				return nil, ErrAuthInfraFailure
			}
			if revoked {
				return nil, ErrInvalidToken
			}
			if issuedBeforeRevoke(claims.IssuedAt, revokeBefore) {
				return nil, ErrInvalidToken
			}
		} else {
			revoked, err := m.revokeStore.IsRevoked(ctx, tokenID)
			if err != nil {
				logging.LogInfraFailure(ctx, "auth.jwt.revocation_lookup_failed", "auth.JWTManager.ValidateToken", "is_revoked", err)
				return nil, ErrAuthInfraFailure
			}
			if revoked {
				return nil, ErrInvalidToken
			}
			if m.userEpochStore != nil && userID != "" {
				revokeBefore, err := m.userEpochStore.RevokeBefore(ctx, userID)
				if err != nil {
					logging.LogInfraFailure(ctx, "auth.jwt.user_epoch_lookup_failed", "auth.JWTManager.ValidateToken", "revoke_before", err)
					return nil, ErrAuthInfraFailure
				}
				if issuedBeforeRevoke(claims.IssuedAt, revokeBefore) {
					return nil, ErrInvalidToken
				}
			}
		}
	} else if m.userEpochStore != nil {
		if ctx == nil {
			ctx = logging.RootContext("auth", "validate_token")
		}
		userID := strings.TrimSpace(claims.UserID)
		if userID == "" {
			userID = strings.TrimSpace(claims.Subject)
		}
		if userID != "" {
			revokeBefore, err := m.userEpochStore.RevokeBefore(ctx, userID)
			if err != nil {
				logging.LogInfraFailure(ctx, "auth.jwt.user_epoch_lookup_failed", "auth.JWTManager.ValidateToken", "revoke_before", err)
				return nil, ErrAuthInfraFailure
			}
			if issuedBeforeRevoke(claims.IssuedAt, revokeBefore) {
				return nil, ErrInvalidToken
			}
		}
	}
	if sid := strings.TrimSpace(claims.SessionID); sid != "" && m.revokeStore != nil {
		if ctx == nil {
			ctx = logging.RootContext("auth", "validate_token")
		}
		revoked, err := m.revokeStore.IsRevoked(ctx, sessionRevocationID(sid))
		if err != nil {
			logging.LogInfraFailure(ctx, "auth.jwt.session_revocation_lookup_failed", "auth.JWTManager.ValidateToken", "session_is_revoked", err)
			return nil, ErrAuthInfraFailure
		}
		if revoked {
			return nil, ErrInvalidToken
		}
	}
	normalizeParsedClaims(claims)
	claims.Role = tenant.NormalizeRoleForScope(claims.Role, claims.TenantID)
	return claims, nil
}

// issuedBeforeRevoke reports whether a token predates the user's revoke-before
// instant (zero when none is recorded): tokens issued at or after it stay
// valid, and one without an issue time is refused. iat is compared at its own
// resolution: tokens carry whole seconds (jwt.NewNumericDate), so a token
// minted in the same second right after a revoke reads as earlier than the
// revoke's sub-second instant and must not be refused for it.
func issuedBeforeRevoke(issuedAt *jwt.NumericDate, revokeBefore time.Time) bool {
	if revokeBefore.IsZero() {
		return false
	}
	if issuedAt == nil {
		return true
	}
	cutoff := revokeBefore
	if issuedAt.Nanosecond() == 0 {
		cutoff = revokeBefore.Truncate(time.Second)
	}
	return issuedAt.Before(cutoff)
}

// sessionRevocationID is the revocation-store key of an ended session.
func sessionRevocationID(sessionID string) string {
	return "sid:" + sessionID
}

// RevokeSession invalidates every access token of one sign-in (claims.SessionID),
// leaving the user's other sessions signed in. No-op without a RevocationStore.
func (m *JWTManager) RevokeSession(ctx context.Context, sessionID string) error {
	sessionID = strings.TrimSpace(sessionID)
	if m.revokeStore == nil || sessionID == "" {
		return nil
	}
	if ctx == nil {
		ctx = logging.RootContext("auth", "revoke_session")
	}
	retention := m.expiry
	if retention <= 0 {
		retention = time.Hour
	}
	return m.revokeStore.Revoke(ctx, sessionRevocationID(sessionID), time.Now().Add(retention+time.Minute))
}

// normalizeParsedClaims backfills identity fields that older tokens may only carry
// in registered claims (e.g. sub) so request logs and tenant scope stay consistent.
func normalizeParsedClaims(c *claims.Claims) {
	if c == nil {
		return
	}
	if strings.TrimSpace(c.UserID) == "" {
		if sub := strings.TrimSpace(c.Subject); sub != "" {
			c.UserID = sub
		}
	}
}

// RevokeByJTI records a token as revoked by its JTI until expiresAt.
func (m *JWTManager) RevokeByJTI(ctx context.Context, jti string, expiresAt time.Time) error {
	if m.revokeStore == nil || ctx == nil {
		return fmt.Errorf("token revocation store not configured")
	}
	jti = strings.TrimSpace(jti)
	if jti == "" {
		return fmt.Errorf("jti is required")
	}
	if expiresAt.IsZero() {
		expiresAt = time.Now().Add(m.expiry)
	}
	if err := m.revokeStore.Revoke(ctx, jti, expiresAt); err != nil {
		logging.LogInfraFailure(ctx, "auth.jwt.revoke_failed", "auth.JWTManager.RevokeByJTI", "revoke_store", err)
		return err
	}
	return nil
}

// RevokeToken records the token as revoked until its expiry. Call on logout.
// No-op if RevocationStore is nil or token is invalid/expired.
func (m *JWTManager) RevokeToken(ctx context.Context, tokenString string) error {
	if m.revokeStore == nil || ctx == nil {
		return nil
	}
	token, err := jwt.ParseWithClaims(tokenString, &claims.Claims{}, m.keyFunc)
	if err == nil {
		cl, ok := token.Claims.(*claims.Claims)
		if !ok || cl.ExpiresAt == nil {
			return nil
		}
		return m.revokeStore.Revoke(ctx, tokenRevocationID(cl, tokenString), cl.ExpiresAt.Time)
	}
	// For expired-but-parseable tokens, still add to the revocation list so
	// they cannot be replayed on servers that haven't processed the expiry yet.
	if errors.Is(err, jwt.ErrTokenExpired) && token != nil {
		if cl, ok := token.Claims.(*claims.Claims); ok && cl.ExpiresAt != nil {
			return m.revokeStore.Revoke(ctx, tokenRevocationID(cl, tokenString), cl.ExpiresAt.Time)
		}
	}
	return nil
}

// RevokeUserTokens invalidates every access token currently outstanding for a
// user by recording a per-user revoke-before epoch at the current instant.
// Subsequent ValidateToken calls reject any of the user's tokens issued before
// now; tokens issued from now on (e.g. a fresh login, even within the same
// second) remain valid.
//
// Call this on logout (to revoke all of the user's devices, not just the
// presenting token) and on deactivation/suspension (so the next request from a
// disabled user fails closed). No-op when no UserEpochStore is configured.
func (m *JWTManager) RevokeUserTokens(ctx context.Context, userID string) error {
	if m.userEpochStore == nil || strings.TrimSpace(userID) == "" {
		return nil
	}
	if ctx == nil {
		ctx = logging.RootContext("auth", "revoke_user_tokens")
	}
	now := time.Now()
	// Retain the marker for at least the access-token lifetime so it outlives
	// any token that could have been issued before `now`. Add a small skew
	// margin to tolerate clock differences.
	retention := m.expiry
	if retention <= 0 {
		retention = time.Hour
	}
	expiresAt := now.Add(retention + time.Minute)
	return m.userEpochStore.SetRevokeBefore(ctx, userID, now, expiresAt)
}

// tokenRevocationID returns the JTI claim when present; legacy tokens without
// a JTI fall back to the SHA256 digest of the full token string.
func tokenRevocationID(c *claims.Claims, tokenString string) string {
	if c != nil {
		if jti := strings.TrimSpace(c.ID); jti != "" {
			return jti
		}
	}
	return hashToken(tokenString)
}

// hashToken returns the hex-encoded sha256 digest of a JWT string.
// This is used as the Redis revocation key to avoid storing the full token.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
