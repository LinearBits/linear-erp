package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// scriptedPOSPool answers the device-fingerprint bind with storedFingerprint
// and, with failDeviceLoad, fails the device lookup as an unreachable
// database does. Every other call goes to scopeCapturingPOSPool.
type scriptedPOSPool struct {
	*scopeCapturingPOSPool
	storedFingerprint string
	failDeviceLoad    bool
}

type failingRow struct{}

func (failingRow) Scan(...any) error { return errors.New("connection refused") }

func (p *scriptedPOSPool) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	switch {
	case strings.Contains(sql, "SET fingerprint_hash"):
		return stringRow{value: p.storedFingerprint}
	case p.failDeviceLoad && strings.Contains(sql, "FROM pos_devices"):
		return failingRow{}
	}
	return p.scopeCapturingPOSPool.QueryRow(ctx, sql, args...)
}

func newServiceOnPool(t *testing.T, pool db.Pool, txMgr db.TxManager) (*service, *miniredis.Miniredis) {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mr.Close)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr(), MaxRetries: -1})
	t.Cleanup(func() { _ = rdb.Close() })
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapUserLookup, stubUserLookup{})
	deps := depstest.Complete(pluginkit.ServiceDeps{Redis: rdb, JWT: newStubJWTManager(), Registry: registry, DB: pool, TxMgr: txMgr})
	return NewService(deps).(*service), mr
}

func loginAtTill(t *testing.T, svc *service, pool *scopeCapturingPOSPool, deviceToken string) string {
	t.Helper()
	pool.queryScopes = nil
	resp, err := svc.CashierLogin(context.Background(), types.CashierLoginRequest{
		DeviceToken: deviceToken, UserID: "user-1", PIN: "1234",
	}, "")
	if err != nil {
		t.Fatalf("cashier login: %v", err)
	}
	return resp.SessionToken
}

// A cashier session token carries no device epoch, so before this fix it
// outlived the unbind of the till it was issued at by up to its full TTL.
func TestUnbindDevice_RevokesCashierSessionsIssuedAtTheTill(t *testing.T) {
	pool := &scopeCapturingPOSPool{
		deviceRow: deviceRowFor{id: "device-1", tenantID: testTenantID, companyID: testCompanyID, registerID: "reg-1"},
	}
	svc, mr := newServiceWithDBForTest(t, pool)
	t.Cleanup(mr.Close)
	t.Cleanup(func() { _ = svc.deps.Redis.Close() })
	ctx := context.Background()
	withPIN(t, svc, "user-1", "1234", "cashier")
	deviceToken, err := svc.issueDeviceToken(ctx, "device-1", testTenantID, testCompanyID, svc.deviceTTL)
	if err != nil {
		t.Fatal(err)
	}
	signedIn := loginAtTill(t, svc, pool, deviceToken)
	refreshed, err := func() (*types.CashierRefreshResponse, error) {
		pool.queryScopes = nil
		return svc.CashierRefresh(ctx, types.CashierRefreshRequest{DeviceToken: deviceToken, SessionToken: signedIn}, "")
	}()
	if err != nil {
		t.Fatalf("cashier refresh: %v", err)
	}
	var tokenIDs []string
	for _, token := range []string{signedIn, refreshed.SessionToken} {
		cl, err := svc.deps.JWT.ValidateToken(ctx, token)
		if err != nil || cl.ID == "" {
			t.Fatalf("session token has no JWT id: %+v, %v", cl, err)
		}
		tokenIDs = append(tokenIDs, cl.ID)
	}
	if mr.Exists("jwt:revoked:" + tokenIDs[1]) {
		t.Fatal("the live session was revoked before the till was unbound")
	}

	if err := svc.UnbindDevice(adminCtx(), testTenantID, "", "device-1"); err != nil {
		t.Fatal(err)
	}
	for _, id := range tokenIDs {
		key := "jwt:revoked:" + id
		if !mr.Exists(key) || mr.TTL(key) <= 0 || mr.TTL(key) > svc.sessionTTL+2*time.Second {
			t.Fatalf("cashier session %s outlived the unbind of its till (ttl %v)", id, mr.TTL(key))
		}
	}
}

// A login that recorded its session after an unbind listed the till's
// sessions finds the bumped epoch and is refused instead of handing out a
// token the unbind missed.
func TestCashierLogin_RefusedWhenTillUnboundMidLogin(t *testing.T) {
	pool := &scopeCapturingPOSPool{
		deviceRow: deviceRowFor{id: "device-1", tenantID: testTenantID, companyID: testCompanyID, registerID: "reg-1"},
	}
	svc, mr := newServiceWithDBForTest(t, pool)
	t.Cleanup(mr.Close)
	t.Cleanup(func() { _ = svc.deps.Redis.Close() })
	ctx := context.Background()
	device := &types.DeviceRecord{ID: "device-1", TenantID: testTenantID, CompanyID: testCompanyID}
	if err := svc.store.BumpDeviceEpoch(ctx, device.ID); err != nil {
		t.Fatal(err)
	}
	_, err := svc.issueTillSessionToken(ctx, device, 0, "user-1", &types.PinRecord{RoleTier: "cashier"})
	if apperr.HTTPStatus(err) != http.StatusUnauthorized {
		t.Fatalf("session issued at a till unbound mid-login: %v", err)
	}
}

// A store that cannot answer is an outage (503), not "device not bound"
// (401), which a till reads as having been unpaired.
func TestDeviceChecks_StoreOutageIsNotUnpaired(t *testing.T) {
	t.Run("device database", func(t *testing.T) {
		pool := &scriptedPOSPool{scopeCapturingPOSPool: &scopeCapturingPOSPool{}, failDeviceLoad: true}
		svc, _ := newServiceOnPool(t, pool, nil)
		token, err := svc.issueDeviceToken(context.Background(), "device-1", testTenantID, testCompanyID, svc.deviceTTL)
		if err != nil {
			t.Fatal(err)
		}
		checks := map[string]func() error{
			"verify": func() error { _, err := svc.VerifyDevice(context.Background(), token, "", nil); return err },
			"bundle": func() error { _, err := svc.CashierBundle(context.Background(), token, "", nil); return err },
			"login": func() error {
				_, err := svc.CashierLogin(context.Background(), types.CashierLoginRequest{DeviceToken: token, UserID: "u", PIN: "1"}, "")
				return err
			},
		}
		for name, check := range checks {
			if got := apperr.HTTPStatus(check()); got != http.StatusServiceUnavailable {
				t.Fatalf("%s during a database outage: status %d, want 503", name, got)
			}
		}
	})
	t.Run("epoch store", func(t *testing.T) {
		svc, mr := newServiceOnPool(t, &scopeCapturingPOSPool{}, nil)
		token, err := svc.issueDeviceToken(context.Background(), "device-1", testTenantID, testCompanyID, svc.deviceTTL)
		if err != nil {
			t.Fatal(err)
		}
		mr.Close()
		if _, err := svc.VerifyDevice(context.Background(), token, "", nil); apperr.HTTPStatus(err) != http.StatusServiceUnavailable {
			t.Fatalf("verify during a Redis outage: %v, want 503", err)
		}
	})
	t.Run("unbound device stays 401", func(t *testing.T) {
		svc, _ := newServiceOnPool(t, &scopeCapturingPOSPool{}, nil)
		token, err := svc.issueDeviceToken(context.Background(), "device-1", testTenantID, testCompanyID, svc.deviceTTL)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.VerifyDevice(context.Background(), token, "", nil); apperr.HTTPStatus(err) != http.StatusUnauthorized {
			t.Fatalf("verify of a missing device: %v, want 401", err)
		}
	})
}

// With a fingerprint policy, a device bound without one keeps the first
// fingerprint stored. A request that loaded the device before another stored
// one overwrote it, so whichever client presented last took the till over.
func TestCheckDeviceFingerprint_FirstStoredFingerprintWins(t *testing.T) {
	first := types.DeviceFingerprint{UserAgent: "till browser", ScreenWidth: 1280, Platform: "Linux"}
	second := types.DeviceFingerprint{UserAgent: "other browser", ScreenWidth: 800, Platform: "Mac"}
	pool := &scriptedPOSPool{scopeCapturingPOSPool: &scopeCapturingPOSPool{}, storedFingerprint: first.Hash()}
	svc, _ := newServiceOnPool(t, pool, nil)
	tsc := types.TenantSecurityConfig{TenantID: testTenantID, FingerprintRequired: true}
	stale := &types.DeviceRecord{ID: "device-1", TenantID: testTenantID, CompanyID: testCompanyID, Status: "active"}
	err := svc.checkDeviceFingerprint(context.Background(), tsc, stale, &second, "verify_device")
	if !apperr.IsForbidden(err) {
		t.Fatalf("a second client replaced the till's stored fingerprint: %v", err)
	}
	if len(pool.execScopes) != 0 {
		t.Fatal("fingerprint check rewrote the device row")
	}
	fresh := &types.DeviceRecord{ID: "device-1", TenantID: testTenantID, CompanyID: testCompanyID, Status: "active"}
	if err := svc.checkDeviceFingerprint(context.Background(), tsc, fresh, &first, "verify_device"); err != nil {
		t.Fatalf("the stored fingerprint was refused: %v", err)
	}
	if fresh.FingerprintHash != first.Hash() {
		t.Fatal("device record does not carry the stored fingerprint")
	}
}

func companyAdminCtx(companyID string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: testTenantID, CompanyID: companyID, UserID: "admin", Role: "company_admin",
	})
}

func TestDeviceLinks_CompanyScopedCallerSeesOnlyOwnCompany(t *testing.T) {
	svc, mr := newServiceWithDBForTest(t, &scopeCapturingPOSPool{})
	t.Cleanup(mr.Close)
	t.Cleanup(func() { _ = svc.deps.Redis.Close() })
	link := types.PendingLink{
		LinkID: "link-b", TenantID: testTenantID, CompanyID: "company-b", RegisterID: "reg-b",
		PairingToken: "token-b", ExpiresAt: time.Now().Add(time.Minute),
	}
	if err := svc.linkStore.Put(context.Background(), &link, time.Minute); err != nil {
		t.Fatal(err)
	}
	other := companyAdminCtx("company-a")
	status, err := svc.GetDeviceLinkStatus(other, testTenantID, link.LinkID)
	if err != nil || status.Status != types.DeviceLinkStatusUnknown || status.RegisterID != "" {
		t.Fatalf("another company's admin read the pairing link: %+v, %v", status, err)
	}
	if err := svc.RevokeDeviceLink(other, testTenantID, types.DeviceLinkRevokeRequest{LinkID: link.LinkID}); !apperr.IsNotFound(err) {
		t.Fatalf("another company's admin revoked the pairing link: %v", err)
	}
	owner := companyAdminCtx("company-b")
	if status, err := svc.GetDeviceLinkStatus(owner, testTenantID, link.LinkID); err != nil || status.Status != types.DeviceLinkStatusPending {
		t.Fatalf("own company's link: %+v, %v", status, err)
	}
	if err := svc.RevokeDeviceLink(owner, testTenantID, types.DeviceLinkRevokeRequest{LinkID: link.LinkID}); err != nil {
		t.Fatalf("own company could not revoke its link: %v", err)
	}
}

func TestRevokeDeviceLink_UsedCodeIsAConflict(t *testing.T) {
	svc, mr := newServiceWithDBForTest(t, &scopeCapturingPOSPool{})
	t.Cleanup(mr.Close)
	t.Cleanup(func() { _ = svc.deps.Redis.Close() })
	ctx := context.Background()
	link := types.PendingLink{
		LinkID: "link-used", TenantID: testTenantID, CompanyID: testCompanyID, RegisterID: "reg-1",
		PairingToken: "token-used", Claimed: true, ClaimedBy: "device-1", ExpiresAt: time.Now().Add(time.Minute),
	}
	if err := svc.linkStore.Put(ctx, &link, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := svc.RevokeDeviceLink(ctx, testTenantID, types.DeviceLinkRevokeRequest{LinkID: link.LinkID}); !apperr.IsConflict(err) {
		t.Fatalf("revoking a used code reported %v, want conflict", err)
	}
	if got, err := svc.GetDeviceLinkStatus(ctx, testTenantID, link.LinkID); err != nil || got.Status != types.DeviceLinkStatusClaimed {
		t.Fatalf("refused revoke changed the link: %+v, %v", got, err)
	}
}

// A code generated before the tenant switched to admin-only pairing paired a
// till after the switch.
func TestClaimDeviceLink_AdminOnlyPairingRefusesOutstandingCodes(t *testing.T) {
	pool := &scopeCapturingPOSPool{}
	svc, mr := newServiceWithDBForTest(t, pool)
	t.Cleanup(mr.Close)
	t.Cleanup(func() { _ = svc.deps.Redis.Close() })
	gen, err := svc.GenerateDeviceLink(adminCtx(), testTenantID, types.DeviceLinkGenerateRequest{
		RegisterID: "reg-1", CompanyID: testCompanyID, Method: types.DeviceLinkMethodNumeric,
	})
	if err != nil {
		t.Fatal(err)
	}
	cacheLifecycleSecurity(t, svc, types.TenantSecurityConfig{TenantID: testTenantID, PairingMode: types.PairingModeAdminOnly})
	pool.execScopes = nil
	_, err = svc.ClaimDeviceLink(context.Background(), types.DeviceLinkClaimRequest{PairingToken: gen.Display.NumericCode}, "")
	if !apperr.IsForbidden(err) {
		t.Fatalf("claim under admin-only pairing: %v, want forbidden", err)
	}
	if len(pool.execScopes) != 0 {
		t.Fatal("refused claim bound a device")
	}
}

func TestGenerateDeviceLink_UnsupportedMethodSpendsNoRateLimit(t *testing.T) {
	svc, mr := newServiceWithDBForTest(t, &scopeCapturingPOSPool{})
	t.Cleanup(mr.Close)
	t.Cleanup(func() { _ = svc.deps.Redis.Close() })
	for i := 0; i < maxGeneratePerHour+2; i++ {
		_, err := svc.GenerateDeviceLink(adminCtx(), testTenantID, types.DeviceLinkGenerateRequest{
			RegisterID: "reg-1", CompanyID: testCompanyID, Method: "bluetooth",
		})
		if !apperr.IsBadRequest(err) {
			t.Fatalf("unsupported method: %v, want bad request", err)
		}
	}
	if _, err := svc.GenerateDeviceLink(adminCtx(), testTenantID, types.DeviceLinkGenerateRequest{
		RegisterID: "reg-1", CompanyID: testCompanyID, Method: types.DeviceLinkMethodQR,
	}); err != nil {
		t.Fatalf("rejected requests used up the tenant's pairing-code budget: %v", err)
	}
}

// commitHookTxManager runs fn, then beforeCommit, as a transaction whose
// commit follows a concurrent request's read.
type commitHookTxManager struct{ beforeCommit func(ctx context.Context) }

func (m commitHookTxManager) WithTx(ctx context.Context, fn db.TxFunc) error {
	if err := fn(ctx, nil); err != nil {
		return err
	}
	m.beforeCommit(ctx)
	return nil
}

func (m commitHookTxManager) WithSerializableTx(ctx context.Context, fn db.TxFunc) error {
	return m.WithTx(ctx, fn)
}

// A read between the save's cache invalidation and its commit cached the old
// policy for five minutes: a tightened network allow-list did not apply.
func TestUpdateTenantSecurity_StaleReadDuringCommitIsNotServed(t *testing.T) {
	var svc *service
	stale, err := json.Marshal(types.TenantSecurityConfig{TenantID: testTenantID, PairingMode: types.PairingModeAny, UpdatedBy: "stale-reader"})
	if err != nil {
		t.Fatal(err)
	}
	svc, _ = newServiceOnPool(t, &scopeCapturingPOSPool{}, commitHookTxManager{beforeCommit: func(ctx context.Context) {
		_ = svc.deps.Redis.Set(ctx, svc.store.TenantSecurityKey(testTenantID), stale, 5*time.Minute).Err()
	}})
	if _, err := svc.UpdateTenantSecurity(adminCtx(), testTenantID, "admin", types.TenantSecurityRequest{
		AllowedCIDRs: []string{"10.0.0.0/8"},
	}); err != nil {
		t.Fatal(err)
	}
	cached, err := svc.deps.Redis.Get(context.Background(), svc.store.TenantSecurityKey(testTenantID)).Result()
	if err == nil && strings.Contains(cached, "stale-reader") {
		t.Fatal("the policy read during the commit stayed cached")
	}
}
