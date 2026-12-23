package repository

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// pinScopeRow is a minimal pgx.Row fake: it either returns a fixed error
// (typically pgx.ErrNoRows) or fills the string destinations with pinHash /
// roleTier.
type pinScopeRow struct {
	err      error
	pinHash  string
	roleTier string
}

func (r pinScopeRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	if len(dest) > 0 {
		if out, ok := dest[0].(*string); ok {
			*out = r.pinHash
		}
	}
	if len(dest) > 1 {
		if out, ok := dest[1].(*string); ok {
			*out = r.roleTier
		}
	}
	return nil
}

// pinScopePool fakes the till query LoadPin issues over HR's staff rows. A
// PIN only exists under one company; a query scoped to any other company must
// miss.
type pinScopePool struct {
	companyPins map[string]string // companyID -> pos_pin_hash
	queries     int
}

func (p *pinScopePool) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	p.queries++
	if strings.Contains(sql, "FROM employees") {
		return pinScopeRow{err: errors.New("pos_session must not read the employees table")}
	}
	// The till query passes (userID, tenantID, companyID, staff rows).
	if len(args) < 4 {
		return pinScopeRow{err: errors.New("expected the till query to be company-scoped")}
	}
	companyID, _ := args[2].(string)
	hash, ok := p.companyPins[companyID]
	if !ok {
		return pinScopeRow{err: pgx.ErrNoRows}
	}
	return pinScopeRow{pinHash: hash}
}

func (p *pinScopePool) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errors.New("unexpected Exec")
}

func (p *pinScopePool) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("unexpected Query")
}

func (p *pinScopePool) Begin(context.Context) (pgx.Tx, error) {
	return nil, errors.New("unexpected Begin")
}

func (p *pinScopePool) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) {
	return nil, errors.New("unexpected BeginTx")
}

// fakeTillStaff is HR's till staff port: records under one company, and the
// queries asked of it.
type fakeTillStaff struct {
	records     []plugincaps.TillStaffRecord
	queries     []plugincaps.TillStaffQuery
	badgeCalls  [][3]string
	badgeUserID string
}

func (f *fakeTillStaff) TillStaff(_ context.Context, q plugincaps.TillStaffQuery) ([]plugincaps.TillStaffRecord, error) {
	f.queries = append(f.queries, q)
	var out []plugincaps.TillStaffRecord
	for _, r := range f.records {
		if r.TenantID == q.TenantID && (q.CompanyID == "" || r.CompanyID == q.CompanyID) && (q.UserID == "" || r.UserID == q.UserID) {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *fakeTillStaff) UserIDByBadge(_ context.Context, tenantID, companyID, badgeID string) (string, error) {
	f.badgeCalls = append(f.badgeCalls, [3]string{tenantID, companyID, badgeID})
	return f.badgeUserID, nil
}

func (f *fakeTillStaff) UserIDByPINFingerprint(context.Context, string, string, []string) (string, error) {
	return "", nil
}

func (f *fakeTillStaff) RecordTillSignIn(context.Context, string, string) error { return nil }

func (f *fakeTillStaff) source() TillStaffSource {
	return func(context.Context) (plugincaps.HRTillStaffPort, bool, error) { return f, true, nil }
}

func unavailableTillStaff(context.Context) (plugincaps.HRTillStaffPort, bool, error) {
	return nil, false, nil
}

// Repair (Phase 2, company isolation): employees.pos_pin_hash is scoped by
// company_id, not just tenant_id. A user linked to employee records in two
// companies of the same tenant must only ever resolve the PIN belonging to
// the caller's company.
func TestLoadPin_EmployeesFallbackIsCompanyScoped(t *testing.T) {
	pool := &pinScopePool{companyPins: map[string]string{
		"company-a": "hash-for-company-a",
	}}
	staff := &fakeTillStaff{records: []plugincaps.TillStaffRecord{{
		ID: "e-1", UserID: "user-1", TenantID: "tenant-1", CompanyID: "company-a",
		POSRole: "cashier", PINHash: "hash-for-company-a", EmploymentStatus: "active",
	}}}
	store := &Store{Db: pool, Staff: staff.source()}

	got, err := store.LoadPin(context.Background(), "tenant-1", "company-a", "user-1", "")
	if err != nil {
		t.Fatalf("LoadPin(company-a): %v", err)
	}
	if got == nil || got.PinHash != "hash-for-company-a" {
		t.Fatalf("LoadPin(company-a) = %+v, want hash-for-company-a", got)
	}
	if want := (plugincaps.TillStaffQuery{TenantID: "tenant-1", CompanyID: "company-a", UserID: "user-1"}); staff.queries[0] != want {
		t.Fatalf("HR was asked for %+v, want %+v", staff.queries[0], want)
	}

	// A different company in the same tenant, with no PIN of its own, must
	// NOT resolve company-a's PIN.
	got, err = store.LoadPin(context.Background(), "tenant-1", "company-b", "user-1", "")
	if err != nil {
		t.Fatalf("LoadPin(company-b): %v", err)
	}
	if got != nil {
		t.Fatalf("LoadPin(company-b) = %+v, want nil (no PIN scoped to company-b)", got)
	}

	// An empty companyID (caller has no company scope) must fail closed
	// rather than searching every company's employees rows.
	asked := len(staff.queries)
	got, err = store.LoadPin(context.Background(), "tenant-1", "", "user-1", "")
	if err != nil {
		t.Fatalf("LoadPin(no company): %v", err)
	}
	if got != nil || len(staff.queries) != asked {
		t.Fatalf("LoadPin(no company) = %+v after %d HR queries, want nil without asking HR", got, len(staff.queries)-asked)
	}
}

// Without HR (not built, or disabled for the tenant) nobody signs in at the
// till with a PIN or a badge, and the roster is empty; nothing fails.
func TestTillWithoutHRHasNoStaff(t *testing.T) {
	for name, source := range map[string]TillStaffSource{"unavailable": unavailableTillStaff, "unset": nil} {
		pool := &pinScopePool{companyPins: map[string]string{"company-a": "hash"}}
		store := &Store{Db: pool, Staff: source}
		ctx := context.Background()
		if pin, err := store.LoadPin(ctx, "tenant-1", "company-a", "user-1", ""); err != nil || pin != nil {
			t.Fatalf("%s: LoadPin = %+v, %v; want none", name, pin, err)
		}
		if userID, err := store.ResolveUserIDByBadge(ctx, "tenant-1", "company-a", "badge-9"); err != nil || userID != "" {
			t.Fatalf("%s: ResolveUserIDByBadge = %q, %v; want none", name, userID, err)
		}
		if bundle, err := store.LoadCashierBundle(ctx, "tenant-1", "company-a"); err != nil || bundle == nil || len(bundle) != 0 {
			t.Fatalf("%s: LoadCashierBundle = %#v, %v; want an empty roster", name, bundle, err)
		}
		if pool.queries != 0 {
			t.Fatalf("%s: %d database queries without HR", name, pool.queries)
		}
	}
}

// badgeScopePool fails any query: the badge lookup is HR's.
type badgeScopePool struct {
	queries int
}

func (p *badgeScopePool) QueryRow(context.Context, string, ...any) pgx.Row {
	p.queries++
	return pinScopeRow{err: pgx.ErrNoRows}
}

func (p *badgeScopePool) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errors.New("unexpected Exec")
}

func (p *badgeScopePool) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("unexpected Query")
}

func (p *badgeScopePool) Begin(context.Context) (pgx.Tx, error) {
	return nil, errors.New("unexpected Begin")
}

func (p *badgeScopePool) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) {
	return nil, errors.New("unexpected BeginTx")
}

func TestResolveUserIDByBadge_EmployeesQueryIsCompanyScoped(t *testing.T) {
	pool := &badgeScopePool{}
	staff := &fakeTillStaff{badgeUserID: "user-7"}
	store := &Store{Db: pool, Staff: staff.source()}

	got, err := store.ResolveUserIDByBadge(context.Background(), "tenant-1", "company-a", "badge-9")
	if err != nil || got != "user-7" {
		t.Fatalf("ResolveUserIDByBadge = %q, %v; want user-7", got, err)
	}
	if len(staff.badgeCalls) != 1 || staff.badgeCalls[0] != [3]string{"tenant-1", "company-a", "badge-9"} {
		t.Fatalf("HR badge lookups = %v, want one scoped to tenant-1/company-a", staff.badgeCalls)
	}
	if pool.queries != 0 {
		t.Fatalf("expected no pos_session query, got %d", pool.queries)
	}
}

// Without a company the badge lookup fails closed instead of matching an
// employee in any company of the tenant.
func TestResolveUserIDByBadge_NoCompanyFailsClosed(t *testing.T) {
	pool := &badgeScopePool{}
	staff := &fakeTillStaff{badgeUserID: "user-7"}
	store := &Store{Db: pool, Staff: staff.source()}

	got, err := store.ResolveUserIDByBadge(context.Background(), "tenant-1", "", "badge-9")
	if err != nil || got != "" {
		t.Fatalf("ResolveUserIDByBadge(no company) = %q, %v; want empty", got, err)
	}
	if pool.queries != 0 || len(staff.badgeCalls) != 0 {
		t.Fatalf("expected no lookup without a company, got %d queries and %d HR calls", pool.queries, len(staff.badgeCalls))
	}
}

func TestPOSRoleTierSQLMatchesRoleCaseInsensitively(t *testing.T) {
	if strings.Count(posRoleTierSQL, "LOWER(TRIM(COALESCE(e.pos_role, '')))") != 2 {
		t.Fatalf("posRoleTierSQL must compare pos_role trimmed and lower-cased like activeEmployeeSQL: %s", posRoleTierSQL)
	}
	if strings.Contains(posRoleTierSQL, "WHEN e.pos_role IN") {
		t.Fatalf("posRoleTierSQL still compares the raw pos_role: %s", posRoleTierSQL)
	}
	if strings.Count(posRoleTierSQL, neverGrantedSQL+" AND LOWER(TRIM(COALESCE(e.pos_role, '')))") != 2 {
		t.Fatalf("pos_role may only rank an account that was never given a role: %s", posRoleTierSQL)
	}
}
