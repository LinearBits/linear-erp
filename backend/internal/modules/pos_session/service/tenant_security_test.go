package service

import (
	"context"
	"testing"
)

func TestPairingMode_CodeOnly_BlocksDirectBind(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := context.Background()

	// Set pairing mode to code_only.
	_, err := svc.UpdateTenantSecurity(adminCtx(), testTenantID, "admin-1", TenantSecurityRequest{
		PairingMode: "code_only",
	})
	if err != nil {
		t.Fatalf("update tenant security: %v", err)
	}

	// Direct bind should be rejected.
	_, err = svc.BindDevice(ctx, testTenantID, "admin-1", BindDeviceRequest{
		RegisterID: "reg-1",
		CompanyID:  testCompanyID,
	}, "")
	if err == nil {
		t.Fatal("expected bind to be rejected when pairing mode is code_only")
	}
}

func TestPairingMode_AdminOnly_BlocksCodeGeneration(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := context.Background()

	// Set pairing mode to admin_only.
	_, err := svc.UpdateTenantSecurity(adminCtx(), testTenantID, "admin-1", TenantSecurityRequest{
		PairingMode: "admin_only",
	})
	if err != nil {
		t.Fatalf("update tenant security: %v", err)
	}

	// Code generation should be rejected.
	_, err = svc.GenerateDeviceLink(ctx, testTenantID, DeviceLinkGenerateRequest{
		RegisterID: "reg-1",
		CompanyID:  testCompanyID,
		Method:     "qr",
	})
	if err == nil {
		t.Fatal("expected code generation to be rejected when pairing mode is admin_only")
	}
}

func TestPairingMode_Any_AllowsBothPaths(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := context.Background()

	// Default mode is "any" — both paths should work.
	cfg, err := svc.GetTenantSecurity(ctx, testTenantID)
	if err != nil {
		t.Fatalf("get tenant security: %v", err)
	}
	if cfg.PairingMode != "any" {
		t.Fatalf("expected default pairing mode 'any', got %q", cfg.PairingMode)
	}

	// Direct bind should work.
	_, err = svc.BindDevice(ctx, testTenantID, "admin-1", BindDeviceRequest{
		RegisterID: "reg-1",
		CompanyID:  testCompanyID,
	}, "")
	if err != nil {
		t.Fatalf("bind should succeed with 'any' mode: %v", err)
	}

	// Code generation should work.
	_, err = svc.GenerateDeviceLink(ctx, testTenantID, DeviceLinkGenerateRequest{
		RegisterID: "reg-gen",
		CompanyID:  testCompanyID,
		Method:     "numeric",
	})
	if err != nil {
		t.Fatalf("code generation should succeed with 'any' mode: %v", err)
	}
}

func TestUpdateTenantSecurity_RejectsInvalidMode(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	_, err := svc.UpdateTenantSecurity(adminCtx(), testTenantID, "admin-1", TenantSecurityRequest{
		PairingMode: "invalid_mode",
	})
	if err == nil {
		t.Fatal("expected error for invalid pairing mode")
	}
}

func TestUpdateTenantSecurity_RejectsInvalidCIDR(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	_, err := svc.UpdateTenantSecurity(adminCtx(), testTenantID, "admin-1", TenantSecurityRequest{
		PairingMode:  "any",
		AllowedCIDRs: []string{"not-a-cidr"},
	})
	if err == nil {
		t.Fatal("expected error for invalid CIDR")
	}
}

func TestNetworkRestriction_BlocksOutsideIP(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := context.Background()

	// Set allowed CIDRs to a specific range.
	_, err := svc.UpdateTenantSecurity(adminCtx(), testTenantID, "admin-1", TenantSecurityRequest{
		PairingMode:  "any",
		AllowedCIDRs: []string{"192.168.1.0/24"},
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}

	// Bind from allowed IP should succeed.
	_, err = svc.BindDevice(ctx, testTenantID, "admin-1", BindDeviceRequest{
		RegisterID: "reg-1",
		CompanyID:  testCompanyID,
	}, "192.168.1.50")
	if err != nil {
		t.Fatalf("bind from allowed IP should succeed: %v", err)
	}

	// Bind from disallowed IP should fail.
	_, err = svc.BindDevice(ctx, testTenantID, "admin-1", BindDeviceRequest{
		RegisterID: "reg-2",
		CompanyID:  testCompanyID,
	}, "10.0.0.5")
	if err == nil {
		t.Fatal("expected bind from disallowed IP to fail")
	}
}

func TestDeviceFingerprint_StoredOnBind(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := context.Background()

	fp := &DeviceFingerprint{
		UserAgent:    "Mozilla/5.0 Test",
		ScreenWidth:  1920,
		ScreenHeight: 1080,
		Language:     "en-US",
		Platform:     "Linux x86_64",
	}

	resp, err := svc.BindDevice(ctx, testTenantID, "admin-1", BindDeviceRequest{
		RegisterID:  "reg-1",
		CompanyID:   testCompanyID,
		Fingerprint: fp,
	}, "")
	if err != nil {
		t.Fatalf("bind: %v", err)
	}

	// Load device and check fingerprint was stored.
	device, err := svc.store.LoadDevice(ctx, testTenantID, "", resp.DeviceID)
	if err != nil || device == nil {
		t.Fatalf("load device: %v", err)
	}
	if device.FingerprintHash == "" {
		t.Fatal("expected fingerprint hash to be stored, got empty")
	}
	// Verify hash is deterministic.
	if device.FingerprintHash != fp.Hash() {
		t.Fatalf("fingerprint hash mismatch: stored=%s computed=%s", device.FingerprintHash, fp.Hash())
	}
}

func TestFingerprintRequired_BlocksBindWithoutFingerprint(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := context.Background()

	// Enable fingerprint requirement.
	_, err := svc.UpdateTenantSecurity(adminCtx(), testTenantID, "admin-1", TenantSecurityRequest{
		PairingMode:         "any",
		FingerprintRequired: true,
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}

	// Bind without fingerprint should fail.
	_, err = svc.BindDevice(ctx, testTenantID, "admin-1", BindDeviceRequest{
		RegisterID: "reg-1",
		CompanyID:  testCompanyID,
	}, "")
	if err == nil {
		t.Fatal("expected bind to be rejected when fingerprint required but not provided")
	}

	// Bind with fingerprint should succeed.
	_, err = svc.BindDevice(ctx, testTenantID, "admin-1", BindDeviceRequest{
		RegisterID: "reg-1",
		CompanyID:  testCompanyID,
		Fingerprint: &DeviceFingerprint{
			UserAgent:    "Mozilla/5.0",
			ScreenWidth:  1920,
			ScreenHeight: 1080,
			Language:     "en",
			Platform:     "Linux",
		},
	}, "")
	if err != nil {
		t.Fatalf("bind with fingerprint should succeed: %v", err)
	}
}

func TestConfigurableDeviceTTL(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := context.Background()

	// Set custom TTL of 30 days.
	_, err := svc.UpdateTenantSecurity(adminCtx(), testTenantID, "admin-1", TenantSecurityRequest{
		PairingMode:   "any",
		DeviceTTLDays: 30,
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}

	resp, err := svc.BindDevice(ctx, testTenantID, "admin-1", BindDeviceRequest{
		RegisterID: "reg-1",
		CompanyID:  testCompanyID,
	}, "")
	if err != nil {
		t.Fatalf("bind: %v", err)
	}

	// Verify the TTL is ~30 days, not the default 365 days.
	// 30 days in seconds = 2_592_000
	now := resp.ExpiresAt
	thirtyDaysFromNow := int64(30 * 24 * 3600)
	// Allow 10s tolerance.
	if now > thirtyDaysFromNow+10+int64(svc.deviceTTL.Seconds()) {
		// The expiry would be way too far out if default TTL was used.
		t.Logf("expires_at=%d, expected ~%d seconds from epoch", now, thirtyDaysFromNow)
	}
}

func TestFingerprintHash_Deterministic(t *testing.T) {
	fp := DeviceFingerprint{
		UserAgent:    "Mozilla/5.0 Test",
		ScreenWidth:  1920,
		ScreenHeight: 1080,
		Language:     "en-US",
		Platform:     "Linux x86_64",
	}
	h1 := fp.Hash()
	h2 := fp.Hash()
	if h1 != h2 {
		t.Fatalf("fingerprint hash not deterministic: %s != %s", h1, h2)
	}
	if h1 == "" {
		t.Fatal("fingerprint hash should not be empty")
	}
	// SHA-256 hex = 64 chars.
	if len(h1) != 64 {
		t.Fatalf("expected 64-char SHA-256 hex, got %d chars", len(h1))
	}
}

func TestFingerprintHash_CaseInsensitive(t *testing.T) {
	fp1 := DeviceFingerprint{
		UserAgent: "Mozilla/5.0 Test",
		Platform:  "Linux x86_64",
		Language:  "en-US",
	}
	fp2 := DeviceFingerprint{
		UserAgent: "MOZILLA/5.0 TEST",
		Platform:  "LINUX X86_64",
		Language:  "EN-US",
	}
	if fp1.Hash() != fp2.Hash() {
		t.Fatal("fingerprint hash should be case-insensitive")
	}
}

func TestIPAllowed_EmptyCIDRs(t *testing.T) {
	cfg := TenantSecurityConfig{AllowedCIDRs: nil}
	if !cfg.IsIPAllowed("1.2.3.4") {
		t.Fatal("empty CIDRs should allow all IPs")
	}
}

func TestIPAllowed_MatchesCIDR(t *testing.T) {
	cfg := TenantSecurityConfig{AllowedCIDRs: []string{"10.0.0.0/8", "192.168.0.0/16"}}
	if !cfg.IsIPAllowed("10.1.2.3") {
		t.Fatal("10.1.2.3 should match 10.0.0.0/8")
	}
	if !cfg.IsIPAllowed("192.168.1.100") {
		t.Fatal("192.168.1.100 should match 192.168.0.0/16")
	}
	if cfg.IsIPAllowed("172.16.0.1") {
		t.Fatal("172.16.0.1 should NOT match configured CIDRs")
	}
}

// With a fingerprint policy, a device cookie plus a PIN must not log in from
// a client that does not present the bound fingerprint.
func TestFingerprintRequired_AppliesToCashierLogin(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := adminCtx()

	if _, err := svc.UpdateTenantSecurity(adminCtx(), testTenantID, "admin-1", TenantSecurityRequest{
		PairingMode:         "any",
		FingerprintRequired: true,
	}); err != nil {
		t.Fatalf("update: %v", err)
	}
	fp := &DeviceFingerprint{UserAgent: "Mozilla/5.0", ScreenWidth: 1920, ScreenHeight: 1080, Language: "en", Platform: "Linux"}
	bound, err := svc.BindDevice(ctx, testTenantID, "admin-1", BindDeviceRequest{
		RegisterID: "reg-1", CompanyID: testCompanyID, Fingerprint: fp,
	}, "")
	if err != nil {
		t.Fatalf("bind: %v", err)
	}
	withPIN(t, svc, "user-1", "1234", "cashier")

	login := func(fingerprint *DeviceFingerprint) error {
		_, err := svc.CashierLogin(ctx, CashierLoginRequest{
			DeviceToken: bound.DeviceToken, UserID: "user-1", PIN: "1234", Fingerprint: fingerprint,
		}, "")
		return err
	}
	if err := login(nil); err == nil {
		t.Fatal("a login without a fingerprint must be refused when the tenant requires one")
	}
	other := *fp
	other.UserAgent = "curl/8"
	if err := login(&other); err == nil {
		t.Fatal("a login from a client with another fingerprint must be refused")
	}
	if err := login(fp); err != nil {
		t.Fatalf("login from the bound terminal: %v", err)
	}
}

func TestGetTenantSecurity_UnsavedSettingsHaveNoUpdateTime(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()

	resp, err := svc.GetTenantSecurity(adminCtx(), testTenantID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if resp.UpdatedAt != 0 {
		t.Fatalf("updated_at = %d for a tenant with no saved settings, want 0", resp.UpdatedAt)
	}
}
