package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/pos_session/repository"
	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestGenerateDeviceLink_NumericRequiresRegisterAndMethod(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := context.Background()

	if _, err := svc.GenerateDeviceLink(ctx, testTenantID, DeviceLinkGenerateRequest{Method: DeviceLinkMethodNumeric}); err == nil {
		t.Fatal("expected error when register_id missing")
	}
	if _, err := svc.GenerateDeviceLink(ctx, testTenantID, DeviceLinkGenerateRequest{RegisterID: "reg-1"}); err == nil {
		t.Fatal("expected error when method missing")
	}
	if _, err := svc.GenerateDeviceLink(ctx, "", DeviceLinkGenerateRequest{RegisterID: "reg-1", Method: DeviceLinkMethodQR}); err == nil {
		t.Fatal("expected error when tenant scope missing")
	}
}

func TestGenerateAndClaimDeviceLink_NumericRoundTrip(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := context.Background()

	gen, err := svc.GenerateDeviceLink(ctx, testTenantID, DeviceLinkGenerateRequest{
		RegisterID:   "reg-1",
		CompanyID:    testCompanyID,
		RegisterName: "Front Counter",
		Method:       DeviceLinkMethodNumeric,
		Label:        "Counter 1",
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if gen.Display.NumericCode == "" || len(gen.Display.NumericCode) != numericCodeLen {
		t.Fatalf("unexpected numeric code: %+v", gen.Display)
	}
	if gen.PairingToken == "" || len(gen.PairingToken) != pairingTokenLen*2 {
		t.Fatalf("unexpected pairing token: %s", gen.PairingToken)
	}
	// The countdown must not depend on the back-office PC's clock.
	if gen.ExpiresInSeconds <= 0 || gen.ExpiresInSeconds > int64(time.Until(time.UnixMilli(gen.ExpiresAt)).Seconds())+1 {
		t.Fatalf("expires_in_seconds = %d for a code expiring at %v", gen.ExpiresInSeconds, time.UnixMilli(gen.ExpiresAt))
	}

	// Claim with the short numeric code (what a cashier types in).
	claim, err := svc.ClaimDeviceLink(ctx, DeviceLinkClaimRequest{PairingToken: gen.Display.NumericCode}, "127.0.0.1")
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if claim.DeviceID == "" || claim.DeviceToken == "" {
		t.Fatalf("claim response missing fields: %+v", claim)
	}
	if claim.RegisterID != "reg-1" || claim.TenantID != testTenantID || claim.CompanyID != testCompanyID {
		t.Fatalf("claim returned wrong scope: %+v", claim)
	}
	if claim.Label != "Counter 1" {
		t.Fatalf("label not propagated, got %q", claim.Label)
	}
	if claim.RegisterName != "Front Counter" {
		t.Fatalf("register_name not propagated, got %q", claim.RegisterName)
	}

	// Replay must fail — link is single-use.
	if _, err := svc.ClaimDeviceLink(ctx, DeviceLinkClaimRequest{PairingToken: gen.PairingToken}, "127.0.0.1"); err == nil {
		t.Fatal("expected replay to fail")
	}
}

func TestClaimDeviceLink_StripsNfcPrefix(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := context.Background()

	gen, err := svc.GenerateDeviceLink(ctx, testTenantID, DeviceLinkGenerateRequest{
		RegisterID: "reg-1",
		CompanyID:  testCompanyID,
		Method:     DeviceLinkMethodNFC,
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if !strings.HasPrefix(gen.Display.NfcPayload, "lb-pair:") {
		t.Fatalf("nfc payload should be lb-pair: prefixed, got %q", gen.Display.NfcPayload)
	}
	// Terminals that read the NFC tag pass the whole "lb-pair:<token>" string.
	if _, err := svc.ClaimDeviceLink(ctx, DeviceLinkClaimRequest{PairingToken: gen.Display.NfcPayload}, "127.0.0.1"); err != nil {
		t.Fatalf("claim with lb-pair prefix: %v", err)
	}
}

func TestClaimDeviceLink_DeviceTokenWorksForCashierLogin(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := adminCtx()

	gen, err := svc.GenerateDeviceLink(ctx, testTenantID, DeviceLinkGenerateRequest{
		RegisterID: "reg-7",
		CompanyID:  testCompanyID,
		Method:     DeviceLinkMethodQR,
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	claim, err := svc.ClaimDeviceLink(ctx, DeviceLinkClaimRequest{PairingToken: gen.PairingToken}, "127.0.0.1")
	if err != nil {
		t.Fatalf("claim: %v", err)
	}

	// Enroll a PIN, then ensure cashier-login accepts the device token issued by the claim.
	withPIN(t, svc, "user-1", "1234", "cashier")
	resp, err := svc.CashierLogin(ctx, CashierLoginRequest{
		DeviceToken: claim.DeviceToken,
		UserID:      "user-1",
		PIN:         "1234",
	}, "")
	if err != nil {
		t.Fatalf("cashier login with claimed device token: %v", err)
	}
	if resp.RegisterID != "reg-7" {
		t.Fatalf("session register mismatch: got %s want reg-7", resp.RegisterID)
	}
}

func TestRevokeDeviceLink_InvalidatesPendingLink(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := context.Background()

	gen, err := svc.GenerateDeviceLink(ctx, testTenantID, DeviceLinkGenerateRequest{
		RegisterID: "reg-1",
		CompanyID:  testCompanyID,
		Method:     DeviceLinkMethodNumeric,
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if err := svc.RevokeDeviceLink(ctx, testTenantID, DeviceLinkRevokeRequest{LinkID: gen.LinkID}); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if _, err := svc.ClaimDeviceLink(ctx, DeviceLinkClaimRequest{PairingToken: gen.PairingToken}, "127.0.0.1"); err == nil {
		t.Fatal("expected claim after revoke to fail")
	}
	if err := svc.RevokeDeviceLink(ctx, testTenantID, DeviceLinkRevokeRequest{LinkID: gen.LinkID}); err == nil {
		t.Fatal("expected second revoke to report not found")
	}
}

func TestClaimDeviceLink_ExpiredLinkIsRejected(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := context.Background()

	gen, err := svc.GenerateDeviceLink(ctx, testTenantID, DeviceLinkGenerateRequest{
		RegisterID: "reg-1",
		CompanyID:  testCompanyID,
		Method:     DeviceLinkMethodQR,
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	// Use miniredis FastForward to expire the link (linkTTL = 5 min).
	mr.FastForward(linkTTL + time.Minute)

	if _, err := svc.ClaimDeviceLink(ctx, DeviceLinkClaimRequest{PairingToken: gen.PairingToken}, "127.0.0.1"); err == nil {
		t.Fatal("expected expired claim to fail")
	}
}

func TestGetDeviceLinkStatus_PendingThenClaimedThenExpired(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := context.Background()

	gen, err := svc.GenerateDeviceLink(ctx, testTenantID, DeviceLinkGenerateRequest{
		RegisterID: "reg-42",
		CompanyID:  testCompanyID,
		Method:     DeviceLinkMethodQR,
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}

	// Pending right after issue.
	st, err := svc.GetDeviceLinkStatus(ctx, testTenantID, gen.LinkID)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if st.Status != DeviceLinkStatusPending {
		t.Fatalf("expected pending, got %s", st.Status)
	}
	if st.RegisterID != "reg-42" {
		t.Fatalf("expected register propagated, got %q", st.RegisterID)
	}

	// Cross-tenant lookup must not leak data.
	if cross, _ := svc.GetDeviceLinkStatus(ctx, otherTenantID, gen.LinkID); cross.Status != DeviceLinkStatusUnknown {
		t.Fatalf("expected unknown for cross-tenant lookup, got %s", cross.Status)
	}

	// After a claim the admin must see status=claimed + device_id.
	claim, err := svc.ClaimDeviceLink(ctx, DeviceLinkClaimRequest{PairingToken: gen.PairingToken}, "127.0.0.1")
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	st, err = svc.GetDeviceLinkStatus(ctx, testTenantID, gen.LinkID)
	if err != nil {
		t.Fatalf("status after claim: %v", err)
	}
	if st.Status != DeviceLinkStatusClaimed {
		t.Fatalf("expected claimed, got %s", st.Status)
	}
	if st.DeviceID != claim.DeviceID {
		t.Fatalf("expected device_id %s, got %s", claim.DeviceID, st.DeviceID)
	}

	// Once the retention window lapses the entry is evicted → unknown.
	mr.FastForward(postClaimRetention + time.Second)
	st, err = svc.GetDeviceLinkStatus(ctx, testTenantID, gen.LinkID)
	if err != nil {
		t.Fatalf("status after eviction: %v", err)
	}
	if st.Status != DeviceLinkStatusUnknown {
		t.Fatalf("expected unknown after eviction, got %s", st.Status)
	}
}

func TestListDevices_ReturnsClaimedDevicesAndFiltersByCompany(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := context.Background()

	const companyA, companyB = "comp-A", "comp-B"
	seedTestCompany(t, svc.deps.DB, testTenantID, companyA, "Company A")
	seedTestCompany(t, svc.deps.DB, testTenantID, companyB, "Company B")

	// Pair three devices: two for comp-A (different registers) and one for comp-B.
	for _, spec := range []struct {
		register, company, label string
	}{
		{"reg-list-a1", companyA, "Front 1"},
		{"reg-list-a2", companyA, "Front 2"},
		{"reg-list-b1", companyB, "Back 1"},
	} {
		seedTestRegisters(t, svc.deps.DB, testTenantID, spec.company, spec.register)
		gen, err := svc.GenerateDeviceLink(ctx, testTenantID, DeviceLinkGenerateRequest{
			RegisterID: spec.register,
			CompanyID:  spec.company,
			Method:     DeviceLinkMethodQR,
			Label:      spec.label,
		})
		if err != nil {
			t.Fatalf("generate %s: %v", spec.register, err)
		}
		if _, err := svc.ClaimDeviceLink(ctx, DeviceLinkClaimRequest{PairingToken: gen.PairingToken}, "127.0.0.1"); err != nil {
			t.Fatalf("claim %s: %v", spec.register, err)
		}
	}

	all, err := svc.ListDevices(ctx, testTenantID, "")
	if err != nil {
		t.Fatalf("list all: %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("expected 3 devices, got %d", len(all))
	}

	devicesA, err := svc.ListDevices(ctx, testTenantID, companyA)
	if err != nil {
		t.Fatalf("list comp-A: %v", err)
	}
	if len(devicesA) != 2 {
		t.Fatalf("expected 2 comp-A devices, got %d", len(devicesA))
	}
	for _, d := range devicesA {
		if d.CompanyID != "comp-A" {
			t.Fatalf("unexpected company in filter: %+v", d)
		}
		if d.Status != "active" {
			t.Fatalf("expected active status, got %q", d.Status)
		}
		if d.BoundAt == 0 {
			t.Fatalf("expected bound_at to be populated: %+v", d)
		}
	}

	// Cross-tenant scope returns empty.
	other, err := svc.ListDevices(ctx, otherTenantID, "")
	if err != nil {
		t.Fatalf("list other tenant: %v", err)
	}
	if len(other) != 0 {
		t.Fatalf("expected zero devices for unrelated tenant, got %d", len(other))
	}

	// Tenant scope is required.
	if _, err := svc.ListDevices(ctx, "", ""); err == nil {
		t.Fatal("expected error when tenant scope is missing")
	}
}

func TestClaimDeviceLink_SingleClaimUnderConcurrency(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := context.Background()

	gen, err := svc.GenerateDeviceLink(ctx, testTenantID, DeviceLinkGenerateRequest{
		RegisterID: "reg-1",
		CompanyID:  testCompanyID,
		Method:     DeviceLinkMethodQR,
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}

	const workers = 16
	var (
		wg          sync.WaitGroup
		successes   int32
		successesMu sync.Mutex
	)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			if _, err := svc.ClaimDeviceLink(ctx, DeviceLinkClaimRequest{PairingToken: gen.PairingToken}, "127.0.0.1"); err == nil {
				successesMu.Lock()
				successes++
				successesMu.Unlock()
			}
		}()
	}
	wg.Wait()
	if successes != 1 {
		t.Fatalf("expected exactly one successful claim, got %d", successes)
	}
}

func TestMaxDevicesPerRegister(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := context.Background()

	// Bind max devices to the same register.
	for i := 0; i < maxDevicesPerRegister; i++ {
		_, err := svc.BindDevice(ctx, testTenantID, "admin-1", BindDeviceRequest{
			RegisterID: "reg-limit",
			CompanyID:  testCompanyID,
		}, "")
		if err != nil {
			t.Fatalf("bind #%d: %v", i+1, err)
		}
	}

	// One more should fail.
	_, err := svc.BindDevice(ctx, testTenantID, "admin-1", BindDeviceRequest{
		RegisterID: "reg-limit",
		CompanyID:  testCompanyID,
	}, "")
	if err == nil {
		t.Fatal("expected error when exceeding max devices per register")
	}

	// A different register should still work.
	_, err = svc.BindDevice(ctx, testTenantID, "admin-1", BindDeviceRequest{
		RegisterID: "reg-other",
		CompanyID:  testCompanyID,
	}, "")
	if err != nil {
		t.Fatalf("bind to different register should succeed: %v", err)
	}
}

func TestCreateDeviceWithLimitSerializesConcurrentBinds(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := context.Background()
	pool := testutil.OpenIntegrationPool(t, ctx)
	registerID := uuid.NewString()
	if _, err := pool.Exec(ctx, `INSERT INTO registers (id, tenant_id, company_id, name) VALUES ($1, $2, $3, 'Device limit')`, registerID, testTenantID, testCompanyID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM registers WHERE id = $1`, registerID) })
	txMgr := typedrepo.NewTxManager(pool)
	bind := func() error {
		return txMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
			return svc.store.CreateDeviceWithLimit(txCtx, types.DeviceRecord{
				ID: uuid.NewString(), TenantID: testTenantID, CompanyID: testCompanyID,
				RegisterID: registerID, Status: "active", BoundBy: "admin", BoundAt: time.Now().UTC(),
			}, 1)
		})
	}
	errs := testutil.RunWhileLocked(ctx, t, pool, "pos:register:"+testTenantID+":"+registerID, bind, bind)
	if (errs[0] == nil) == (errs[1] == nil) || !errors.Is(errors.Join(errs...), repository.ErrDeviceLimitReached) {
		t.Fatalf("two binds at a limit of one = %v, want one device and one refusal", errs)
	}
	var count int
	if err := svc.store.Db.QueryRow(ctx, `SELECT COUNT(*) FROM pos_devices WHERE tenant_id = $1 AND register_id = $2 AND status = 'active'`, testTenantID, registerID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("active device count=%d, error=%v", count, err)
	}
}

// Wrong codes from many IPs count against one global budget before any code is
// looked up, so spreading guesses over IPs does not help an attacker.
func TestClaimDeviceLink_GlobalLimitBlocksDistributedGuessing(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := context.Background()
	for i := 0; i < maxGlobalClaimPerMinute; i++ {
		ip := fmt.Sprintf("10.0.%d.%d", i/250, i%250)
		if _, err := svc.ClaimDeviceLink(ctx, DeviceLinkClaimRequest{PairingToken: "00000000"}, ip); err == nil {
			t.Fatal("expected an unknown code to be rejected")
		}
	}
	_, err := svc.ClaimDeviceLink(ctx, DeviceLinkClaimRequest{PairingToken: "00000001"}, "192.168.1.1")
	if err == nil || !strings.Contains(err.Error(), "too many pairing attempts") {
		t.Fatalf("expected the global claim limit, got %v", err)
	}
}
