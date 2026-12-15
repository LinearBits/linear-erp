package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestBindDeviceFingerprint_FirstFingerprintStaysBound(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := adminCtx()
	bound, err := svc.BindDevice(ctx, testTenantID, "admin-1", types.BindDeviceRequest{RegisterID: "reg-1", CompanyID: testCompanyID}, "")
	if err != nil {
		t.Fatalf("bind: %v", err)
	}
	scoped := tenant.WithScope(context.Background(), tenant.Scope{TenantID: testTenantID, CompanyID: testCompanyID})
	for _, presented := range []string{"hash-first", "hash-second"} {
		stored, err := svc.store.BindDeviceFingerprint(scoped, testTenantID, bound.DeviceID, presented)
		if err != nil || stored != "hash-first" {
			t.Fatalf("presenting %s: device holds %q, %v; want the first fingerprint", presented, stored, err)
		}
	}
	if err := svc.UnbindDevice(ctx, testTenantID, "", bound.DeviceID); err != nil {
		t.Fatal(err)
	}
	if stored, err := svc.store.BindDeviceFingerprint(scoped, testTenantID, bound.DeviceID, "hash-third"); err != nil || stored != "" {
		t.Fatalf("an unbound device took a fingerprint: %q, %v", stored, err)
	}
}
