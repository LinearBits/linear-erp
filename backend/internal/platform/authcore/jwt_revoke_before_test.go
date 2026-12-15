package authcore

import (
	"context"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
)

func TestIssuedBeforeRevokeComparesAtTheTokensResolution(t *testing.T) {
	revoke := time.Date(2026, 12, 10, 9, 0, 0, 700_000_000, time.UTC)
	for _, tc := range []struct {
		name     string
		issuedAt *jwt.NumericDate
		revoked  bool
	}{
		{"no revoke recorded", jwt.NewNumericDate(revoke.Add(-time.Hour)), false},
		{"minted in the revoke's second, after it", jwt.NewNumericDate(revoke.Add(200 * time.Millisecond)), false},
		{"minted the second before", jwt.NewNumericDate(revoke.Add(-time.Second)), true},
		{"sub-second iat before the revoke", &jwt.NumericDate{Time: revoke.Add(-time.Millisecond)}, true},
		{"sub-second iat at the revoke", &jwt.NumericDate{Time: revoke}, false},
		{"no issue time", nil, true},
	} {
		at := revoke
		if tc.name == "no revoke recorded" {
			at = time.Time{}
		}
		if got := issuedBeforeRevoke(tc.issuedAt, at); got != tc.revoked {
			t.Errorf("%s: revoked = %v, want %v", tc.name, got, tc.revoked)
		}
	}
}

func TestRevokeUserTokensKeepsATokenMintedRightAfter(t *testing.T) {
	mgr := NewJWTManager("test-secret-at-least-32-bytes-long", time.Hour)
	sign := func(issued time.Time) string {
		t.Helper()
		token := jwt.NewWithClaims(jwt.SigningMethodHS256, &claims.Claims{
			UserID: "user-1",
			RegisteredClaims: jwt.RegisteredClaims{
				IssuedAt:  jwt.NewNumericDate(issued),
				ExpiresAt: jwt.NewNumericDate(issued.Add(time.Hour)),
			},
		})
		signed, err := mgr.SignToken(token)
		if err != nil {
			t.Fatal(err)
		}
		return signed
	}
	ctx := context.Background()
	old := sign(time.Now().Add(-2 * time.Second))
	if err := mgr.RevokeUserTokens(ctx, "user-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.ValidateToken(ctx, old); err == nil {
		t.Fatal("a token issued before the revoke must be refused")
	}
	if _, err := mgr.ValidateToken(ctx, sign(time.Now())); err != nil {
		t.Fatalf("a token minted right after the revoke must stay valid: %v", err)
	}
}
