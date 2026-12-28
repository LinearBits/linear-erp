package service

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/redis/go-redis/v9"

	authclaims "github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// zeroScanRow is a pgx.Row fake that sets every destination pointer to its
// zero value via reflection (e.g. COUNT(*) -> 0, text columns -> ""), for
// queries this test does not care about the result of (only the scope in
// effect for RLS).
type zeroScanRow struct{}

func (zeroScanRow) Scan(dest ...any) error {
	for _, d := range dest {
		v := reflect.ValueOf(d)
		if v.Kind() == reflect.Pointer && !v.IsNil() {
			v.Elem().Set(reflect.Zero(v.Elem().Type()))
		}
	}
	return nil
}

// scopeCapturingPOSPool is a minimal db.Pool fake that records the
// tenant.Scope in effect for every QueryRow/Exec call, in call order. Every
// QueryRow returns zero-valued columns by default; deviceRow, when set,
// answers the FIRST QueryRow call instead (used to simulate LoadDevice
// finding an active, bound device).
type scopeCapturingPOSPool struct {
	deviceRow   pgx.Row
	queryScopes []tenant.Scope
	execScopes  []tenant.Scope
}

func (p *scopeCapturingPOSPool) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	p.queryScopes = append(p.queryScopes, tenant.FromContext(ctx))
	if strings.Contains(sql, "FROM registers") {
		company := ""
		if len(args) >= 3 {
			if s, ok := args[2].(string); ok {
				company = s
			}
		}
		return stringRow{value: company}
	}
	if len(p.queryScopes) == 1 && p.deviceRow != nil {
		return p.deviceRow
	}
	return zeroScanRow{}
}

type stringRow struct{ value string }

func (r stringRow) Scan(dest ...any) error {
	if len(dest) > 0 {
		if p, ok := dest[0].(*string); ok {
			*p = r.value
		}
	}
	return nil
}

func (p *scopeCapturingPOSPool) Query(ctx context.Context, _ string, _ ...any) (pgx.Rows, error) {
	p.queryScopes = append(p.queryScopes, tenant.FromContext(ctx))
	return nil, pgx.ErrNoRows
}

func (p *scopeCapturingPOSPool) Exec(ctx context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	p.execScopes = append(p.execScopes, tenant.FromContext(ctx))
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

type scopeCapturingPOSTx struct {
	pgx.Tx
	pool *scopeCapturingPOSPool
}

func (tx *scopeCapturingPOSTx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return tx.pool.Exec(ctx, sql, args...)
}

func (tx *scopeCapturingPOSTx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return tx.pool.QueryRow(ctx, sql, args...)
}

func (*scopeCapturingPOSTx) Commit(context.Context) error   { return nil }
func (*scopeCapturingPOSTx) Rollback(context.Context) error { return nil }

func (p *scopeCapturingPOSPool) Begin(context.Context) (pgx.Tx, error) {
	return &scopeCapturingPOSTx{pool: p}, nil
}
func (p *scopeCapturingPOSPool) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) {
	return &scopeCapturingPOSTx{pool: p}, nil
}

func newServiceWithDBForTest(t *testing.T, pool *scopeCapturingPOSPool) (*service, *miniredis.Miniredis) {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("start miniredis: %v", err)
	}
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	jwtMgr := newStubJWTManager()
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapUserLookup, stubUserLookup{})
	deps := depstest.Complete(pluginkit.ServiceDeps{Redis: rdb, JWT: jwtMgr, Registry: registry, DB: pool})
	svc := NewService(deps).(*service)
	return svc, mr
}

// Repair 60 (Phase 3, "public entry points"): ClaimDeviceLink is a public,
// unauthenticated POS pairing request. The pairing code (itself the
// credential) resolves a tenant/company from a trusted Redis record, and
// every Postgres call after that (device-count check, SaveDevice) must run
// under that tenant's scope, not the un-scoped ctx the request arrived with.
func TestClaimDeviceLink_ScopesPostgresCallsToLinkTenant(t *testing.T) {
	pool := &scopeCapturingPOSPool{}
	svc, mr := newServiceWithDBForTest(t, pool)
	defer mr.Close()

	// GenerateDeviceLink is an authenticated, admin-only action in production
	// (it requires an already-resolved tenant scope); ClaimDeviceLink is the
	// public entry point under test here and must work from an unscoped ctx.
	gen, err := svc.GenerateDeviceLink(adminCtx(), testTenantID, DeviceLinkGenerateRequest{
		RegisterID: "reg-1",
		CompanyID:  "comp-1",
		Method:     DeviceLinkMethodQR,
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}

	pool.queryScopes = nil
	pool.execScopes = nil

	if _, err := svc.ClaimDeviceLink(context.Background(), DeviceLinkClaimRequest{PairingToken: gen.PairingToken}, "127.0.0.1"); err != nil {
		t.Fatalf("claim: %v", err)
	}

	if len(pool.execScopes) == 0 {
		t.Fatal("expected at least one Postgres Exec call (SaveDevice) during claim")
	}
	for i, s := range pool.execScopes {
		if s.IsSuperAdmin() {
			t.Fatalf("exec[%d]: expected tenant-scoped (not bypass), got bypass", i)
		}
		if s.TenantID != testTenantID {
			t.Fatalf("exec[%d]: tenant_id = %q, want tenant-1", i, s.TenantID)
		}
	}
}

// Repair 61 (Phase 3, "public entry points"): CashierLogin is a public POS
// terminal endpoint. The device JWT (itself the credential) resolves a
// tenant, and every Postgres call after that (LoadDevice, PIN load, lockout
// tracking) must run under that tenant's scope, not the un-scoped ctx the
// request arrived with.
// deviceRowFor builds a pgx.Row fake matching loadDeviceFromDB's 10-column
// scan shape (id, tenant_id, company_id, register_id, site_id, label,
// status, bound_by, bound_at, last_seen_at), reporting an active, bound
// device.
type deviceRowFor struct {
	id, tenantID, companyID, registerID string
}

func (r deviceRowFor) Scan(dest ...any) error {
	*(dest[0].(*string)) = r.id
	*(dest[1].(*string)) = r.tenantID
	*(dest[2].(*string)) = r.companyID
	*(dest[3].(*string)) = r.registerID
	*(dest[4].(*string)) = ""
	*(dest[5].(*string)) = "label"
	*(dest[6].(*string)) = "active"
	*(dest[7].(*string)) = "device-link"
	*(dest[8].(*time.Time)) = time.Now()
	*(dest[9].(*time.Time)) = time.Now()
	return nil
}

func TestCashierLogin_ScopesPostgresCallsToDeviceTenant(t *testing.T) {
	pool := &scopeCapturingPOSPool{
		deviceRow: deviceRowFor{id: "device-1", tenantID: testTenantID, companyID: "comp-1", registerID: "reg-1"},
	}
	svc, mr := newServiceWithDBForTest(t, pool)
	defer mr.Close()

	// Issue a device token directly (as ClaimDeviceLink/BindDevice would),
	// so the login attempt starts from an unauthenticated ctx presenting only
	// the token -- mirroring the real public terminal request.
	deviceToken, err := svc.issueDeviceToken(context.Background(), "device-1", testTenantID, "comp-1", svc.deviceTTL)
	if err != nil {
		t.Fatalf("issue device token: %v", err)
	}

	pool.queryScopes = nil
	pool.execScopes = nil

	// Public terminal request: no tenant scope on entry, only the device token.
	if _, err := svc.CashierLogin(context.Background(), CashierLoginRequest{
		DeviceToken: deviceToken,
		UserID:      "user-1",
		PIN:         "1234",
	}, "127.0.0.1"); err == nil {
		t.Fatal("expected PIN-not-enrolled error (no PIN set), got success")
	}

	if len(pool.queryScopes) == 0 {
		t.Fatal("expected at least one Postgres QueryRow/Query call (LoadDevice) during cashier login")
	}
	for i, s := range pool.queryScopes {
		if s.IsSuperAdmin() {
			t.Fatalf("query[%d]: expected tenant-scoped (not bypass), got bypass", i)
		}
		if s.TenantID != testTenantID {
			t.Fatalf("query[%d]: tenant_id = %q, want tenant-1", i, s.TenantID)
		}
	}
}

// VerifyDevice and CashierBundle are public terminal endpoints like
// CashierLogin: on a host that resolves no tenant the request arrives unscoped,
// and without the device token's scope RLS hides the device (the terminal is
// told it was unbound) and refuses the audit row.
func TestVerifyDeviceAndCashierBundle_ScopePostgresCallsToDeviceTenant(t *testing.T) {
	for name, call := range map[string]func(*service, string) error{
		"verify": func(svc *service, token string) error {
			_, err := svc.VerifyDevice(context.Background(), token, "127.0.0.1", nil)
			return err
		},
		"cashier bundle": func(svc *service, token string) error {
			// The pool fake has no roster to list; only the scope matters here.
			_, _ = svc.CashierBundle(context.Background(), token, "127.0.0.1", nil)
			return nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			pool := &scopeCapturingPOSPool{
				deviceRow: deviceRowFor{id: "device-1", tenantID: testTenantID, companyID: "comp-1", registerID: "reg-1"},
			}
			svc, mr := newServiceWithDBForTest(t, pool)
			defer mr.Close()
			deviceToken, err := svc.issueDeviceToken(context.Background(), "device-1", testTenantID, "comp-1", svc.deviceTTL)
			if err != nil {
				t.Fatalf("issue device token: %v", err)
			}
			pool.queryScopes, pool.execScopes = nil, nil

			if err := call(svc, deviceToken); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if len(pool.queryScopes) < 2 {
				t.Fatalf("expected the device and its roster or security policy to be read, got %d queries", len(pool.queryScopes))
			}
			for i, s := range append(pool.queryScopes, pool.execScopes...) {
				if s.TenantID != testTenantID || s.CompanyID != "comp-1" {
					t.Fatalf("call[%d]: scope = %q/%q, want the device's tenant and company", i, s.TenantID, s.CompanyID)
				}
			}
		})
	}
}

// CashierLogout is public too: its audit row is written under the tenant of
// the cashier token it revokes.
func TestCashierLogout_ScopesAuditToTokenTenant(t *testing.T) {
	pool := &scopeCapturingPOSPool{}
	svc, mr := newServiceWithDBForTest(t, pool)
	defer mr.Close()
	token, err := svc.signSessionToken(&authclaims.Claims{UserID: "user-1", TenantID: testTenantID, CompanyID: "comp-1", Role: "pos_cashier"})
	if err != nil {
		t.Fatalf("issue session token: %v", err)
	}
	if err := svc.CashierLogout(context.Background(), CashierLogoutRequest{SessionToken: token}); err != nil {
		t.Fatalf("logout: %v", err)
	}
	if len(pool.execScopes) != 1 || pool.execScopes[0].TenantID != testTenantID {
		t.Fatalf("logout audit scopes = %+v, want one write under the token's tenant", pool.execScopes)
	}
}
