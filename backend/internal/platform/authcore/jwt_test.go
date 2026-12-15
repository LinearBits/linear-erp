package authcore

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
)

func TestGenerateAndValidateToken(t *testing.T) {
	mgr := NewJWTManager("test-secret-key", 1*time.Hour)

	token, err := mgr.GenerateTokenFromClaims(AccessClaims("user-123", "tenant-456", "test@example.com", ""))
	if err != nil {
		t.Fatalf("GenerateTokenFromClaims error: %v", err)
	}
	if token == "" {
		t.Fatal("expected non-empty token")
	}

	claims, err := mgr.ValidateToken(context.Background(), token)
	if err != nil {
		t.Fatalf("ValidateToken error: %v", err)
	}
	if claims.UserID != "user-123" {
		t.Errorf("expected UserID=user-123, got %s", claims.UserID)
	}
	if claims.TenantID != "tenant-456" {
		t.Errorf("expected TenantID=tenant-456, got %s", claims.TenantID)
	}
	if claims.Email != "test@example.com" {
		t.Errorf("expected Email=test@example.com, got %s", claims.Email)
	}
}

func TestValidateToken_Expired(t *testing.T) {
	mgr := NewJWTManager("test-secret-key", -1*time.Hour)

	token, err := mgr.GenerateTokenFromClaims(AccessClaims("user-123", "tenant-456", "test@example.com", ""))
	if err != nil {
		t.Fatalf("GenerateTokenFromClaims error: %v", err)
	}

	_, err = mgr.ValidateToken(context.Background(), token)
	if err == nil {
		t.Fatal("expected error for expired token")
	}
}

func TestValidateToken_WrongSecret(t *testing.T) {
	mgr1 := NewJWTManager("secret-one", 1*time.Hour)
	mgr2 := NewJWTManager("secret-two", 1*time.Hour)

	token, err := mgr1.GenerateTokenFromClaims(AccessClaims("user-123", "tenant-456", "test@example.com", ""))
	if err != nil {
		t.Fatalf("GenerateTokenFromClaims error: %v", err)
	}

	_, err = mgr2.ValidateToken(context.Background(), token)
	if err == nil {
		t.Fatal("expected error for token signed with different secret")
	}
}

func TestValidateToken_Garbage(t *testing.T) {
	mgr := NewJWTManager("test-secret-key", 1*time.Hour)

	_, err := mgr.ValidateToken(context.Background(), "not.a.valid.token")
	if err == nil {
		t.Fatal("expected error for garbage token")
	}
}

func TestValidateToken_EmptyString(t *testing.T) {
	mgr := NewJWTManager("test-secret-key", 1*time.Hour)

	_, err := mgr.ValidateToken(context.Background(), "")
	if err == nil {
		t.Fatal("expected error for empty token")
	}
}

func TestValidateToken_BackfillsUserIDFromSubject(t *testing.T) {
	mgr := NewJWTManager("test-secret-key", 1*time.Hour)
	now := time.Now()
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, &claims.Claims{
		TenantID: "tenant-456",
		Email:    "legacy@example.com",
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "user-legacy",
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
		},
	})
	signed, err := mgr.SignToken(token)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	parsed, err := mgr.ValidateToken(context.Background(), signed)
	if err != nil {
		t.Fatalf("ValidateToken error: %v", err)
	}
	if parsed.UserID != "user-legacy" {
		t.Fatalf("expected UserID=user-legacy, got %q", parsed.UserID)
	}
}

// A token without a "kid" header is rejected even when its signature is valid.
func TestValidateToken_RejectsMissingKid(t *testing.T) {
	mgr := NewJWTManager("test-secret-key", 1*time.Hour)
	now := time.Now()
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, &claims.Claims{
		UserID: "user-1",
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
		},
	})
	signed, err := token.SignedString([]byte("test-secret-key"))
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	if _, err := mgr.ValidateToken(context.Background(), signed); err == nil {
		t.Fatal("expected a token without kid to be rejected")
	}
}

func TestJWTManagerHMACRing_rejectsKeyWithoutID(t *testing.T) {
	if _, err := NewJWTManagerHMACRing([]HMACKey{{Secret: "current-secret-at-least-32-bytes-long"}}, 0, time.Hour, nil); err == nil {
		t.Fatal("expected an HMAC key without an id to be rejected")
	}
}

func TestJWTManagerHMACRing_acceptsPreviousKid(t *testing.T) {
	keys := []HMACKey{
		{ID: "v2", Secret: "current-secret-at-least-32-bytes-long"},
		{ID: "v1", Secret: "previous-secret-at-least-32-chars"},
	}
	current, err := NewJWTManagerHMACRing(keys, 0, time.Hour, nil)
	if err != nil {
		t.Fatalf("ring: %v", err)
	}
	legacy, err := NewJWTManagerHMACRing([]HMACKey{{ID: "v1", Secret: keys[1].Secret}}, 0, time.Hour, nil)
	if err != nil {
		t.Fatalf("legacy: %v", err)
	}

	tok, err := legacy.GenerateTokenFromClaims(AccessClaims("u1", "t1", "e@x.com", ""))
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	claims, err := current.ValidateToken(context.Background(), tok)
	if err != nil {
		t.Fatalf("validate with rotation ring: %v", err)
	}
	if claims.UserID != "u1" {
		t.Fatalf("claims: %+v", claims)
	}
}

// Two sign-ins of one user inside the same second carry the same claims and
// timestamps. Without a token id they were the same string, so signing out of
// one (a revocation keyed by the token) also ended the other.
func TestGenerateToken_EachTokenHasItsOwnID(t *testing.T) {
	srv, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis.Run: %v", err)
	}
	t.Cleanup(srv.Close)
	store := NewRedisRevocationStore(redis.NewClient(&redis.Options{Addr: srv.Addr()}))
	mgr := NewJWTManagerWithRevocation("test-secret-key", time.Hour, store)
	ctx := context.Background()

	issue := func() string {
		t.Helper()
		token, err := mgr.GenerateTokenFromClaimsWithTTL(&claims.Claims{
			UserID: "user-1", TenantID: "tenant-1", CompanyID: "company-1", Role: "pos_cashier",
		}, 30*time.Minute)
		if err != nil {
			t.Fatalf("GenerateTokenFromClaimsWithTTL: %v", err)
		}
		return token
	}
	first, second := issue(), issue()
	if first == second {
		t.Fatal("two tokens issued for the same claims are identical")
	}
	parsed, err := mgr.ValidateToken(ctx, first)
	if err != nil {
		t.Fatalf("ValidateToken: %v", err)
	}
	if parsed.ID == "" {
		t.Fatal("issued token carries no jti")
	}

	if err := mgr.RevokeToken(ctx, first); err != nil {
		t.Fatalf("RevokeToken: %v", err)
	}
	if _, err := mgr.ValidateToken(ctx, first); err == nil {
		t.Fatal("revoked token still validates")
	}
	if _, err := mgr.ValidateToken(ctx, second); err != nil {
		t.Fatalf("revoking one token ended the other: %v", err)
	}
}

// A correctly signed token that never expires is refused: every token this
// service issues carries an expiry.
func TestValidateToken_RejectsATokenWithoutExpiry(t *testing.T) {
	mgr := NewJWTManager("test-secret-key", 1*time.Hour)
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, &claims.Claims{
		UserID:           "user-1",
		TenantID:         "tenant-1",
		RegisteredClaims: jwt.RegisteredClaims{IssuedAt: jwt.NewNumericDate(time.Now())},
	})
	signed, err := mgr.SignToken(token)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	if _, err := mgr.ValidateToken(context.Background(), signed); err == nil {
		t.Fatal("a token without an expiry was accepted")
	}
}
