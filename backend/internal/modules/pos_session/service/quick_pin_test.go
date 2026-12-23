package service

import (
	"context"
	"errors"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	platformidentity "github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/secretbox"
)

type quickPinStaffFake struct {
	byFP map[string]string
}

func (f *quickPinStaffFake) TillStaff(context.Context, plugincaps.TillStaffQuery) ([]plugincaps.TillStaffRecord, error) {
	return nil, nil
}

func (f *quickPinStaffFake) UserIDByBadge(context.Context, string, string, string) (string, error) {
	return "", nil
}

func (f *quickPinStaffFake) UserIDByPINFingerprint(_ context.Context, tenantID, companyID string, fps []string) (string, error) {
	for _, fp := range fps {
		if userID := f.byFP[tenantID+"|"+companyID+"|"+fp]; userID != "" {
			return userID, nil
		}
	}
	return "", nil
}

func (f *quickPinStaffFake) RecordTillSignIn(context.Context, string, string) error { return nil }

func TestCashierLogin_QuickPinOnly(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()

	key := secretbox.DeriveKey([]byte("0123456789abcdef0123456789abcdef"), platformidentity.PINFingerprintPurpose)
	svc.pinFingerprintKeys = [][]byte{key}

	pinHash, err := bcrypt.GenerateFromPassword([]byte("4821"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash pin: %v", err)
	}
	fp := platformidentity.PINFingerprint(key, testTenantID, "4821")
	svc.store.Staff = func(context.Context) (plugincaps.HRTillStaffPort, bool, error) {
		return &quickPinStaffFake{
			byFP: map[string]string{
				testTenantID + "|" + testCompanyID + "|" + fp: "cashier-1",
			},
		}, true, nil
	}
	svc.loadPin = func(_ context.Context, till *types.DeviceRecord, userID string) (*types.PinRecord, error) {
		if userID != "cashier-1" {
			return nil, nil
		}
		return &types.PinRecord{
			UserID:     "cashier-1",
			EmployeeID: "emp-1",
			TenantID:   till.TenantID,
			RoleTier:   "cashier",
			PinHash:    string(pinHash),
		}, nil
	}

	bind, err := svc.BindDevice(adminCtx(), testTenantID, "admin-1", types.BindDeviceRequest{
		RegisterID: "reg-1",
		CompanyID:  testCompanyID,
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("bind device: %v", err)
	}

	resp, err := svc.CashierLogin(context.Background(), types.CashierLoginRequest{
		DeviceToken: bind.DeviceToken,
		PIN:         "4821",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("quick pin login failed: %v", err)
	}
	if resp.UserID != "cashier-1" || resp.SessionToken == "" {
		t.Fatalf("unexpected login response: %+v", resp)
	}

	// Wrong PINs should fail and eventually trigger the device lockout.
	for i := 0; i < 6; i++ {
		_, err = svc.CashierLogin(context.Background(), types.CashierLoginRequest{
			DeviceToken: bind.DeviceToken,
			PIN:         "9999",
		}, "127.0.0.1")
		if err == nil {
			t.Fatalf("expected wrong PIN error on attempt %d", i+1)
		}
		if errors.Is(err, types.ErrLockedOut) {
			return
		}
	}
	t.Fatalf("expected device lockout after repeated wrong quick PIN attempts, last err: %v", err)
}

func TestCashierLogin_QuickPinDisabledWithoutKey(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	svc.pinFingerprintKeys = nil

	bind, err := svc.BindDevice(adminCtx(), testTenantID, "admin-1", types.BindDeviceRequest{
		RegisterID: "reg-1",
		CompanyID:  testCompanyID,
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("bind device: %v", err)
	}
	_, err = svc.CashierLogin(context.Background(), types.CashierLoginRequest{
		DeviceToken: bind.DeviceToken,
		PIN:         "4821",
	}, "127.0.0.1")
	if err == nil {
		t.Fatal("expected error when quick PIN key is unset")
	}
}

// A PIN-only sign-in proves nothing about the wrong PINs typed before it. When
// it cleared the till's count, a cashier could guess, sign in with their own
// PIN and guess again without end.
func TestCashierLogin_QuickPinSuccessKeepsEarlierWrongGuesses(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	signIn := quickPinTill(t, svc)

	for i := 1; i < maxAttemptsBeforeLk; i++ {
		if err := signIn("9999"); err == nil || errors.Is(err, types.ErrLockedOut) {
			t.Fatalf("wrong PIN %d: got %v, want a refused PIN", i, err)
		}
	}
	if err := signIn("4821"); err != nil {
		t.Fatalf("own PIN under the limit: %v", err)
	}
	if err := signIn("9999"); err == nil || errors.Is(err, types.ErrLockedOut) {
		t.Fatalf("last wrong PIN under the limit: got %v, want a refused PIN", err)
	}
	if err := signIn("9999"); !errors.Is(err, types.ErrLockedOut) {
		t.Fatalf("wrong PIN past the limit: got %v, want the till locked out", err)
	}
	if err := signIn("4821"); !errors.Is(err, types.ErrLockedOut) {
		t.Fatalf("own PIN on a locked till: got %v, want the till locked out", err)
	}
}

// Staff change all day at a shared till: right PINs must not use up its limit.
func TestCashierLogin_QuickPinSuccessesDoNotLockTheTill(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	signIn := quickPinTill(t, svc)

	for i := 1; i <= 3*maxAttemptsBeforeLk; i++ {
		if err := signIn("4821"); err != nil {
			t.Fatalf("sign-in %d: %v", i, err)
		}
	}
}

// quickPinTill pairs a till where cashier-1 holds PIN 4821 and returns a
// PIN-only sign-in at it.
func quickPinTill(t *testing.T, svc *service) func(pin string) error {
	t.Helper()
	svc.pinFingerprintKeys = secretbox.DeriveKeys([]byte("0123456789abcdef0123456789abcdef"), nil, platformidentity.PINFingerprintPurpose)
	pinHash, err := bcrypt.GenerateFromPassword([]byte("4821"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash pin: %v", err)
	}
	fp := platformidentity.PINFingerprint(svc.pinFingerprintKeys[0], testTenantID, "4821")
	svc.store.Staff = func(context.Context) (plugincaps.HRTillStaffPort, bool, error) {
		return &quickPinStaffFake{byFP: map[string]string{testTenantID + "|" + testCompanyID + "|" + fp: "cashier-1"}}, true, nil
	}
	svc.loadPin = func(_ context.Context, till *types.DeviceRecord, userID string) (*types.PinRecord, error) {
		if userID != "cashier-1" {
			return nil, nil
		}
		return &types.PinRecord{UserID: userID, EmployeeID: "emp-1", TenantID: till.TenantID, RoleTier: "cashier", PinHash: string(pinHash)}, nil
	}
	bind, err := svc.BindDevice(adminCtx(), testTenantID, "admin-1", types.BindDeviceRequest{
		RegisterID: "reg-1",
		CompanyID:  testCompanyID,
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("bind device: %v", err)
	}
	return func(pin string) error {
		_, err := svc.CashierLogin(context.Background(), types.CashierLoginRequest{DeviceToken: bind.DeviceToken, PIN: pin}, "127.0.0.1")
		return err
	}
}

// A PIN set before the server key was replaced still opens the till while the
// old key is listed as a previous one, and no longer once it is not.
func TestCashierLogin_QuickPinKeepsWorkingWhileTheKeyIsReplaced(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	signIn := quickPinTill(t, svc)
	oldKey, newKey := []byte("0123456789abcdef0123456789abcdef"), []byte("fedcba9876543210fedcba9876543210")

	svc.pinFingerprintKeys = secretbox.DeriveKeys(newKey, [][]byte{oldKey}, platformidentity.PINFingerprintPurpose)
	if err := signIn("4821"); err != nil {
		t.Fatalf("a PIN stored under the previous key: %v", err)
	}
	if err := signIn("9999"); err == nil {
		t.Fatal("a wrong PIN was accepted")
	}
	svc.pinFingerprintKeys = secretbox.DeriveKeys(newKey, nil, platformidentity.PINFingerprintPurpose)
	if err := signIn("4821"); err == nil {
		t.Fatal("a PIN under a key the server no longer has was accepted")
	}
}
