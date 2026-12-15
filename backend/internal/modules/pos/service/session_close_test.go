package service

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

type recordingOutbox struct {
	mu     sync.Mutex
	events []events.Event
}

func (o *recordingOutbox) Enqueue(_ context.Context, e events.Event) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.events = append(o.events, e)
	return nil
}

func (o *recordingOutbox) ofType(t events.Type) []events.Event {
	o.mu.Lock()
	defer o.mu.Unlock()
	var out []events.Event
	for _, e := range o.events {
		if e.Type == t {
			out = append(out, e)
		}
	}
	return out
}

func f64(v float64) *float64 { return &v }

type closeFixture struct {
	repo   *testutil.MockEntityRepository
	svc    *DefaultService
	outbox *recordingOutbox
	ctx    context.Context
}

type retryCloseTxManager struct {
	db.TxManager
	attempts   int
	afterFirst func()
}

func (m *retryCloseTxManager) WithTx(ctx context.Context, fn db.TxFunc) error {
	m.attempts++
	err := fn(ctx, nil)
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "40001" {
		return err
	}
	m.afterFirst()
	m.attempts++
	return fn(ctx, nil)
}

type retryCloseHRLookup struct {
	plugincaps.HRLookupPort
	reads int
}

func (p *retryCloseHRLookup) GetEmployee(ctx context.Context, tenantID, companyID, employeeID string) (map[string]any, error) {
	p.reads++
	if p.reads == 2 {
		return nil, &pgconn.PgError{Code: "40001"}
	}
	return p.HRLookupPort.GetEmployee(ctx, tenantID, companyID, employeeID)
}

type retryCloseAuthz struct{ plugincaps.AuthorizationPort }

func (retryCloseAuthz) Authorize(_ context.Context, req plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	return plugincaps.AuthorizeResult{Allowed: req.UserID == "m1" || req.UserID == "mgr-1"}
}

func newCloseFixture(t *testing.T, session map[string]any, sales ...map[string]any) closeFixture {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	row := map[string]any{
		"id": "sess-1", "tenant_id": "t1", "company_id": "c1", "register_id": "reg-1",
		"cashier_id": "emp-u1", "status": "open",
	}
	for k, v := range session {
		row[k] = v
	}
	repo.Seed("CashierSession", row)
	repo.Seed("Register", map[string]any{"id": "reg-1", "tenant_id": "t1", "company_id": "c1", "status": "open", "current_balance": 999.0})
	for _, sale := range sales {
		repo.Seed("Sale", sale)
		seedSalePayment(repo, sale)
	}
	outbox := &recordingOutbox{}
	deps := POSTestDeps(crud.NewCRUDPort(repo))
	deps.Outbox = outbox
	svc := NewService(deps, testPOSRepo(repo)).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier"})
	return closeFixture{repo: repo, svc: svc, outbox: outbox, ctx: ctx}
}

func (f closeFixture) varianceMovements(t *testing.T) []map[string]any {
	t.Helper()
	rows, _, err := f.repo.List(f.ctx, "CashMovement", map[string]any{"reference_type": types.SessionVarianceReferenceType}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

type handoffBeforeCloseLock struct {
	types.POSRepository
	repo *testutil.MockEntityRepository
}

func (r handoffBeforeCloseLock) LockSessionStatus(ctx context.Context, tenantID, companyID, sessionID string) (string, error) {
	if _, err := r.repo.Update(ctx, "CashierSession", sessionID, map[string]any{"cashier_id": "emp-u2"}); err != nil {
		return "", err
	}
	return r.POSRepository.LockSessionStatus(ctx, tenantID, companyID, sessionID)
}

func TestCountedClosingBalanceRejectsUnrepresentableValues(t *testing.T) {
	for _, value := range []float64{1e10, 0.00001} {
		if _, err := countedClosingBalance(map[string]any{"closing_balance": value}); !apperr.IsBadRequest(err) {
			t.Fatalf("closing_balance %v: got %v, want validation error", value, err)
		}
	}
}

func TestCloseSessionCountUsesCurrencyMinorUnits(t *testing.T) {
	for _, tc := range []struct {
		name, currency string
		count          float64
		wantErr        bool
	}{
		{name: "fractional yen", currency: "JPY", count: 50.5, wantErr: true},
		{name: "four decimal currency", currency: "CLF", count: 50.0001},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newCloseFixture(t, map[string]any{"opening_balance": tc.count})
			f.svc.financeLookup = TestBaseCurrencyLookup{FinanceLookupPort: f.svc.financeLookup, Code: tc.currency}
			_, err := f.svc.closeSession(f.ctx, "sess-1", sessionCloseInput{counted: &tc.count})
			if (err != nil) != tc.wantErr {
				t.Fatalf("closing %s drawer with %v: err=%v, wantErr=%v", tc.currency, tc.count, err, tc.wantErr)
			}
		})
	}
}

// The closer's name is the server's (from their employee record): the client
// may not set closed_by_name, so without this the column stayed empty.
func TestCloseSessionNamesTheCloser(t *testing.T) {
	f := newCloseFixture(t, map[string]any{"opening_balance": 10.0})
	f.repo.Seed("Employee", map[string]any{
		"id": "emp-u1", "user_id": "u1", "tenant_id": "t1", "company_id": "c1",
		"employment_status": "active", "full_name": "Test Cashier",
	})
	counted := 10.0
	if _, err := f.svc.closeSession(f.ctx, "sess-1", sessionCloseInput{counted: &counted}); err != nil {
		t.Fatal(err)
	}
	stored, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1")
	if stored["closed_by"] != "u1" || stored["closed_by_name"] != "Test Cashier" {
		t.Fatalf("closer = %v / %v", stored["closed_by"], stored["closed_by_name"])
	}
}

// Notes written at close follow the opening notes instead of replacing them.
func TestCloseSessionKeepsOpeningNotes(t *testing.T) {
	f := newCloseFixture(t, map[string]any{"opening_balance": 10.0, "notes": "coins needed"})
	counted := 10.0
	in := sessionCloseInput{counted: &counted, fields: map[string]any{"notes": "drawer ok"}}
	if _, err := f.svc.closeSession(f.ctx, "sess-1", in); err != nil {
		t.Fatal(err)
	}
	stored, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1")
	if stored["notes"] != "coins needed\ndrawer ok" {
		t.Fatalf("notes = %q", stored["notes"])
	}
}

// A blank close note leaves the opening notes as they were.
func TestCloseSessionBlankNoteKeepsOpeningNotes(t *testing.T) {
	f := newCloseFixture(t, map[string]any{"opening_balance": 10.0, "notes": "coins needed"})
	counted := 10.0
	in := sessionCloseInput{counted: &counted, fields: map[string]any{"notes": "  "}}
	if _, err := f.svc.closeSession(f.ctx, "sess-1", in); err != nil {
		t.Fatal(err)
	}
	stored, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1")
	if stored["notes"] != "coins needed" {
		t.Fatalf("notes = %q", stored["notes"])
	}
}

func TestCloseSessionRejectsUnrepresentableExpectedCash(t *testing.T) {
	f := newCloseFixture(t, map[string]any{"opening_balance": 9_999_999_999.0},
		map[string]any{"id": "sale-1", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-1", "status": "completed", "payment_method": "cash", "total": 2.0})
	_, err := f.svc.closeSession(f.ctx, "sess-1", sessionCloseInput{counted: f64(0)})
	if !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "expected cash exceeds") {
		t.Fatalf("close with expected cash above numeric(14,4): got %v, want validation error", err)
	}
	stored, getErr := f.repo.Get(f.ctx, "CashierSession", "sess-1")
	if getErr != nil {
		t.Fatal(getErr)
	}
	if stored["status"] != "open" || len(f.outbox.ofType(events.POSessionClosed)) != 0 {
		t.Fatalf("rejected close changed session or published event: %v", stored)
	}
}

func TestCloseSessionRejectsUnrepresentableVariance(t *testing.T) {
	f := newCloseFixture(t, nil)
	f.repo.Seed("CashMovement", map[string]any{
		"id": "movement-1", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-1",
		"movement_type": types.CashMovementDrop, "amount": 9_999_999_999.0,
	})
	_, err := f.svc.closeSession(f.ctx, "sess-1", sessionCloseInput{counted: f64(9_999_999_999)})
	if !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "cash variance exceeds") {
		t.Fatalf("close with variance above numeric(14,4): got %v, want variance-range error", err)
	}
	stored, getErr := f.repo.Get(f.ctx, "CashierSession", "sess-1")
	if getErr != nil {
		t.Fatal(getErr)
	}
	if stored["status"] != "open" || len(f.outbox.ofType(events.POSessionClosed)) != 0 {
		t.Fatalf("rejected close changed session or published event: %v", stored)
	}
}

func TestCloseSession_RechecksOwnerAfterLock(t *testing.T) {
	f := newCloseFixture(t, map[string]any{"opening_balance": 10.0})
	seedCashierEmployee(f.repo, "emp-u2", "u2")
	f.svc.posRepo = handoffBeforeCloseLock{POSRepository: f.svc.posRepo, repo: f.repo}

	_, err := f.svc.CloseSession(f.ctx, "sess-1", map[string]any{
		"session_update": map[string]any{"closing_balance": 10.0},
	})
	if !apperr.IsForbidden(err) {
		t.Fatalf("close after handoff err = %v, want forbidden", err)
	}
	stored, err := f.repo.Get(f.ctx, "CashierSession", "sess-1")
	if err != nil {
		t.Fatal(err)
	}
	if stored["status"] != "open" || len(f.outbox.ofType(events.POSessionClosed)) != 0 {
		t.Fatalf("rejected close changed session or published close event: %v", stored)
	}
}

func TestForceCloseRetryUsesCommittedAttemptCloser(t *testing.T) {
	approval.SetSigningSecret("pos-force-close-retry-first")
	t.Cleanup(func() { approval.SetSigningSecret("") })
	f := newCloseFixture(t, map[string]any{"opening_balance": 10.0, "notes": "Opening note"})
	f.svc.authz = retryCloseAuthz{AuthorizationPort: f.svc.authz}
	hr := &retryCloseHRLookup{HRLookupPort: f.svc.hrLookup}
	f.svc.hrLookup = hr
	txMgr := &retryCloseTxManager{TxManager: f.svc.deps.TxMgr, afterFirst: func() {
		approval.SetSigningSecret("pos-force-close-retry-second")
	}}
	f.svc.deps.TxMgr = txMgr
	token, err := approval.Issue("mgr-1", "t1", "c1", approval.Binding{
		Action: approval.ActionForceCloseSession, ResourceID: "sess-1",
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	manager := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "m1", Role: "tenant_admin"})
	if _, err := f.svc.closeSession(manager, "sess-1", sessionCloseInput{
		force: true, forceApprovalToken: token, fields: map[string]any{"notes": "Closing note"},
	}); err != nil {
		t.Fatal(err)
	}
	stored, err := f.repo.Get(manager, "CashierSession", "sess-1")
	if err != nil {
		t.Fatal(err)
	}
	if txMgr.attempts != 2 || hr.reads != 3 || stored["closed_by"] != "m1" {
		t.Fatalf("retry attempts=%d employee reads=%d closer=%v", txMgr.attempts, hr.reads, stored["closed_by"])
	}
	if stored["notes"] != "Opening note\nClosing note" {
		t.Fatalf("notes after retry = %q", stored["notes"])
	}
}

// TestCloseSession_BlindCloseAndVariance covers items 68/72/75/80: an uncounted
// close is rejected whenever there is cash or sales to account for, a counted
// 0 is a real count, and a 1-cent variance is recorded.
func TestCloseSession_BlindCloseAndVariance(t *testing.T) {
	cases := []struct {
		name         string
		session      map[string]any
		counted      *float64
		wantErr      bool
		wantVariance float64
		wantMovement float64 // signed; 0 = no movement
		wantUncount  bool
	}{
		{name: "uncounted with float", session: map[string]any{"opening_balance": 50.0}, wantErr: true},
		{name: "uncounted card-only sales", session: map[string]any{"total_transactions": 2, "total_sales": 80.0, "total_card": 80.0}, wantErr: true},
		{name: "uncounted empty drawer", session: map[string]any{}, wantUncount: true},
		{name: "genuine zero count", session: map[string]any{"opening_balance": 15.0}, counted: f64(0), wantVariance: -15, wantMovement: -15},
		{name: "one cent over", session: map[string]any{"opening_balance": 50.0}, counted: f64(50.01), wantVariance: 0.01, wantMovement: 0.01},
		{name: "balanced", session: map[string]any{"opening_balance": 50.0}, counted: f64(50)},
		{name: "float noise count", session: map[string]any{"opening_balance": 50.0}, counted: f64(50.0000000001)},
		{name: "fractional cent count", session: map[string]any{"opening_balance": 50.0}, counted: f64(50.001), wantErr: true},
		{name: "negative count", session: map[string]any{"opening_balance": 50.0}, counted: f64(-1), wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newCloseFixture(t, tc.session)
			res, err := f.svc.closeSession(f.ctx, "sess-1", sessionCloseInput{counted: tc.counted, fields: map[string]any{"notes": "Recounted twice"}})
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected close to be rejected")
				}
				stored, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1")
				if stored["status"] != "open" {
					t.Fatalf("rejected close changed status to %v", stored["status"])
				}
				return
			}
			if err != nil {
				t.Fatalf("close: %v", err)
			}
			if res.variance != tc.wantVariance || res.drawerUncounted != tc.wantUncount {
				t.Fatalf("variance=%v uncounted=%v, want %v/%v", res.variance, res.drawerUncounted, tc.wantVariance, tc.wantUncount)
			}
			if tc.wantUncount {
				stored, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1")
				if stored["closing_balance"] != nil || stored["variance"] != nil {
					t.Fatalf("uncounted close recorded a cash count or variance: %v/%v", stored["closing_balance"], stored["variance"])
				}
			}
			movements := f.varianceMovements(t)
			switch {
			case tc.wantMovement == 0 && len(movements) != 0:
				t.Fatalf("unexpected variance movement %v", movements)
			case tc.wantMovement != 0:
				if len(movements) != 1 {
					t.Fatalf("want 1 variance movement, got %d", len(movements))
				}
				signed := types.CashMovementSignedAmount(asString(movements[0]["movement_type"]), asFloat(movements[0]["amount"]))
				if signed != tc.wantMovement {
					t.Fatalf("movement signed amount = %v, want %v", signed, tc.wantMovement)
				}
			}
		})
	}
}

// TestCloseSession_ServerOwnsMoneyAndIdentity covers items 70/71: client
// rollups, closed_by and approved_by are ignored.
func TestCloseSession_ServerOwnsMoneyAndIdentity(t *testing.T) {
	f := newCloseFixture(t, map[string]any{"opening_balance": 100.0, "total_cash": 40.0, "total_sales": 40.0, "total_transactions": 1},
		map[string]any{"id": "sale-1", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-1", "status": "completed", "payment_method": "cash", "total": 40.0})
	_, err := f.svc.CloseSession(f.ctx, "sess-1", map[string]any{
		"session_update": map[string]any{
			"closing_balance": 130.0, "total_cash": 500.0, "total_sales": 9999.0, "total_refunds": 7.0,
			"closed_by": "someone-else", "closed_by_name": "Someone Else", "expected_balance": 130.0, "notes": "counted twice",
		},
		"movement_data": map[string]any{"approved_by": "mgr-spoof", "amount": 1.0, "notes": "short"},
	})
	if err != nil {
		t.Fatalf("CloseSession: %v", err)
	}
	stored, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1")
	if asFloat(stored["total_cash"]) != 40 || asFloat(stored["total_sales"]) != 40 || asFloat(stored["total_refunds"]) != 0 {
		t.Fatalf("client rewrote rollups: %v", stored)
	}
	if stored["closed_by"] != "u1" || stored["notes"] != "counted twice" {
		t.Fatalf("closed_by=%v notes=%v", stored["closed_by"], stored["notes"])
	}
	if stored["closed_by_name"] == "Someone Else" {
		t.Fatalf("client rewrote closer name: %v", stored["closed_by_name"])
	}
	if asFloat(stored["expected_balance"]) != 140 || asFloat(stored["variance"]) != -10 {
		t.Fatalf("expected=%v variance=%v, want 140/-10", stored["expected_balance"], stored["variance"])
	}
	movements := f.varianceMovements(t)
	if len(movements) != 1 {
		t.Fatalf("want 1 variance movement, got %d", len(movements))
	}
	if raw, _ := movements[0]["raw_payload"].(map[string]any); raw != nil && raw["approved_by"] != nil {
		t.Fatalf("approved_by copied from client: %v", movements[0])
	}
	if _, ok := movements[0]["approved_by"]; ok {
		t.Fatalf("approved_by copied from client: %v", movements[0])
	}
	if asFloat(movements[0]["amount"]) != 10 || movements[0]["notes"] != "short" {
		t.Fatalf("movement = %v", movements[0])
	}
}

// TestCloseSession_ClosesEverythingOnce covers items 76-79/81: a close closes
// the register, posts the variance movement, writes exactly one EOD snapshot
// and publishes pos.session.closed once.
func TestCloseSession_ClosesEverythingOnce(t *testing.T) {
	type entry func(f closeFixture) error
	entries := map[string]entry{
		"CloseSession": func(f closeFixture) error {
			_, err := f.svc.CloseSession(f.ctx, "sess-1", map[string]any{"session_update": map[string]any{"closing_balance": 95.0, "notes": "Short"}})
			return err
		},
	}
	for name, run := range entries {
		t.Run(name, func(t *testing.T) {
			f := newCloseFixture(t, map[string]any{"opening_balance": 100.0})
			if err := run(f); err != nil {
				t.Fatalf("close: %v", err)
			}
			reg, _ := f.repo.Get(f.ctx, "Register", "reg-1")
			if reg["status"] != "closed" || asFloat(reg["current_balance"]) != 95 {
				t.Fatalf("register not closed at counted balance: %v", reg)
			}
			if got := len(f.varianceMovements(t)); got != 1 {
				t.Fatalf("variance movements = %d, want 1", got)
			}
			snaps, _, _ := f.repo.List(f.ctx, "endofdaysnapshot", map[string]any{"session_id": "sess-1"}, 10, 0)
			if len(snaps) != 1 {
				t.Fatalf("snapshots = %d, want 1", len(snaps))
			}
			if got := len(f.outbox.ofType(events.POSessionClosed)); got != 1 {
				t.Fatalf("pos.session.closed events = %d, want 1", got)
			}
			if got := len(f.outbox.ofType("pos.session.ended")); got != 0 {
				t.Fatalf("legacy pos.session.ended published %d times", got)
			}

			// A second close is a conflict and never adds a snapshot.
			err := run(f)
			if !apperr.IsConflict(err) {
				t.Fatalf("second close err = %v, want conflict", err)
			}
			snaps, _, _ = f.repo.List(f.ctx, "endofdaysnapshot", map[string]any{"session_id": "sess-1"}, 10, 0)
			if len(snaps) != 1 {
				t.Fatalf("snapshots after replay = %d, want 1", len(snaps))
			}
		})
	}
}

func TestCreateEndOfDaySnapshot_ExistingSnapshotIsConflict(t *testing.T) {
	f := newCloseFixture(t, map[string]any{})
	f.repo.Seed("endofdaysnapshot", map[string]any{"id": "snap-1", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-1"})
	sess := types.CashierSession{BaseModel: types.BaseModel{ID: "sess-1", TenantID: "t1", CompanyID: "c1"}}
	err := f.svc.createEndOfDaySnapshot(f.ctx, &sess, time.Now(), false)
	if !apperr.IsConflict(err) {
		t.Fatalf("err = %v, want conflict (never silent success inside an aborted tx)", err)
	}
}

// A drawer closed at 00:30 in Cairo is that company's new day, though UTC is
// still on the previous one.
func TestCreateEndOfDaySnapshot_DatedByTheCompanysDay(t *testing.T) {
	f := newCloseFixture(t, map[string]any{})
	f.repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "timezone": "Africa/Cairo"})
	sess := types.CashierSession{BaseModel: types.BaseModel{ID: "sess-1", TenantID: "t1", CompanyID: "c1"}}
	if err := f.svc.createEndOfDaySnapshot(f.ctx, &sess, time.Date(2030, 3, 2, 22, 30, 0, 0, time.UTC), false); err != nil {
		t.Fatal(err)
	}
	snaps, _, _ := f.repo.List(f.ctx, "endofdaysnapshot", map[string]any{"session_id": "sess-1"}, 10, 0)
	if len(snaps) != 1 || snaps[0]["snapshot_date"] != "2030-03-03" {
		t.Fatalf("snapshots = %v, want one dated 2030-03-03", snaps)
	}
}

func TestCurrencyMinorUnitAndVarianceThreshold(t *testing.T) {
	cases := []struct {
		currency string
		variance float64
		want     bool
	}{
		{"USD", 0.01, true},
		{"USD", 0.004, false},
		{"KWD", 0.001, true},
		{"KWD", 0.0004, false},
		{"CLF", 0.0001, true},
		{"CLF", 0.00004, false},
		{"UYW", 0.0001, true},
		{"JPY", 0.6, true},
		{"JPY", 0.4, false},
	}
	for _, tc := range cases {
		m := buildSessionVarianceMovement(map[string]any{"id": "s"}, nil, 10, 10+tc.variance, tc.variance, currencyMinorUnit(tc.currency), "", time.Now())
		if (m != nil) != tc.want {
			t.Errorf("%s variance %v: movement=%v, want %v", tc.currency, tc.variance, m != nil, tc.want)
		}
	}
	m := buildSessionVarianceMovement(map[string]any{"id": "s"}, nil, 10, 9, -1, 0.01, "mgr-1", time.Now())
	if raw, _ := m["raw_payload"].(map[string]any); raw["approved_by"] != "mgr-1" || raw["balance_after"] != 9.0 {
		t.Fatalf("verified approver / balances not recorded: %v", m)
	}
}

func TestUpdateSessionFromPayload_ServerOwnedFields(t *testing.T) {
	f := newCloseFixture(t, map[string]any{"total_cash": 10.0})
	manager := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "m1", Role: "manager"})

	if _, err := f.svc.UpdateSessionFromPayload(manager, "sess-1", map[string]any{"updates": map[string]any{"status": "closed"}}); err == nil {
		t.Fatal("status=closed via update must go through the close operation")
	}
	if _, err := f.svc.UpdateSessionFromPayload(manager, "sess-1", map[string]any{"updates": map[string]any{
		"total_cash": 500.0, "variance": 3.0, "notes": "n",
	}}); err != nil {
		t.Fatalf("update: %v", err)
	}
	stored, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1")
	if asFloat(stored["total_cash"]) != 10 || stored["notes"] != "n" {
		t.Fatalf("manager rewrote money fields: %v", stored)
	}
	if _, err := f.svc.UpdateSessionFromPayload(manager, "sess-1", map[string]any{"updates": map[string]any{
		"status": "force_closed",
	}}); err == nil {
		t.Fatal("status=force_closed via update must go through force_close_session")
	}
	if _, err := f.svc.ForceCloseSessionFromPayload(manager, "sess-1", map[string]any{"updates": map[string]any{
		"status": "force_closed", "closed_by": "someone",
	}}); err != nil {
		t.Fatalf("force close: %v", err)
	}
	stored, _ = f.repo.Get(f.ctx, "CashierSession", "sess-1")
	if stored["status"] != "force_closed" || stored["closed_by"] != "m1" {
		t.Fatalf("force close = %v", stored)
	}
}

// TestCloseSession_VarianceApprovalBinding: a close approval is recorded only
// when the token was minted for this session and this variance.
func TestCloseSession_VarianceApprovalBinding(t *testing.T) {
	approval.SetSigningSecret("pos-session-close-approval-test")
	t.Cleanup(func() { approval.SetSigningSecret("") })
	cases := []struct {
		name    string
		binding approval.Binding
		wantErr bool
	}{
		{"matching session and variance", closeSessionBinding("sess-1", 5), false},
		{"variance one cent apart (display rounding)", closeSessionBinding("sess-1", 5.01), false},
		{"variance one cent apart, below", closeSessionBinding("sess-1", 4.99), false},
		{"variance two cents apart", closeSessionBinding("sess-1", 5.02), true},
		{"other variance", closeSessionBinding("sess-1", 50), true},
		{"other session", closeSessionBinding("sess-2", 5), true},
		{"token without a variance amount", approval.Binding{Action: approval.ActionCloseSession, ResourceID: "sess-1"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newCloseFixture(t, map[string]any{"opening_balance": 100.0})
			f.svc.deps.Registry.Deregister(plugincaps.CapAuthorization)
			f.svc.deps.Registry.Register(plugincaps.CapAuthorization, realAuthzWithApprover{AuthorizationPort: authztest.RealAuthorizationPort(), approver: "mgr-1"})
			tok, err := approval.Issue("mgr-1", "t1", "c1", tc.binding, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			_, err = f.svc.CloseSession(f.ctx, "sess-1", map[string]any{
				"session_update": map[string]any{"closing_balance": 95.0, "notes": "Short"},
				"approval_token": tok,
			})
			if (err != nil) != tc.wantErr {
				t.Fatalf("err=%v wantErr=%v", err, tc.wantErr)
			}
			stored, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1")
			if tc.wantErr {
				if stored["status"] != "open" {
					t.Fatalf("rejected approval still closed the session")
				}
				return
			}
			mv := f.varianceMovements(t)
			if len(mv) != 1 {
				t.Fatalf("variance movements = %d", len(mv))
			}
			if raw, _ := mv[0]["raw_payload"].(map[string]any); raw["approved_by"] != "mgr-1" {
				t.Fatalf("approver not recorded: %v", mv[0])
			}
		})
	}
}

// seedSalePayment records the sale's payment row: its whole total in its
// payment method (sales settle through payment rows).
func seedSalePayment(repo *testutil.MockEntityRepository, sale map[string]any) {
	repo.Seed("Payment", map[string]any{
		"id": "pay-" + asString(sale["id"]), "tenant_id": sale["tenant_id"], "company_id": sale["company_id"],
		"reference_type": "sale", "reference_id": sale["id"], "payment_method": sale["payment_method"],
		"amount": sale["total"], "status": "completed", "direction": "in",
	})
}
