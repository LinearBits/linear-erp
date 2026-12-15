package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/modules/pos_session/repository"
	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// stubJWTManager is an in-memory JWTManager for tests so this package does not
// import platform/auth (AuthorizationPort ratchet / depguard).
type stubJWTManager struct {
	mu     sync.Mutex
	tokens map[string]*claims.Claims
	seq    atomic.Uint64
}

func newStubJWTManager() *stubJWTManager {
	return &stubJWTManager{tokens: make(map[string]*claims.Claims)}
}

func (m *stubJWTManager) store(c *claims.Claims) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := fmt.Sprintf("tok-%d", m.seq.Add(1))
	if c.ID == "" {
		c.ID = id
	}
	cp := *c
	m.tokens[id] = &cp
	return id
}

func (m *stubJWTManager) GenerateTokenWithTTL(userID, tenantID, email, role string, ttl time.Duration) (string, error) {
	if ttl <= 0 {
		ttl = 30 * time.Minute
	}
	return m.store(&claims.Claims{
		UserID:   userID,
		TenantID: tenantID,
		Email:    email,
		Role:     role,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        fmt.Sprintf("jti-%d", m.seq.Add(1)),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(ttl)),
		},
	}), nil
}

func (m *stubJWTManager) GenerateTokenFromClaims(c *claims.Claims) (string, error) {
	if c.ExpiresAt == nil {
		c.ExpiresAt = jwt.NewNumericDate(time.Now().Add(30 * time.Minute))
	}
	return m.store(c), nil
}

func (m *stubJWTManager) GenerateTokenFromClaimsWithTTL(c *claims.Claims, ttl time.Duration) (string, error) {
	if ttl <= 0 {
		ttl = 30 * time.Minute
	}
	c.ExpiresAt = jwt.NewNumericDate(time.Now().Add(ttl))
	return m.store(c), nil
}

func (m *stubJWTManager) RevokeUserTokens(context.Context, string) error { return nil }

func (m *stubJWTManager) ValidateToken(_ context.Context, tokenString string) (*claims.Claims, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cl, ok := m.tokens[tokenString]
	if !ok {
		return nil, fmt.Errorf("unknown token")
	}
	cp := *cl
	return &cp, nil
}

// adminCtx returns a context carrying an admin-tier caller scope.
func adminCtx() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: testTenantID,
		UserID:   "admin",
		Role:     "tenant_admin",
	})
}

type BindDeviceRequest = types.BindDeviceRequest
type CashierLoginRequest = types.CashierLoginRequest
type CashierLogoutRequest = types.CashierLogoutRequest
type DeviceLinkGenerateRequest = types.DeviceLinkGenerateRequest
type DeviceLinkClaimRequest = types.DeviceLinkClaimRequest
type DeviceLinkRevokeRequest = types.DeviceLinkRevokeRequest
type DeviceFingerprint = types.DeviceFingerprint
type TenantSecurityRequest = types.TenantSecurityRequest
type TenantSecurityResponse = types.TenantSecurityResponse
type TenantSecurityConfig = types.TenantSecurityConfig

const (
	DeviceLinkMethodNumeric = types.DeviceLinkMethodNumeric
	DeviceLinkMethodQR      = types.DeviceLinkMethodQR
	DeviceLinkMethodNFC     = types.DeviceLinkMethodNFC
	DeviceLinkStatusPending = types.DeviceLinkStatusPending
	DeviceLinkStatusClaimed = types.DeviceLinkStatusClaimed
	DeviceLinkStatusExpired = types.DeviceLinkStatusExpired
	DeviceLinkStatusUnknown = types.DeviceLinkStatusUnknown
	maxAttemptsBeforeLk     = repository.MaxAttemptsBeforeLk
)

// stubUserLookup is a test double for plugincaps.UserLookupPort, registered so
// capability resolution does not panic on an empty registry.
type stubUserLookup struct{}

func (stubUserLookup) FindByID(_ context.Context, _ string) (map[string]any, error) {
	return nil, nil
}
func (stubUserLookup) FindByEmail(_ context.Context, _ string) (map[string]any, error) {
	return nil, nil
}
func (stubUserLookup) GetEffectiveRoleForUser(_ context.Context, userID string) (string, error) {
	if userID == "company-admin-2" {
		return "company_admin", nil
	}
	return "manager", nil
}
func (stubUserLookup) GetCompanyTenantID(_ context.Context, _ string) (string, error) {
	return "", nil
}
func (stubUserLookup) GetRoleForCompany(_ context.Context, _, _ string) (string, error) {
	return "tenant_admin", nil
}

func newServiceForTest(t *testing.T) (*service, *miniredis.Miniredis) {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("start miniredis: %v", err)
	}
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	jwtMgr := newStubJWTManager()
	registry := pluginkit.NewServiceRegistry()
	// Register a UserLookupPort so GetRequired(CapUserLookup) resolves
	// instead of panicking on an empty registry.
	registry.Register(plugincaps.CapUserLookup, stubUserLookup{})
	deps := depstest.Complete(pluginkit.ServiceDeps{Redis: rdb, DB: integrationDB(t), JWT: jwtMgr, Registry: registry})
	svc := NewService(deps).(*service)
	return svc, mr
}

// testTenantID and otherTenantID are the tenants these tests bind devices and
// security settings for.
const (
	testTenantID  = "5e7c1a52-8d4b-4c3f-9a61-3f0b2d9e7a11"
	testCompanyID = testTenantID
	otherTenantID = "5e7c1a52-8d4b-4c3f-9a61-3f0b2d9e7a12"
)

// integrationDB is the integration database the store keeps devices, tenant
// security and the audit log in, with this package's rows removed before and
// after the test. The test is skipped without one.
func integrationDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	pool := testutil.OpenIntegrationPool(t, ctx)
	clean := func() {
		for _, table := range []string{"pos_audit_log", "pos_devices", "pos_tenant_security"} {
			if _, err := pool.Exec(ctx, "DELETE FROM "+table+" WHERE tenant_id = ANY($1::uuid[])", []string{testTenantID, otherTenantID}); err != nil {
				t.Fatalf("clean %s: %v", table, err)
			}
		}
	}
	clean()
	t.Cleanup(clean)
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, testTenantID, testTenantID, "POS Session Test Tenant", "POS Session Test Company")
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, otherTenantID, otherTenantID, "POS Session Other Tenant", "POS Session Other Company")
	seedTestRegisters(t, pool, testTenantID, testCompanyID,
		"reg-1", "reg-2", "reg-3", "reg-7", "reg-limit", "reg-other", "reg-42", "reg-gen")
	return pool
}

func seedTestRegisters(t *testing.T, db interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}, tenantID, companyID string, ids ...string) {
	t.Helper()
	ctx := context.Background()
	for _, id := range ids {
		if _, err := db.Exec(ctx, `
			INSERT INTO registers (id, tenant_id, company_id, name)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (id) DO UPDATE SET
				tenant_id = EXCLUDED.tenant_id,
				company_id = EXCLUDED.company_id,
				deleted_at = NULL,
				archived = false`,
			id, tenantID, companyID, "POS "+id); err != nil {
			t.Fatalf("seed register %s: %v", id, err)
		}
	}
}

func seedTestCompany(t *testing.T, db interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}, tenantID, companyID, name string) {
	t.Helper()
	if _, err := db.Exec(context.Background(), `
		INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, $3, 'USD')
		ON CONFLICT (id) DO UPDATE SET tenant_id = EXCLUDED.tenant_id, name = EXCLUDED.name`,
		companyID, tenantID, name); err != nil {
		t.Fatalf("seed company %s: %v", companyID, err)
	}
}

func TestBindDevice_IssuesDeviceTokenAndStoresRecord(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := adminCtx()
	resp, err := svc.BindDevice(ctx, testTenantID, "admin-1", BindDeviceRequest{
		RegisterID: "reg-1",
		CompanyID:  testCompanyID,
		Label:      "Front counter",
	}, "")
	if err != nil {
		t.Fatalf("bind: %v", err)
	}
	if resp.DeviceID == "" || resp.DeviceToken == "" {
		t.Fatalf("bind response missing fields: %+v", resp)
	}
	rec, err := svc.store.LoadDevice(ctx, testTenantID, "", resp.DeviceID)
	if err != nil || rec == nil {
		t.Fatalf("device record not stored: %v %v", err, rec)
	}
	if rec.RegisterID != "reg-1" {
		t.Fatalf("unexpected register id: %s", rec.RegisterID)
	}
}

func TestCashierLogin_HappyPath(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := adminCtx()

	bound, err := svc.BindDevice(ctx, testTenantID, "admin-1", BindDeviceRequest{
		RegisterID: "reg-1",
		CompanyID:  testCompanyID,
	}, "")
	if err != nil {
		t.Fatalf("bind: %v", err)
	}

	withPIN(t, svc, "user-1", "1234", "cashier")

	resp, err := svc.CashierLogin(ctx, CashierLoginRequest{
		DeviceToken: bound.DeviceToken,
		UserID:      "user-1",
		PIN:         "1234",
	}, "")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if resp.SessionToken == "" {
		t.Fatal("empty session token")
	}
	if resp.RoleTier != "cashier" {
		t.Fatalf("role tier = %s, want cashier", resp.RoleTier)
	}
}

func TestCashierLogin_LocksOutAfterRepeatedFailures(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := adminCtx()

	bound, _ := svc.BindDevice(ctx, testTenantID, "admin-1", BindDeviceRequest{RegisterID: "reg-1", CompanyID: testCompanyID}, "")
	withPIN(t, svc, "user-1", "1234", "cashier")

	for i := 0; i < maxAttemptsBeforeLk; i++ {
		_, err := svc.CashierLogin(ctx, CashierLoginRequest{
			DeviceToken: bound.DeviceToken,
			UserID:      "user-1",
			PIN:         "0000",
		}, "")
		if err == nil {
			t.Fatalf("expected error on attempt %d", i)
		}
	}
	// Next attempt should be lockout-rejected regardless of correctness.
	_, err := svc.CashierLogin(ctx, CashierLoginRequest{
		DeviceToken: bound.DeviceToken,
		UserID:      "user-1",
		PIN:         "1234",
	}, "")
	if err == nil {
		t.Fatal("expected lockout error, got nil")
	}
}

// A login without a PIN (a badge scanned before the PIN is typed) is
// refused as incomplete and never counts toward the lockout.
func TestCashierLogin_WithoutPINIsNotAnAttempt(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := adminCtx()

	bound, err := svc.BindDevice(ctx, testTenantID, "admin-1", BindDeviceRequest{RegisterID: "reg-1", CompanyID: testCompanyID}, "")
	if err != nil {
		t.Fatalf("bind device: %v", err)
	}
	withPIN(t, svc, "user-1", "1234", "cashier")

	for i := 0; i < maxAttemptsBeforeLk+2; i++ {
		_, err := svc.CashierLogin(ctx, CashierLoginRequest{DeviceToken: bound.DeviceToken, UserID: "user-1"}, "")
		if !apperr.IsBadRequest(err) {
			t.Fatalf("attempt %d without a PIN: err = %v, want bad request", i, err)
		}
	}
	if _, err := svc.CashierLogin(ctx, CashierLoginRequest{DeviceToken: bound.DeviceToken, UserID: "user-1", PIN: "1234"}, ""); err != nil {
		t.Fatalf("login with the PIN after PIN-less requests: %v", err)
	}
}

func TestCashierLogout_RevokesToken(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := adminCtx()

	bound, err := svc.BindDevice(ctx, testTenantID, "admin-1", BindDeviceRequest{RegisterID: "reg-1", CompanyID: testCompanyID}, "")
	if err != nil {
		t.Fatalf("bind: %v", err)
	}
	withPIN(t, svc, "user-1", "1234", "cashier")
	loginResp, err := svc.CashierLogin(ctx, CashierLoginRequest{
		DeviceToken: bound.DeviceToken,
		UserID:      "user-1",
		PIN:         "1234",
	}, "")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	token := loginResp.SessionToken

	// Derive the revocation identifier the same way the JWT validator does: the
	// JTI claim when present (cashier session tokens always carry one), otherwise
	// the SHA256 of the raw token string. CashierLogout must write exactly this key
	// so the validator's blocklist lookup matches.
	cl, err := svc.deps.JWT.ValidateToken(ctx, token)
	if err != nil {
		t.Fatalf("validate token: %v", err)
	}
	revID := strings.TrimSpace(cl.ID)
	if revID == "" {
		sum := sha256.Sum256([]byte(token))
		revID = hex.EncodeToString(sum[:])
	}

	// Logout should succeed and write to blocklist.
	if err := svc.CashierLogout(ctx, CashierLogoutRequest{SessionToken: token}); err != nil {
		t.Fatalf("logout: %v", err)
	}
	revokedKey := "jwt:revoked:" + revID
	val, err := svc.deps.Redis.Get(ctx, revokedKey).Result()
	if err != nil {
		t.Fatalf("revocation key not set: %v", err)
	}
	if val != "1" {
		t.Fatalf("expected revocation value '1', got %q", val)
	}
}

func TestCashierLogout_NoOpOnEmptyToken(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	// Empty token — must not error.
	if err := svc.CashierLogout(context.Background(), CashierLogoutRequest{}); err != nil {
		t.Fatalf("expected no-op, got %v", err)
	}
}

func TestDeriveTenantSlug(t *testing.T) {
	cases := []struct {
		host string
		want string
	}{
		{"acme.linearbits.com", "acme"},
		{"acme.localhost", "acme"},
		{"", ""},
		{"pos.linearbits.com", "pos"}, // "pos" is now treated as an ordinary first label
		{"pos.localhost", "pos"},      // "pos" is treated as the first label
		{"localhost", ""},
		{"acme", ""},
	}
	for _, tc := range cases {
		got := deriveTenantSlug(tc.host)
		if got != tc.want {
			t.Errorf("deriveTenantSlug(%q) = %q, want %q", tc.host, got, tc.want)
		}
	}
}

func TestVerifyDevice_ReturnsRotatedDeviceToken(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := adminCtx()

	bound, err := svc.BindDevice(ctx, testTenantID, "admin-1", BindDeviceRequest{
		RegisterID: "reg-1",
		CompanyID:  testCompanyID,
	}, "")
	if err != nil {
		t.Fatalf("bind: %v", err)
	}

	resp, err := svc.VerifyDevice(ctx, bound.DeviceToken, "", nil)
	if err != nil {
		t.Fatalf("verify device: %v", err)
	}
	if resp.DeviceID == "" || resp.RegisterID == "" {
		t.Fatalf("verify response missing identity fields: %+v", resp)
	}
	if resp.DeviceToken == "" {
		t.Fatalf("expected rotated device token")
	}
	if resp.DeviceExpiresAt <= time.Now().Unix() {
		t.Fatalf("expected future device expiry, got %d", resp.DeviceExpiresAt)
	}
}

func TestCashierBundle_RequiresDeviceToken(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()

	if _, err := svc.CashierBundle(context.Background(), "", "", nil); err == nil {
		t.Fatal("expected unauthorized error when device token is missing")
	}
}

func TestCashierBundle_WithBoundDeviceReturnsEnvelope(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := adminCtx()

	bound, err := svc.BindDevice(ctx, testTenantID, "admin-1", BindDeviceRequest{
		RegisterID: "reg-1",
		CompanyID:  testCompanyID,
	}, "")
	if err != nil {
		t.Fatalf("bind: %v", err)
	}

	resp, err := svc.CashierBundle(ctx, bound.DeviceToken, "", nil)
	if err != nil {
		t.Fatalf("cashier bundle: %v", err)
	}
	if resp.DeviceID == "" || resp.RegisterID == "" || resp.TenantID == "" {
		t.Fatalf("bundle missing device envelope fields: %+v", resp)
	}
	if resp.TTLSeconds <= 0 {
		t.Fatalf("bundle ttl must be positive, got %d", resp.TTLSeconds)
	}
	// Test service runs with nil DB, so cashier list is expected to be empty.
	if len(resp.Cashiers) != 0 {
		t.Fatalf("expected empty cashier list in nil-db test service, got %d", len(resp.Cashiers))
	}
}

func TestUnbindDevice_PreventsLogin(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := adminCtx()

	bound, _ := svc.BindDevice(ctx, testTenantID, "admin-1", BindDeviceRequest{RegisterID: "reg-1", CompanyID: testCompanyID}, "")
	withPIN(t, svc, "user-1", "1234", "cashier")

	if err := svc.UnbindDevice(ctx, testTenantID, "", bound.DeviceID); err != nil {
		t.Fatalf("unbind: %v", err)
	}
	if _, err := svc.CashierLogin(ctx, CashierLoginRequest{
		DeviceToken: bound.DeviceToken,
		UserID:      "user-1",
		PIN:         "1234",
	}, ""); err == nil {
		t.Fatal("expected login to fail after unbind")
	}
}

// withPIN makes svc resolve userID's PIN as pin at tier (PINs are enrolled
// through HR and read from Postgres in production).
func withPIN(t *testing.T, svc *service, userID, pin, tier string) {
	t.Helper()
	hashed, err := bcrypt.GenerateFromPassword([]byte(pin), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash pin: %v", err)
	}
	hash := string(hashed)
	svc.loadPin = func(_ context.Context, _, _, uid string) (*types.PinRecord, error) {
		if uid != userID {
			return nil, nil
		}
		return &types.PinRecord{UserID: uid, RoleTier: tier, PinHash: hash}, nil
	}
}
