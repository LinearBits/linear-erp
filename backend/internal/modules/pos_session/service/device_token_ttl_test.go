package service

import (
	"context"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

type signedDeviceTTLJWT struct{ *stubJWTManager }

func (*signedDeviceTTLJWT) GenerateTokenFromClaimsWithTTL(c *claims.Claims, ttl time.Duration) (string, error) {
	copy := *c
	copy.ID = uuid.NewString()
	now := time.Now()
	copy.IssuedAt = jwt.NewNumericDate(now)
	copy.ExpiresAt = jwt.NewNumericDate(now.Add(ttl))
	return jwt.NewWithClaims(jwt.SigningMethodHS256, &copy).SignedString([]byte("pos-device-lifetime-regression-test"))
}

func (*signedDeviceTTLJWT) ValidateToken(_ context.Context, token string) (*claims.Claims, error) {
	c := &claims.Claims{}
	_, err := jwt.ParseWithClaims(token, c, func(*jwt.Token) (any, error) {
		return []byte("pos-device-lifetime-regression-test"), nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	if err != nil {
		return nil, err
	}
	return c, nil
}

func assertSignedDeviceLifetime(t *testing.T, svc *service, token string, advertised int64, expectedTTL time.Duration) {
	t.Helper()
	c, err := svc.validateDeviceToken(context.Background(), token)
	if err != nil {
		t.Fatalf("signed device token rejected: %v", err)
	}
	if c.ExpiresAt == nil || c.IssuedAt == nil || c.ExpiresAt.Sub(c.IssuedAt.Time) != expectedTTL {
		t.Fatalf("signed lifetime does not enforce the tenant policy: issued=%v expires=%v expected=%s", c.IssuedAt, c.ExpiresAt, expectedTTL)
	}
	if delta := c.ExpiresAt.Unix() - advertised; delta < -1 || delta > 1 {
		t.Fatalf("signed expiry differs from the response: signed=%d advertised=%d", c.ExpiresAt.Unix(), advertised)
	}
	if c.Role != types.RoleDevice || c.TenantID != testTenantID || c.CompanyID != testCompanyID || c.DeviceID == "" || c.UserID != c.DeviceID {
		t.Fatalf("device expiry change lost its trusted identity: %+v", c)
	}
}

func TestDeviceTokenLifetime_SignedExpiryMatchesPolicyAcrossIssuanceAndRenewal(t *testing.T) {
	for _, tt := range []struct {
		name        string
		days        int
		expectedTTL time.Duration
	}{
		{name: "shortened tenant policy", days: 1, expectedTTL: 24 * time.Hour},
		{name: "server default", days: 0, expectedTTL: 7 * 24 * time.Hour},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pool := &scopeCapturingPOSPool{}
			svc, mr := newServiceWithDBForTest(t, pool)
			t.Cleanup(mr.Close)
			t.Cleanup(func() { _ = svc.deps.Redis.Close() })
			svc.deviceTTL = 7 * 24 * time.Hour
			svc.deps.JWT = &signedDeviceTTLJWT{stubJWTManager: newStubJWTManager()}
			cacheLifecycleSecurity(t, svc, types.TenantSecurityConfig{
				TenantID: testTenantID, PairingMode: types.PairingModeAny, DeviceTTLDays: tt.days,
			})
			bound, err := svc.BindDevice(adminCtx(), testTenantID, "admin", types.BindDeviceRequest{RegisterID: "reg-1", CompanyID: testCompanyID}, "")
			if err != nil {
				t.Fatal(err)
			}
			assertSignedDeviceLifetime(t, svc, bound.DeviceToken, bound.ExpiresAt, tt.expectedTTL)
			pool.deviceRow = fingerprintLifecycleRow{deviceRowFor: deviceRowFor{
				id: bound.DeviceID, tenantID: testTenantID, companyID: testCompanyID, registerID: "reg-1",
			}}
			pool.queryScopes = nil
			verified, err := svc.VerifyDevice(context.Background(), bound.DeviceToken, "", nil)
			if err != nil {
				t.Fatal(err)
			}
			assertSignedDeviceLifetime(t, svc, verified.DeviceToken, verified.DeviceExpiresAt, tt.expectedTTL)
			pinHash, err := bcrypt.GenerateFromPassword([]byte("1234"), bcrypt.MinCost)
			if err != nil {
				t.Fatal(err)
			}
			svc.loadPin = func(_ context.Context, till *types.DeviceRecord, userID string) (*types.PinRecord, error) {
				if till.TenantID != testTenantID || till.CompanyID != testCompanyID || userID != "cashier-1" {
					t.Fatalf("PIN renewal lost the terminal scope: %s/%s/%s", till.TenantID, till.CompanyID, userID)
				}
				return &types.PinRecord{UserID: userID, EmployeeID: "emp-1", TenantID: till.TenantID, RoleTier: "cashier", PinHash: string(pinHash)}, nil
			}
			pool.queryScopes = nil
			login, err := svc.CashierLogin(context.Background(), types.CashierLoginRequest{
				DeviceToken: verified.DeviceToken, UserID: "cashier-1", PIN: "1234",
			}, "")
			if err != nil {
				t.Fatal(err)
			}
			assertSignedDeviceLifetime(t, svc, login.DeviceToken, login.DeviceExpiresAt, tt.expectedTTL)
			cashierClaims, err := svc.deps.JWT.ValidateToken(context.Background(), login.SessionToken)
			if err != nil || cashierClaims.Role != types.RoleCashier || cashierClaims.CompanyID != testCompanyID || cashierClaims.ExpiresAt.Sub(cashierClaims.IssuedAt.Time) != svc.sessionTTL {
				t.Fatalf("device lifetime altered the cashier session contract: %+v, %v", cashierClaims, err)
			}
			if cashierClaims.EmployeeID != "emp-1" {
				t.Fatalf("cashier session token must name the acting employee, got %q", cashierClaims.EmployeeID)
			}
			assertCashierRefresh(t, svc, pool, login.DeviceToken, login.SessionToken)
			generated, err := svc.GenerateDeviceLink(adminCtx(), testTenantID, types.DeviceLinkGenerateRequest{
				RegisterID: "reg-1", CompanyID: testCompanyID, Method: types.DeviceLinkMethodNumeric,
			})
			if err != nil {
				t.Fatal(err)
			}
			claimed, err := svc.ClaimDeviceLink(context.Background(), types.DeviceLinkClaimRequest{PairingToken: generated.Display.NumericCode}, "")
			if err != nil {
				t.Fatal(err)
			}
			assertSignedDeviceLifetime(t, svc, claimed.DeviceToken, claimed.ExpiresAt, tt.expectedTTL)
		})
	}
}

// assertCashierRefresh: a live cashier token on its own till is exchanged for
// a fresh one with a full lifetime and the same identity; a dead token, or a
// cashier who may no longer sign in, is refused.
func assertCashierRefresh(t *testing.T, svc *service, pool *scopeCapturingPOSPool, deviceToken, sessionToken string) {
	t.Helper()
	ctx := context.Background()
	pool.queryScopes = nil
	refreshed, err := svc.CashierRefresh(ctx, types.CashierRefreshRequest{DeviceToken: deviceToken, SessionToken: sessionToken}, "")
	if err != nil {
		t.Fatalf("refresh of a live cashier token failed: %v", err)
	}
	c, err := svc.deps.JWT.ValidateToken(ctx, refreshed.SessionToken)
	if err != nil || c.UserID != "cashier-1" || c.EmployeeID != "emp-1" || c.Role != types.RoleCashier ||
		c.TenantID != testTenantID || c.CompanyID != testCompanyID || c.ExpiresAt.Sub(c.IssuedAt.Time) != svc.sessionTTL {
		t.Fatalf("refreshed token lost the cashier identity or lifetime: %+v, %v", c, err)
	}
	if refreshed.RoleTier != "cashier" || refreshed.ExpiresAt < time.Now().Add(svc.sessionTTL-time.Minute).Unix() {
		t.Fatalf("refresh response: %+v", refreshed)
	}
	old, err := svc.deps.JWT.ValidateToken(ctx, sessionToken)
	if err != nil {
		t.Fatal(err)
	}
	if ttl := svc.deps.Redis.TTL(ctx, "jwt:revoked:"+old.ID).Val(); ttl <= 0 || ttl > time.Until(old.ExpiresAt.Time)+time.Second {
		t.Fatalf("the exchanged token must be revoked until its own expiry, revocation ttl %s", ttl)
	}
	if svc.deps.Redis.Exists(ctx, "jwt:revoked:"+c.ID).Val() != 0 {
		t.Fatal("the fresh token must stay live")
	}
	sessionToken = refreshed.SessionToken
	for name, req := range map[string]types.CashierRefreshRequest{
		"no session token": {DeviceToken: deviceToken},
		"forged token":     {DeviceToken: deviceToken, SessionToken: "not-a-jwt"},
		"device token":     {DeviceToken: deviceToken, SessionToken: deviceToken},
		"no device":        {SessionToken: sessionToken},
	} {
		pool.queryScopes = nil
		if _, err := svc.CashierRefresh(ctx, req, ""); apperr.ToCode(err) != apperr.CodeUnauthorized {
			t.Fatalf("%s: refresh must be unauthorized, got %v", name, err)
		}
	}
	loadPin := svc.loadPin
	svc.loadPin = func(context.Context, *types.DeviceRecord, string) (*types.PinRecord, error) { return nil, nil }
	defer func() { svc.loadPin = loadPin }()
	pool.queryScopes = nil
	if _, err := svc.CashierRefresh(ctx, types.CashierRefreshRequest{DeviceToken: deviceToken, SessionToken: sessionToken}, ""); apperr.ToCode(err) != apperr.CodeUnauthorized {
		t.Fatalf("a cashier who may no longer sign in must not refresh, got %v", err)
	}
}
