package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// A heartbeat touches only an open session and reports a closed one as
// inactive with its real status, without reopening or rewriting it.
func TestHeartbeatSession_OnlyTouchesOpenSessions(t *testing.T) {
	for _, status := range []string{"open", "closed", "force_closed"} {
		t.Run(status, func(t *testing.T) {
			f := newCloseFixture(t, map[string]any{"status": status})
			out, err := f.svc.HeartbeatSessionFromPayload(f.ctx, "sess-1")
			if err != nil {
				t.Fatalf("heartbeat: %v", err)
			}
			res := out.(map[string]any)
			if res["active"] != (status == "open") || res["session_status"] != status {
				t.Fatalf("heartbeat = %v", res)
			}
			stored, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1")
			if stored["status"] != status {
				t.Fatalf("heartbeat changed status to %v", stored["status"])
			}
			if (stored["last_heartbeat"] != nil) != (status == "open") {
				t.Fatalf("last_heartbeat = %v", stored["last_heartbeat"])
			}
		})
	}
}

// A session handoff (cashier_id) is a manager action on an open session to an
// active employee of the company; opened_by is not a session field.
func TestUpdateSession_Handoff(t *testing.T) {
	tests := []struct {
		name    string
		role    string
		status  string
		target  string
		wantErr func(error) bool
	}{
		{name: "manager hands an open session to an employee", role: "manager", status: "open", target: "emp-u2"},
		{name: "cashier cannot hand off", role: "cashier", status: "open", target: "emp-u2", wantErr: apperr.IsForbidden},
		{name: "closed session cannot change hands", role: "manager", status: "closed", target: "emp-u2", wantErr: apperr.IsConflict},
		{name: "unknown employee", role: "manager", status: "open", target: "nobody", wantErr: isValidationErr},
		{name: "terminated employee", role: "manager", status: "open", target: "emp-gone", wantErr: isValidationErr},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newCloseFixture(t, map[string]any{"status": tc.status})
			seedCashierEmployee(f.repo, "emp-u2", "u2")
			f.repo.Seed("Employee", map[string]any{"id": "emp-gone", "user_id": "u3", "tenant_id": "t1", "company_id": "c1", "employment_status": "terminated"})
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: tc.role})
			_, err := f.svc.UpdateSessionFromPayload(ctx, "sess-1", map[string]any{"updates": map[string]any{
				"cashier_id": tc.target, "opened_by": "spoof", "cashier_name": "Two",
			}})
			stored, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1")
			if tc.wantErr != nil {
				if !tc.wantErr(err) {
					t.Fatalf("err = %v", err)
				}
				if stored["cashier_id"] != "emp-u1" {
					t.Fatalf("rejected handoff changed cashier to %v", stored["cashier_id"])
				}
				return
			}
			if err != nil {
				t.Fatalf("handoff: %v", err)
			}
			if stored["cashier_id"] != tc.target || stored["opened_by"] != nil {
				t.Fatalf("stored = %v", stored)
			}
		})
	}
}

type lockedStatusPOSRepo struct {
	types.POSRepository
	status string
}

func (r lockedStatusPOSRepo) LockSessionStatus(context.Context, string, string, string) (string, error) {
	return r.status, nil
}

func TestUpdateSession_HandoffUsesLockedStatus(t *testing.T) {
	f := newCloseFixture(t, nil)
	seedCashierEmployee(f.repo, "emp-u2", "u2")
	f.svc.posRepo = lockedStatusPOSRepo{POSRepository: f.svc.posRepo, status: "closed"}
	manager := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "m1", Role: "manager"})
	_, err := f.svc.UpdateSessionFromPayload(manager, "sess-1", map[string]any{
		"updates": map[string]any{"cashier_id": "emp-u2"},
	})
	if !apperr.IsConflict(err) {
		t.Fatalf("handoff after close err = %v, want conflict", err)
	}
	stored, err := f.repo.Get(f.ctx, "CashierSession", "sess-1")
	if err != nil {
		t.Fatal(err)
	}
	if stored["cashier_id"] != "emp-u1" {
		t.Fatalf("rejected handoff changed cashier: %v", stored)
	}
}

// A takeover hands the open session to the new cashier under their own
// employee name; the client's cashier_name does not win.
func TestUpdateSession_HandoffNamesTheNewCashier(t *testing.T) {
	f := newCloseFixture(t, nil)
	f.repo.Seed("Employee", map[string]any{
		"id": "emp-u2", "user_id": "u2", "tenant_id": "t1", "company_id": "c1",
		"employment_status": "active", "full_name": "Mona Supervisor",
	})
	manager := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "m1", Role: "manager"})
	if _, err := f.svc.UpdateSessionFromPayload(manager, "sess-1", map[string]any{
		"updates": map[string]any{"cashier_id": "emp-u2", "cashier_name": "Someone else"},
	}); err != nil {
		t.Fatalf("handoff: %v", err)
	}
	stored, err := f.repo.Get(f.ctx, "CashierSession", "sess-1")
	if err != nil {
		t.Fatal(err)
	}
	if stored["cashier_id"] != "emp-u2" || stored["cashier_name"] != "Mona Supervisor" {
		t.Fatalf("handoff stored cashier %v / %v", stored["cashier_id"], stored["cashier_name"])
	}
}

// An approval never comes from the requester or from the session's cashier.
func TestVerifySessionApproval_RejectsSelfApproval(t *testing.T) {
	approval.SetSigningSecret("pos-session-self-approval-test")
	t.Cleanup(func() { approval.SetSigningSecret("") })
	tests := []struct {
		name     string
		caller   string
		approver string
		wantErr  bool
	}{
		{name: "another manager approves", caller: "u1", approver: "mgr-1"},
		{name: "caller approves own request", caller: "mgr-1", approver: "mgr-1", wantErr: true},
		{name: "session cashier approves own session", caller: "mgr-2", approver: "u1", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newCloseFixture(t, map[string]any{"opening_balance": 100.0})
			f.svc.deps.Registry.Deregister(plugincaps.CapAuthorization)
			f.svc.deps.Registry.Register(plugincaps.CapAuthorization, realAuthzWithApprover{AuthorizationPort: authztest.RealAuthorizationPort(), approver: tc.approver})
			tok, err := approval.Issue(tc.approver, "t1", "c1", closeSessionBinding("sess-1", 5), time.Now())
			if err != nil {
				t.Fatal(err)
			}
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: tc.caller, Role: "cashier"})
			got, err := f.svc.verifySessionApproval(ctx, tok, "emp-u1", closeSessionBinding("sess-1", 5))
			if tc.wantErr {
				if !apperr.IsForbidden(err) {
					t.Fatalf("self-approval = (%q, %v), want forbidden", got, err)
				}
				return
			}
			if err != nil || got != tc.approver {
				t.Fatalf("approval = (%q, %v)", got, err)
			}
		})
	}
}

// The terminal records only floats and drops; other modules only the drawer
// side of their documents; amounts are positive.
func TestCashMovementTypes(t *testing.T) {
	f := newCloseFixture(t, map[string]any{})
	cashier := f.ctx
	for _, bad := range []RecordDrawerCashRequest{
		{RegisterID: "reg-1", SessionID: "sess-1", MovementType: "refund", Amount: 5},
		{RegisterID: "reg-1", SessionID: "sess-1", MovementType: "in", Amount: 5},
		{RegisterID: "reg-1", SessionID: "sess-1", MovementType: "cash_in", Amount: -5},
	} {
		if _, err := f.svc.RecordDrawerCash(cashier, bad); err == nil {
			t.Fatalf("terminal movement %+v accepted", bad)
		}
	}
	for _, bad := range []string{"cash_in", "drop", "overage", "out"} {
		if _, err := f.svc.AdjustRegisterCash(cashier, plugincaps.AdjustRegisterCashOpsRequest{RegisterID: "reg-1", SessionID: "sess-1", Type: bad, Amount: 5}); err == nil {
			t.Fatalf("document movement %q accepted", bad)
		}
	}
	for _, good := range []string{"pay_in", "refund", "expense", "tip_payout", "commission_payout"} {
		if _, err := f.svc.AdjustRegisterCash(cashier, plugincaps.AdjustRegisterCashOpsRequest{
			RegisterID: "reg-1", SessionID: "sess-1", Type: good, Amount: 5, IdempotencyKey: "document-" + good,
		}); err != nil {
			t.Fatalf("document movement %q refused: %v", good, err)
		}
	}
}

func TestRecordDrawerCash_RequiresIdempotencyKey(t *testing.T) {
	f := newCloseFixture(t, map[string]any{})
	_, err := f.svc.RecordDrawerCash(f.ctx, RecordDrawerCashRequest{
		RegisterID: "reg-1", SessionID: "sess-1", MovementType: "cash_in", Amount: 10,
	})
	if err == nil {
		t.Fatal("empty idempotency_key accepted")
	}
}

func TestRecordDrawerCash_RejectsChangedIdempotencyRequest(t *testing.T) {
	f := newCloseFixture(t, map[string]any{})
	req := RecordDrawerCashRequest{
		RegisterID: "reg-1", SessionID: "sess-1", MovementType: "cash_in", Amount: 10,
		Reason: "opening float", IdempotencyKey: "cash-retry-1",
	}
	first, err := f.svc.RecordDrawerCash(f.ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	again, err := f.svc.RecordDrawerCash(f.ctx, req)
	if err != nil || again.ID != first.ID {
		t.Fatalf("same request retry = %+v, %v", again, err)
	}
	changed := req
	changed.Amount = 20
	if _, err := f.svc.RecordDrawerCash(f.ctx, changed); !apperr.IsConflict(err) {
		t.Fatalf("changed amount with reused key = %v, want conflict", err)
	}
	changed = req
	changed.MovementType = "drop"
	if _, err := f.svc.RecordDrawerCash(f.ctx, changed); !apperr.IsConflict(err) {
		t.Fatalf("changed movement type with reused key = %v, want conflict", err)
	}
	_, count, err := f.repo.List(f.ctx, "CashMovement", map[string]any{"register_id": "reg-1"}, 10, 0)
	if err != nil || count != 1 {
		t.Fatalf("cash movements after retries = %d, %v", count, err)
	}
}

func TestCashMovementReplayAfterSessionCloses(t *testing.T) {
	f := newCloseFixture(t, map[string]any{})
	drawerReq := RecordDrawerCashRequest{
		RegisterID: "reg-1", SessionID: "sess-1", MovementType: "cash_in", Amount: 10,
		IdempotencyKey: "drawer-before-close",
	}
	drawer, err := f.svc.RecordDrawerCash(f.ctx, drawerReq)
	if err != nil {
		t.Fatal(err)
	}
	documentReq := plugincaps.AdjustRegisterCashOpsRequest{
		RegisterID: "reg-1", SessionID: "sess-1", Type: types.CashMovementPayIn, Amount: 5,
		IdempotencyKey: "document-before-close", ReferenceType: "customer_settlement", ReferenceID: "pay-1",
	}
	document, err := f.svc.AdjustRegisterCash(f.ctx, documentReq)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.repo.Update(f.ctx, "CashierSession", "sess-1", map[string]any{"status": "closed"}); err != nil {
		t.Fatal(err)
	}
	if replay, err := f.svc.RecordDrawerCash(f.ctx, drawerReq); err != nil || replay == nil || replay.ID != drawer.ID {
		t.Fatalf("drawer retry after close = %+v, %v", replay, err)
	}
	if replay, err := f.svc.AdjustRegisterCash(f.ctx, documentReq); err != nil || replay == nil || replay.ID != document.ID {
		t.Fatalf("document retry after close = %+v, %v", replay, err)
	}
	drawerReq.IdempotencyKey = "new-drawer-after-close"
	if _, err := f.svc.RecordDrawerCash(f.ctx, drawerReq); !apperr.IsConflict(err) {
		t.Fatalf("new drawer movement after close = %v, want conflict", err)
	}
	_, count, err := f.repo.List(f.ctx, "CashMovement", nil, 10, 0)
	if err != nil || count != 2 {
		t.Fatalf("cash movements after retries = %d, %v", count, err)
	}
}

func TestRecordDrawerCashRejectsUnstorableAmount(t *testing.T) {
	f := newCloseFixture(t, map[string]any{})
	for _, amount := range []float64{0.00001, 0.001, 1e10} {
		_, err := f.svc.RecordDrawerCash(f.ctx, RecordDrawerCashRequest{
			RegisterID: "reg-1", SessionID: "sess-1", MovementType: "cash_in",
			Amount: amount, IdempotencyKey: "invalid-cash",
		})
		if err == nil {
			t.Fatalf("unstorable amount %v accepted", amount)
		}
	}
	_, count, err := f.repo.List(f.ctx, "CashMovement", map[string]any{"register_id": "reg-1"}, 10, 0)
	if err != nil || count != 0 {
		t.Fatalf("invalid amounts created %d cash movements: %v", count, err)
	}
}

func TestRecordDrawerCashNormalizesStorableAmountBeforeReplay(t *testing.T) {
	f := newCloseFixture(t, map[string]any{})
	req := RecordDrawerCashRequest{
		RegisterID: "reg-1", SessionID: "sess-1", MovementType: "cash_in",
		Amount: 1.0000000001, IdempotencyKey: "rounded-cash",
	}
	first, err := f.svc.RecordDrawerCash(f.ctx, req)
	if err != nil || first.Amount != 1 {
		t.Fatalf("first amount = %+v, %v", first, err)
	}
	again, err := f.svc.RecordDrawerCash(f.ctx, req)
	if err != nil || again.ID != first.ID {
		t.Fatalf("rounded retry = %+v, %v", again, err)
	}
}

// A drawer movement on a session names the session's cashier, so the session
// details list who moved the cash instead of "System".
func TestRecordDrawerCashNamesSessionCashier(t *testing.T) {
	f := newCloseFixture(t, map[string]any{"cashier_name": "Test Cashier"})
	_, err := f.svc.RecordDrawerCash(f.ctx, RecordDrawerCashRequest{
		RegisterID: "reg-1", SessionID: "sess-1", MovementType: "cash_in",
		Amount: 5, Reason: "Change Fund", IdempotencyKey: "named-cash",
	})
	if err != nil {
		t.Fatal(err)
	}
	rows, _, err := f.repo.List(f.ctx, "CashMovement", nil, 10, 0)
	if err != nil || len(rows) != 1 || rows[0]["cashier_name"] != "Test Cashier" {
		t.Fatalf("movements = %+v, %v", rows, err)
	}
}

func TestDocumentCashIdempotencySpansRegisters(t *testing.T) {
	f := newCloseFixture(t, map[string]any{})
	f.repo.Seed("Register", map[string]any{
		"id": "reg-2", "tenant_id": "t1", "company_id": "c1", "status": "open", "current_balance": 0.0,
	})
	f.repo.Seed("CashierSession", map[string]any{
		"id": "sess-2", "tenant_id": "t1", "company_id": "c1", "register_id": "reg-2",
		"cashier_id": "emp-u1", "status": "open",
	})
	req := plugincaps.AdjustRegisterCashOpsRequest{
		RegisterID: "reg-1", SessionID: "sess-1", Type: "pay_in", Amount: 10,
		Reason: "customer_settlement", ReferenceType: "customer_settlement", ReferenceID: "pay-1",
		IdempotencyKey: "settle-cash:pay-1",
	}
	if _, err := f.svc.AdjustRegisterCash(f.ctx, req); err != nil {
		t.Fatal(err)
	}
	req.RegisterID, req.SessionID = "reg-2", "sess-2"
	if _, err := f.svc.AdjustRegisterCash(f.ctx, req); !apperr.IsConflict(err) {
		t.Fatalf("document cash key reused on another register = %v, want conflict", err)
	}
	for _, pair := range []struct{ register, session string }{{"reg-1", "sess-1"}, {"reg-2", "sess-2"}} {
		if _, err := f.svc.RecordDrawerCash(f.ctx, RecordDrawerCashRequest{
			RegisterID: pair.register, SessionID: pair.session, MovementType: "cash_in", Amount: 1,
			IdempotencyKey: "terminal-float-key",
		}); err != nil {
			t.Fatalf("terminal cash on %s: %v", pair.register, err)
		}
	}
	_, count, err := f.repo.List(f.ctx, "CashMovement", nil, 10, 0)
	if err != nil || count != 3 {
		t.Fatalf("cash movements after register retries = %d, %v", count, err)
	}
}

// A manager adjustment without a session is refused when the register has an
// open session: the cash would never reach that session's expected cash.
func TestAdjustRegisterCash_RegisterWithOpenSessionNeedsTheSession(t *testing.T) {
	f := newCloseFixture(t, map[string]any{})
	manager := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "m1", Role: "manager"})
	_, err := f.svc.RecordDrawerCash(manager, RecordDrawerCashRequest{RegisterID: "reg-1", MovementType: "cash_in", Amount: 10, IdempotencyKey: "k-no-sess"})
	if !apperr.IsConflict(err) {
		t.Fatalf("adjustment without the open session = %v, want conflict", err)
	}
	if _, err := f.svc.RecordDrawerCash(manager, RecordDrawerCashRequest{RegisterID: "reg-1", SessionID: "sess-1", MovementType: "cash_in", Amount: 10, IdempotencyKey: "k-sess"}); err != nil {
		t.Fatalf("adjustment through the session: %v", err)
	}
}

type openSessionBeforeCashTx struct {
	db.TxManager
	before func()
}

func (m openSessionBeforeCashTx) WithTx(ctx context.Context, fn db.TxFunc) error {
	m.before()
	return m.TxManager.WithTx(ctx, fn)
}

func TestAdjustRegisterCash_SessionOpenedBeforeTransaction(t *testing.T) {
	f := newCloseFixture(t, map[string]any{"status": "closed"})
	manager := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "m1", Role: "manager"})
	f.svc.deps.TxMgr = openSessionBeforeCashTx{TxManager: f.svc.deps.TxMgr, before: func() {
		if _, err := f.repo.Update(manager, "CashierSession", "sess-1", map[string]any{"status": "open"}); err != nil {
			t.Fatal(err)
		}
	}}
	_, err := f.svc.AdjustRegisterCash(manager, plugincaps.AdjustRegisterCashOpsRequest{
		RegisterID: "reg-1", Type: types.CashMovementPayIn, Amount: 10,
		IdempotencyKey: "session-opening-race", ReferenceType: "customer_settlement", ReferenceID: "pay-1",
	})
	if !apperr.IsConflict(err) {
		t.Fatalf("adjustment after session opened = %v, want conflict", err)
	}
	_, count, err := f.repo.List(manager, "CashMovement", nil, 10, 0)
	if err != nil || count != 0 {
		t.Fatalf("cash movements after rejected adjustment = %d, %v", count, err)
	}
}

type changedSessionBeforeCashLock struct {
	types.POSRepository
	repo    *testutil.MockEntityRepository
	changes map[string]any
}

func (r changedSessionBeforeCashLock) LockSessionStatus(ctx context.Context, tenantID, companyID, sessionID string) (string, error) {
	if _, err := r.repo.Update(ctx, "CashierSession", sessionID, r.changes); err != nil {
		return "", err
	}
	return r.POSRepository.LockSessionStatus(ctx, tenantID, companyID, sessionID)
}

func TestRecordDrawerCash_RechecksSessionUnderLock(t *testing.T) {
	for _, tc := range []struct {
		name    string
		changes map[string]any
	}{
		{name: "cashier handoff", changes: map[string]any{"cashier_id": "emp-u2"}},
		{name: "register reassignment", changes: map[string]any{"register_id": "reg-2"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newCloseFixture(t, nil)
			seedCashierEmployee(f.repo, "emp-u2", "u2")
			f.repo.Seed("Register", map[string]any{"id": "reg-2", "tenant_id": "t1", "company_id": "c1", "status": "open"})
			f.svc.posRepo = changedSessionBeforeCashLock{POSRepository: f.svc.posRepo, repo: f.repo, changes: tc.changes}

			_, err := f.svc.RecordDrawerCash(f.ctx, RecordDrawerCashRequest{
				RegisterID: "reg-1", SessionID: "sess-1", MovementType: types.CashMovementCashIn,
				Amount: 10, IdempotencyKey: "cash-race",
			})
			if !apperr.IsForbidden(err) {
				t.Fatalf("adjustment after %s = %v, want forbidden", tc.name, err)
			}
			_, count, listErr := f.repo.List(f.ctx, "CashMovement", nil, 10, 0)
			if listErr != nil || count != 0 {
				t.Fatalf("cash movements after rejected adjustment = %d, %v", count, listErr)
			}
		})
	}
}

type failingCashRepo struct {
	types.POSRepository
}

func (failingCashRepo) SumSessionCashSales(context.Context, string, string, string) (float64, error) {
	return 0, errors.New("db down")
}

func (failingCashRepo) SumSessionsCashSales(context.Context, string, string, []string) (map[string]float64, error) {
	return nil, errors.New("db down")
}

func (failingCashRepo) SumSessionsCashMovements(context.Context, string, string, []string) (map[string]float64, map[string]float64, error) {
	return nil, nil, errors.New("db down")
}

// A ledger read failure aborts the close instead of closing on a guessed
// expected cash.
func TestCloseSession_ExpectedCashErrorAbortsClose(t *testing.T) {
	f := newCloseFixture(t, map[string]any{"opening_balance": 100.0})
	f.svc.posRepo = failingCashRepo{POSRepository: f.svc.posRepo}
	if _, err := f.svc.CloseSession(f.ctx, "sess-1", map[string]any{"session_update": map[string]any{"closing_balance": 100.0}}); err == nil {
		t.Fatal("expected the close to fail")
	}
	stored, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1")
	if stored["status"] != "open" {
		t.Fatalf("failed close changed status to %v", stored["status"])
	}
}

// A force-close takes a manager (pos:admin) or supervisor (pos:approve), on
// any cashier's session; the closer is recorded as the approver.
func TestForceClose_ManagerOrSupervisor(t *testing.T) {
	tests := []struct {
		role    string
		wantErr bool
	}{
		{role: "manager"},
		{role: "supervisor"},
		{role: "cashier", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.role, func(t *testing.T) {
			f := newCloseFixture(t, map[string]any{"opening_balance": 10.0})
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "boss", Role: tc.role})
			_, err := f.svc.ForceCloseSessionFromPayload(ctx, "sess-1", map[string]any{"updates": map[string]any{"status": "force_closed"}})
			stored, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1")
			if tc.wantErr {
				if !apperr.IsForbidden(err) || stored["status"] != "open" {
					t.Fatalf("err = %v, status = %v", err, stored["status"])
				}
				return
			}
			if err != nil || stored["status"] != "force_closed" || stored["closed_by"] != "boss" {
				t.Fatalf("err = %v, stored = %v", err, stored)
			}
			closed := f.outbox.ofType(events.POSessionClosed)
			if len(closed) != 1 || closed[0].Payload["approved_by"] != "boss" {
				t.Fatalf("closed events = %+v", closed)
			}
		})
	}
}

// S2-POS-1: a drop and a float move cash between the drawer and the safe in
// the ledger, and a close's counted variance posts to cash over/short.
func TestDrawerCashIsJournaled(t *testing.T) {
	f := newCloseFixture(t, map[string]any{"opening_balance": 50.0})
	ledger := recordedJournals(t, f.svc)
	if _, err := f.svc.RecordDrawerCash(f.ctx, RecordDrawerCashRequest{RegisterID: "reg-1", SessionID: "sess-1", MovementType: "drop", Amount: 30, IdempotencyKey: "drop-1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.RecordDrawerCash(f.ctx, RecordDrawerCashRequest{RegisterID: "reg-1", SessionID: "sess-1", MovementType: "cash_in", Amount: 5, IdempotencyKey: "in-1"}); err != nil {
		t.Fatal(err)
	}
	// Expected 50 - 30 + 5 = 25; counted 23 is a 2.00 shortage.
	res, err := f.svc.closeSession(f.ctx, "sess-1", sessionCloseInput{counted: f64(23)})
	if err != nil {
		t.Fatal(err)
	}
	if res.variance != -2 {
		t.Fatalf("variance = %v, want -2", res.variance)
	}
	want := [][2]string{{cashAcctSafe, cashAcctDrawer}, {cashAcctDrawer, cashAcctSafe}, {cashAcctOverShort, cashAcctDrawer}}
	amounts := []float64{30, 5, 2}
	if len(ledger.entries) != len(want) {
		t.Fatalf("journals = %+v, want 3", ledger.entries)
	}
	for i, e := range ledger.entries {
		if len(e.Lines) != 2 || e.Lines[0].AccountID != want[i][0] || e.Lines[1].AccountID != want[i][1] ||
			e.Lines[0].Debit != amounts[i] || e.Lines[1].Credit != amounts[i] || e.DedupeKey == "" {
			t.Fatalf("journal %d = %+v, want Dr %s Cr %s %v", i, e, want[i][0], want[i][1], amounts[i])
		}
	}
}

// A drop larger than the drawer's cash is a typing mistake: it would leave the
// drawer negative and book cash to the safe that never existed.
func TestRecordDrawerCashRefusesMoreThanTheDrawerHolds(t *testing.T) {
	f := newCloseFixture(t, map[string]any{"opening_balance": 100.0}, map[string]any{
		"id": "s-cash", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-1",
		"status": "completed", "payment_method": "cash", "total": 30.0,
	})
	drop := func(amount float64, key string) error {
		_, err := f.svc.RecordDrawerCash(f.ctx, RecordDrawerCashRequest{
			RegisterID: "reg-1", SessionID: "sess-1", MovementType: types.CashMovementDrop,
			Amount: amount, Reason: "Safe drop", IdempotencyKey: key,
		})
		return err
	}
	if err := drop(130.01, "too-much"); !apperr.IsBadRequest(err) {
		t.Fatalf("drop above the drawer's cash = %v, want validation error", err)
	}
	if err := drop(130, "all"); err != nil {
		t.Fatalf("drop of the whole drawer: %v", err)
	}
	if err := drop(1, "empty"); !apperr.IsBadRequest(err) {
		t.Fatalf("drop from an empty drawer = %v, want validation error", err)
	}
}

func TestRecordDrawerCashRefusesOverdrawingAClosedRegister(t *testing.T) {
	f := newCloseFixture(t, map[string]any{"status": "closed"})
	manager := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "m1", Role: "admin"})
	drop := func(amount float64, key string) error {
		_, err := f.svc.RecordDrawerCash(manager, RecordDrawerCashRequest{
			RegisterID: "reg-1", MovementType: types.CashMovementDrop,
			Amount: amount, Reason: "Safe drop", IdempotencyKey: key,
		})
		return err
	}
	if err := drop(1000, "too-much"); !apperr.IsBadRequest(err) {
		t.Fatalf("drop above the register's cash = %v, want validation error", err)
	}
	if err := drop(999, "all"); err != nil {
		t.Fatalf("drop of the register's cash: %v", err)
	}
}
