package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	authclaims "github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func cacheLifecycleSecurity(t *testing.T, svc *service, cfg types.TenantSecurityConfig) {
	t.Helper()
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.deps.Redis.Set(context.Background(), svc.store.TenantSecurityKey(cfg.TenantID), raw, time.Hour).Err(); err != nil {
		t.Fatal(err)
	}
}

type fingerprintLifecycleRow struct {
	deviceRowFor
	fingerprint string
}

func (r fingerprintLifecycleRow) Scan(dest ...any) error {
	if err := r.deviceRowFor.Scan(dest...); err != nil {
		return err
	}
	*(dest[10].(*string)) = r.fingerprint
	return nil
}

func TestDeviceLifecycle_BindVerifyAndUnbindRevokesRefreshedTokens(t *testing.T) {
	pool := &scopeCapturingPOSPool{}
	svc, mr := newServiceWithDBForTest(t, pool)
	t.Cleanup(mr.Close)
	t.Cleanup(func() { _ = svc.deps.Redis.Close() })
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: testTenantID, CompanyID: "trusted-company", UserID: "admin", Role: "tenant_admin",
	})
	fingerprint := &types.DeviceFingerprint{UserAgent: "POS browser", ScreenWidth: 1920, Platform: "Linux"}
	cacheLifecycleSecurity(t, svc, types.TenantSecurityConfig{
		TenantID: testTenantID, PairingMode: types.PairingModeAny,
		FingerprintRequired: true, AllowedCIDRs: []string{"192.168.0.0/16"}, DeviceTTLDays: 2,
	})
	bound, err := svc.BindDevice(ctx, testTenantID, "admin", types.BindDeviceRequest{
		RegisterID: "reg-1", CompanyID: "forged-company", Fingerprint: fingerprint,
	}, "192.168.1.10")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := svc.validateDeviceToken(ctx, bound.DeviceToken)
	if err != nil || claims.CompanyID != "trusted-company" || claims.DeviceID != bound.DeviceID {
		t.Fatalf("bound token lost trusted company/device scope: %+v, %v", claims, err)
	}
	pool.deviceRow = fingerprintLifecycleRow{
		deviceRowFor: deviceRowFor{id: bound.DeviceID, tenantID: testTenantID, companyID: "trusted-company", registerID: "reg-1"},
		fingerprint:  fingerprint.Hash(),
	}
	verify := func(ip string, fp *types.DeviceFingerprint) (*types.VerifyDeviceResponse, error) {
		pool.queryScopes = nil
		return svc.VerifyDevice(context.Background(), bound.DeviceToken, ip, fp)
	}
	if _, err := verify("10.0.0.1", fingerprint); err == nil {
		t.Fatal("verification allowed an address outside the tenant network")
	}
	if _, err := verify("192.168.1.10", &types.DeviceFingerprint{UserAgent: "different browser"}); err == nil {
		t.Fatal("verification allowed a different terminal fingerprint")
	}
	verified, err := verify("192.168.1.10", fingerprint)
	if err != nil || verified.CompanyID != "trusted-company" || verified.RegisterID != "reg-1" || verified.DeviceToken == bound.DeviceToken {
		t.Fatalf("verification did not renew the same terminal binding: %+v, %v", verified, err)
	}
	if verified.DeviceExpiresAt < time.Now().Add(47*time.Hour).Unix() {
		t.Fatal("renewed response ignored the tenant device lifetime")
	}
	if err := svc.UnbindDevice(ctx, testTenantID, "trusted-company", bound.DeviceID); err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{bound.DeviceToken, verified.DeviceToken} {
		if _, err := svc.validateDeviceToken(context.Background(), token); err == nil {
			t.Fatal("unbind left an outstanding device token valid")
		}
	}
	if mr.Exists(svc.store.DeviceKey(testTenantID, bound.DeviceID)) {
		t.Fatal("unbind left the device cached as active")
	}
}

func TestBindDevice_SecurityPolicyRejectsBeforePersistence(t *testing.T) {
	for _, tt := range []struct {
		name string
		cfg  types.TenantSecurityConfig
		ip   string
		fp   *types.DeviceFingerprint
	}{
		{name: "pairing code only", cfg: types.TenantSecurityConfig{PairingMode: types.PairingModeCodeOnly}},
		{name: "outside network", cfg: types.TenantSecurityConfig{AllowedCIDRs: []string{"10.0.0.0/8"}}, ip: "192.168.1.1"},
		{name: "missing fingerprint", cfg: types.TenantSecurityConfig{FingerprintRequired: true}},
		{name: "empty fingerprint", cfg: types.TenantSecurityConfig{FingerprintRequired: true}, fp: &types.DeviceFingerprint{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pool := &scopeCapturingPOSPool{}
			svc, mr := newServiceWithDBForTest(t, pool)
			t.Cleanup(mr.Close)
			t.Cleanup(func() { _ = svc.deps.Redis.Close() })
			tt.cfg.TenantID = testTenantID
			cacheLifecycleSecurity(t, svc, tt.cfg)
			_, err := svc.BindDevice(adminCtx(), testTenantID, "admin", types.BindDeviceRequest{
				RegisterID: "reg-1", CompanyID: testCompanyID, Fingerprint: tt.fp,
			}, tt.ip)
			if err == nil || len(pool.execScopes) != 0 {
				t.Fatalf("rejected pairing persisted a device: error=%v writes=%d", err, len(pool.execScopes))
			}
		})
	}
}

func TestCashierLogout_RevokesEachCashierRoleAndRetainsPairing(t *testing.T) {
	for _, role := range []string{types.RoleCashier, types.RoleSupervisor, types.RolePosAdmin} {
		t.Run(role, func(t *testing.T) {
			svc, mr := newServiceWithDBForTest(t, &scopeCapturingPOSPool{})
			t.Cleanup(mr.Close)
			t.Cleanup(func() { _ = svc.deps.Redis.Close() })
			ctx := context.Background()
			deviceToken, err := svc.issueDeviceToken(ctx, "device-1", testTenantID, testCompanyID, svc.deviceTTL)
			if err != nil {
				t.Fatal(err)
			}
			cashierToken, err := svc.signSessionToken(&authclaims.Claims{UserID: "user-1", TenantID: testTenantID, CompanyID: testCompanyID, Role: role})
			if err != nil {
				t.Fatal(err)
			}
			claims, err := svc.deps.JWT.ValidateToken(ctx, cashierToken)
			if err != nil {
				t.Fatal(err)
			}
			if err := svc.CashierLogout(ctx, types.CashierLogoutRequest{SessionToken: " " + cashierToken + " "}); err != nil {
				t.Fatal(err)
			}
			key := "jwt:revoked:" + claims.ID
			if !mr.Exists(key) || mr.TTL(key) <= 0 || mr.TTL(key) > svc.sessionTTL {
				t.Fatal("logout did not retain a revocation for the remaining cashier token lifetime")
			}
			if _, err := svc.validateDeviceToken(ctx, deviceToken); err != nil {
				t.Fatalf("cashier logout unpaired the terminal: %v", err)
			}
			if err := svc.CashierLogout(ctx, types.CashierLogoutRequest{SessionToken: deviceToken}); err == nil {
				t.Fatal("device token was accepted as a cashier logout credential")
			}
		})
	}
}

func TestTenantSecurity_RejectsInvalidPolicyWithoutWrites(t *testing.T) {
	pool := &scopeCapturingPOSPool{}
	svc, mr := newServiceWithDBForTest(t, pool)
	t.Cleanup(mr.Close)
	t.Cleanup(func() { _ = svc.deps.Redis.Close() })
	for _, req := range []types.TenantSecurityRequest{
		{PairingMode: "unknown"}, {DeviceTTLDays: -1}, {DeviceTTLDays: 3651}, {AllowedCIDRs: []string{"not-a-network"}},
	} {
		if _, err := svc.UpdateTenantSecurity(adminCtx(), testTenantID, "admin", req); err == nil {
			t.Fatalf("invalid security policy was accepted: %+v", req)
		}
	}
	if len(pool.execScopes) != 0 {
		t.Fatal("invalid security policy reached persistence")
	}
	cfg := types.TenantSecurityConfig{
		TenantID: testTenantID, PairingMode: types.PairingModeCodeOnly, DeviceTTLDays: 7,
		AllowedCIDRs: []string{"10.0.0.0/8"}, FingerprintRequired: true, UpdatedBy: "admin",
		UpdatedAt: time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC),
	}
	cacheLifecycleSecurity(t, svc, cfg)
	got, err := svc.GetTenantSecurity(context.Background(), testTenantID)
	if err != nil || got.PairingMode != "code_only" || got.DeviceTTLDays != 7 || !got.FingerprintRequired ||
		got.UpdatedAt != cfg.UpdatedAt.Unix() || got.UpdatedBy != "admin" || strings.Join(got.AllowedCIDRs, ",") != "10.0.0.0/8" {
		t.Fatalf("security response lost the persisted policy: %+v, %v", got, err)
	}
}
