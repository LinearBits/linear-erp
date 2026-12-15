package authcore

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var (
	ErrInvalidToken     = errors.New("invalid or expired token")
	ErrMissingToken     = errors.New("missing authorization token")
	ErrAuthInfraFailure = errors.New("auth infrastructure unavailable")
)

// Claims is now imported from github.com/LinearBits/linear-erp/internal/platform/auth/claims
type Claims = claims.Claims

type jwtKeyMaterial struct {
	id     string
	secret []byte
}

// JWTManager handles token generation and validation using HS256 symmetric
// signing. It is safe for concurrent use. Optional RevocationStore enables
// token revocation (e.g. logout) until token expiry.
// Every token carries a "kid" header naming its key; validation rejects tokens
// without one, and a key ring accepts any known key for zero-downtime rotation.
type JWTManager struct {
	keys          []jwtKeyMaterial
	signingIdx    int
	signingKeyID  string
	signingSecret []byte
	rsaKeys       []rsaKeyMaterial
	signingRSAIdx int
	signingMethod jwt.SigningMethod
	expiry        time.Duration
	revokeStore   RevocationStore
	// userEpochStore records, per user, the instant before which all access
	// tokens are considered revoked. ValidateToken rejects any token whose
	// IssuedAt is before the user's recorded epoch (see issuedBeforeRevoke). This lets logout
	// and deactivation invalidate every outstanding access token for a user
	// (not just the presenting one) without enumerating token IDs.
	userEpochStore UserEpochStore
}

// UserEpochStore records a per-user "revoke-before" instant so that all access
// tokens issued before that instant fail validation. A durable
// implementation (e.g. Redis with TTL) should be wired in production; the
// JWTManager falls back to an in-process store when none is provided so the
// mechanism is always active for single-instance deployments.
type UserEpochStore interface {
	// SetRevokeBefore records that all of the user's tokens issued before `at`
	// are revoked. expiresAt bounds how long the marker must be retained
	// (typically the maximum access-token lifetime); after it, no live token
	// could predate `at`.
	SetRevokeBefore(ctx context.Context, userID string, at time.Time, expiresAt time.Time) error
	// RevokeBefore returns the recorded revoke-before instant for the user, or
	// the zero time when none is set.
	RevokeBefore(ctx context.Context, userID string) (time.Time, error)
}

// inMemoryUserEpochStore is the default UserEpochStore. It is safe for
// concurrent use and prunes entries lazily once their retention window passes.
// It is process-local: in a multi-instance deployment a durable shared store
// (Redis) should be injected instead.
type inMemoryUserEpochStore struct {
	entries sync.Map // userID -> epochEntry
}

type epochEntry struct {
	revokeBefore time.Time
	expiresAt    time.Time
}

func (s *inMemoryUserEpochStore) SetRevokeBefore(_ context.Context, userID string, at, expiresAt time.Time) error {
	if userID == "" {
		return nil
	}
	s.entries.Store(userID, epochEntry{revokeBefore: at, expiresAt: expiresAt})
	return nil
}

func (s *inMemoryUserEpochStore) RevokeBefore(_ context.Context, userID string) (time.Time, error) {
	if userID == "" {
		return time.Time{}, nil
	}
	v, ok := s.entries.Load(userID)
	if !ok {
		return time.Time{}, nil
	}
	e, ok := v.(epochEntry)
	if !ok {
		return time.Time{}, nil
	}
	if !e.expiresAt.IsZero() && time.Now().After(e.expiresAt) {
		s.entries.Delete(userID)
		return time.Time{}, nil
	}
	return e.revokeBefore, nil
}

// singleHMACKeyID is the "kid" for managers built from one HMAC secret.
const singleHMACKeyID = "current"

// HMACKey is one symmetric signing key in a rotation ring.
type HMACKey struct {
	ID     string
	Secret string
}

// NewJWTManager creates a [JWTManager] with the given HMAC secret and default
// token lifetime, with in-process revocation only. Production and staging use
// RS256 (see the app wiring), so this is the local single-key mode.
func NewJWTManager(secret string, expiry time.Duration) *JWTManager {
	return &JWTManager{
		keys:           []jwtKeyMaterial{{id: singleHMACKeyID, secret: []byte(secret)}},
		signingIdx:     0,
		signingKeyID:   singleHMACKeyID,
		signingSecret:  []byte(secret),
		signingMethod:  jwt.SigningMethodHS256,
		expiry:         expiry,
		userEpochStore: resolveUserEpochStore(nil),
	}
}

// resolveUserEpochStore returns the durable store when the configured
// RevocationStore also satisfies UserEpochStore, otherwise the in-process
// default so per-user token revocation is always available.
func resolveUserEpochStore(store RevocationStore) UserEpochStore {
	if es, ok := store.(UserEpochStore); ok && es != nil {
		return es
	}
	return &inMemoryUserEpochStore{}
}

// NewJWTManagerWithRevocation creates a [JWTManager] that checks revoked tokens
// (e.g. Redis blocklist) during ValidateToken and supports RevokeToken.
func NewJWTManagerWithRevocation(secret string, expiry time.Duration, store RevocationStore) *JWTManager {
	return &JWTManager{
		keys:           []jwtKeyMaterial{{id: singleHMACKeyID, secret: []byte(secret)}},
		signingIdx:     0,
		signingKeyID:   singleHMACKeyID,
		signingSecret:  []byte(secret),
		signingMethod:  jwt.SigningMethodHS256,
		expiry:         expiry,
		revokeStore:    store,
		userEpochStore: resolveUserEpochStore(store),
	}
}

// NewJWTManagerHMACRing builds a manager from ordered verification keys.
// signingIndex selects which key signs new tokens (typically 0 = newest secret).
// Every key needs a non-empty ID, which is written to the token's "kid" header.
func NewJWTManagerHMACRing(
	keys []HMACKey,
	signingIndex int,
	expiry time.Duration,
	store RevocationStore,
) (*JWTManager, error) {
	if len(keys) == 0 {
		return nil, fmt.Errorf("jwt: at least one HMAC key is required")
	}
	if signingIndex < 0 || signingIndex >= len(keys) {
		return nil, fmt.Errorf("jwt: signing index out of range")
	}
	mat := make([]jwtKeyMaterial, 0, len(keys))
	ids := make(map[string]struct{})
	filteredSigningIdx := -1
	for origIdx, k := range keys {
		if k.Secret == "" {
			continue
		}
		if k.ID == "" {
			return nil, fmt.Errorf("jwt: HMAC key at index %d has no key id", origIdx)
		}
		if _, dup := ids[k.ID]; dup {
			return nil, fmt.Errorf("jwt: duplicate key id %q", k.ID)
		}
		ids[k.ID] = struct{}{}
		if origIdx == signingIndex {
			filteredSigningIdx = len(mat)
		}
		mat = append(mat, jwtKeyMaterial{id: k.ID, secret: []byte(k.Secret)})
	}
	if len(mat) == 0 {
		return nil, fmt.Errorf("jwt: no non-empty secrets")
	}
	if filteredSigningIdx < 0 {
		return nil, fmt.Errorf("jwt: signing key at index %d has an empty secret", signingIndex)
	}
	sign := mat[filteredSigningIdx]
	return &JWTManager{
		keys:           mat,
		signingIdx:     filteredSigningIdx,
		signingKeyID:   sign.id,
		signingSecret:  sign.secret,
		signingMethod:  jwt.SigningMethodHS256,
		expiry:         expiry,
		revokeStore:    store,
		userEpochStore: resolveUserEpochStore(store),
	}, nil
}

func (m *JWTManager) keyFunc(t *jwt.Token) (any, error) {
	if len(m.rsaKeys) > 0 {
		return m.rsaKeyFunc(t)
	}
	if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
		return nil, ErrInvalidToken
	}
	kid, _ := t.Header["kid"].(string)
	if kid == "" {
		return nil, ErrInvalidToken
	}
	for _, k := range m.keys {
		if k.id == kid {
			return k.secret, nil
		}
	}
	return nil, ErrInvalidToken
}

// AccessClaims builds standard access-token claims with role normalization.
func AccessClaims(userID, tenantID, email, role string) *claims.Claims {
	return &claims.Claims{
		UserID:   userID,
		TenantID: tenantID,
		Email:    email,
		Role:     tenant.NormalizeRoleForScope(role, tenantID),
	}
}

// GenerateTokenFromClaims creates a signed JWT from a fully populated Claims
// struct. Use this when issuing enriched tokens that carry company scope,
// role inheritance, employee identity, and permissions hash.
func (m *JWTManager) GenerateTokenFromClaims(c *claims.Claims) (string, error) {
	return m.GenerateTokenFromClaimsWithTTL(c, 0)
}

// GenerateTokenFromClaimsWithTTL is GenerateTokenFromClaims with an explicit
// lifetime. A ttl <= 0 falls back to the manager's configured expiry. Use this
// for tokens whose lifetime must differ from the default user-session expiry —
// e.g. long-lived POS device tokens, short POS cashier-session tokens, and
// very short step-up action tokens.
func (m *JWTManager) GenerateTokenFromClaimsWithTTL(c *claims.Claims, ttl time.Duration) (string, error) {
	now := time.Now()
	c.Role = tenant.NormalizeRoleForScope(c.Role, c.TenantID)
	if strings.TrimSpace(c.ID) == "" {
		c.ID = uuid.New().String()
	}
	exp := m.expiry
	if ttl > 0 {
		exp = ttl
	}
	// The id is carried over: this assignment replaces every registered
	// claim, and without it no token had a jti, so two tokens issued to one
	// user in the same second were the same string.
	c.RegisteredClaims = jwt.RegisteredClaims{
		ID:        c.ID,
		Subject:   c.UserID,
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(exp)),
	}
	method := m.signingMethod
	if method == nil {
		method = jwt.SigningMethodHS256
	}
	token := jwt.NewWithClaims(method, c)
	token.Header["kid"] = m.signingKeyID
	if len(m.rsaKeys) > 0 && m.signingRSAIdx >= 0 && m.signingRSAIdx < len(m.rsaKeys) {
		return token.SignedString(m.rsaKeys[m.signingRSAIdx].privateKey)
	}
	return token.SignedString(m.signingSecret)
}

// GenerateTokenWithTTL builds access-token claims and signs with an explicit lifetime.
func (m *JWTManager) GenerateTokenWithTTL(userID, tenantID, email, role string, ttl time.Duration) (string, error) {
	role = tenant.NormalizeRoleForScope(role, tenantID)
	c := claims.Claims{
		UserID:   userID,
		TenantID: tenantID,
		Email:    email,
		Role:     role,
	}
	return m.GenerateTokenFromClaimsWithTTL(&c, ttl)
}

// SignToken signs a pre-built *jwt.Token using the manager's active HMAC secret.
// Use this when you need to sign custom claims types without encoding them into
// the standard Claims struct.
func (m *JWTManager) SignToken(token *jwt.Token) (string, error) {
	token.Header["kid"] = m.signingKeyID
	if len(m.rsaKeys) > 0 && m.signingRSAIdx >= 0 && m.signingRSAIdx < len(m.rsaKeys) {
		return token.SignedString(m.rsaKeys[m.signingRSAIdx].privateKey)
	}
	return token.SignedString(m.signingSecret)
}
