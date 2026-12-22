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

func (f *quickPinStaffFake) UserIDByPINFingerprint(_ context.Context, tenantID, companyID, fp string) (string, error) {
	return f.byFP[tenantID+"|"+companyID+"|"+fp], nil
}

func (f *quickPinStaffFake) RecordTillSignIn(context.Context, string, string) error { return nil }

func TestCashierLogin_QuickPinOnly(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()

	key := secretbox.DeriveKey([]byte("0123456789abcdef0123456789abcdef"), platformidentity.PINFingerprintPurpose)
	svc.pinFingerprintKey = key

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
	svc.loadPin = func(_ context.Context, tenantID, companyID, userID string) (*types.PinRecord, error) {
		if userID != "cashier-1" {
			return nil, nil
		}
		return &types.PinRecord{
			UserID:     "cashier-1",
			EmployeeID: "emp-1",
			TenantID:   tenantID,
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
	svc.pinFingerprintKey = nil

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
