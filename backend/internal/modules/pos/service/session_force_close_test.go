package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// TestForceCloseSession_UsesCloseSession: a manager force-close (the old
// POS's update_session payload) runs the normal close — expected cash from
// the server, register closed, snapshot written, one pos.session.closed — with
// the count optional. An uncounted drawer is recorded as not counted (NULL
// balance and variance), a count of 0 is a real count.
func TestForceCloseSession_UsesCloseSession(t *testing.T) {
	cases := []struct {
		name         string
		updates      map[string]any
		wantUncount  bool
		wantCounted  any
		wantVariance any
		wantMovement float64 // signed; 0 = none
		wantRegister float64
	}{
		{
			name:        "legacy payload, not counted",
			updates:     map[string]any{"closed_at": "2020-01-01T00:00:00Z", "closed_by": "spoof", "closed_by_name": "Mgr", "notes": "Force closed: stuck"},
			wantUncount: true, wantCounted: nil, wantVariance: nil, wantRegister: 140,
		},
		{
			name:        "counted short",
			updates:     map[string]any{"closing_balance": 130.0, "notes": "Force closed: stuck"},
			wantCounted: 130.0, wantVariance: -10.0, wantMovement: -10, wantRegister: 130,
		},
		{
			name:        "counted zero is a count",
			updates:     map[string]any{"closing_balance": 0.0},
			wantCounted: 0.0, wantVariance: -140.0, wantMovement: -140, wantRegister: 0,
		},
		{
			name:        "empty-string balance is not counted",
			updates:     map[string]any{"closing_balance": ""},
			wantUncount: true, wantCounted: nil, wantVariance: nil, wantRegister: 140,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newCloseFixture(t,
				map[string]any{"opening_balance": 100.0, "total_cash": 40.0, "total_sales": 40.0, "total_transactions": 1},
				map[string]any{"id": "sale-1", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-1", "status": "completed", "payment_method": "cash", "total": 40.0})
			manager := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "m1", Role: "manager"})
			updates := map[string]any{"status": "force_closed"}
			for k, v := range tc.updates {
				updates[k] = v
			}
			out, err := f.svc.ForceCloseSessionFromPayload(manager, "sess-1", map[string]any{"action": "force_close_session", "session_id": "sess-1", "updates": updates})
			if err != nil {
				t.Fatalf("force close: %v", err)
			}
			if m, _ := out.(map[string]any); m == nil || m["session"] == nil {
				t.Fatalf("response lost its session: %v", out)
			}
			stored, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1")
			if stored["status"] != "force_closed" || stored["closed_by"] != "m1" || stored["closed_at"] == "2020-01-01T00:00:00Z" {
				t.Fatalf("status/closer = %v/%v/%v", stored["status"], stored["closed_by"], stored["closed_at"])
			}
			if n, ok := tc.updates["notes"]; ok && stored["notes"] != n {
				t.Fatalf("notes = %v", stored["notes"])
			}
			if asFloat(stored["expected_balance"]) != 140 {
				t.Fatalf("expected_balance = %v, want 140", stored["expected_balance"])
			}
			if !sameNumberOrNil(stored["closing_balance"], tc.wantCounted) || !sameNumberOrNil(stored["variance"], tc.wantVariance) {
				t.Fatalf("closing_balance=%v variance=%v, want %v/%v", stored["closing_balance"], stored["variance"], tc.wantCounted, tc.wantVariance)
			}
			reg, _ := f.repo.Get(f.ctx, "Register", "reg-1")
			if reg["status"] != "closed" || asFloat(reg["current_balance"]) != tc.wantRegister {
				t.Fatalf("register = %v", reg)
			}
			mv := f.varianceMovements(t)
			switch {
			case tc.wantMovement == 0 && len(mv) != 0:
				t.Fatalf("unexpected variance movement %v", mv)
			case tc.wantMovement != 0:
				if len(mv) != 1 {
					t.Fatalf("variance movements = %d, want 1", len(mv))
				}
				if got := types.CashMovementSignedAmount(asString(mv[0]["movement_type"]), asFloat(mv[0]["amount"])); got != tc.wantMovement {
					t.Fatalf("movement = %v, want %v", got, tc.wantMovement)
				}
			}
			snaps, _, _ := f.repo.List(f.ctx, "endofdaysnapshot", map[string]any{"session_id": "sess-1"}, 10, 0)
			if len(snaps) != 1 {
				t.Fatalf("snapshots = %d, want 1", len(snaps))
			}
			if got := snapshotPayloadBool(t, snaps[0], "drawer_uncounted"); got != tc.wantUncount {
				t.Fatalf("snapshot drawer_uncounted = %v, want %v", got, tc.wantUncount)
			}
			if tc.wantUncount {
				payload := decodeSnapshotPayload(t, snaps[0]["raw_payload"])
				if payload["closing_balance"] != nil || payload["variance"] != nil {
					t.Fatalf("uncounted snapshot closing_balance/variance = %v/%v, want null", payload["closing_balance"], payload["variance"])
				}
			}
			evs := f.outbox.ofType(events.POSessionClosed)
			if len(evs) != 1 {
				t.Fatalf("pos.session.closed events = %d, want 1", len(evs))
			}
			payload := eventPayloadMap(t, evs[0])
			if payload["force_closed"] != true || payload["status"] != "force_closed" || payload["drawer_uncounted"] != tc.wantUncount {
				t.Fatalf("event payload = %v", payload)
			}
		})
	}
}

func TestForceCloseSession_Refusals(t *testing.T) {
	f := newCloseFixture(t, map[string]any{"opening_balance": 100.0})
	otherCashier := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u2", Role: "cashier"})
	if _, err := f.svc.closeSession(otherCashier, "sess-1", sessionCloseInput{force: true}); !apperr.IsForbidden(err) {
		t.Fatalf("unapproved force close err = %v, want forbidden", err)
	}
	// A cashier's force-close used to be dropped silently and reported success.
	if _, err := f.svc.ForceCloseSessionFromPayload(f.ctx, "sess-1", map[string]any{"updates": map[string]any{"status": "force_closed"}}); !apperr.IsForbidden(err) {
		t.Fatalf("cashier force close err = %v, want forbidden", err)
	}
	// A manager who is the session's own cashier closes it with a count: a
	// force-close would skip the count and the variance policy on their own drawer.
	ownManager := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "manager"})
	if _, err := f.svc.ForceCloseSessionFromPayload(ownManager, "sess-1", map[string]any{"updates": map[string]any{"status": "force_closed"}}); !apperr.IsForbidden(err) {
		t.Fatalf("own-session force close err = %v, want forbidden", err)
	}
	manager := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "m1", Role: "manager"})
	if _, err := f.svc.ForceCloseSessionFromPayload(manager, "sess-1", map[string]any{"updates": map[string]any{"status": "force_closed", "closing_balance": -5.0}}); err == nil {
		t.Fatal("negative count accepted")
	}
	stored, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1")
	if stored["status"] != "open" {
		t.Fatalf("refused force close changed status to %v", stored["status"])
	}
	if _, err := f.svc.ForceCloseSessionFromPayload(manager, "sess-1", map[string]any{"updates": map[string]any{"status": "force_closed"}}); err != nil {
		t.Fatalf("force close: %v", err)
	}
	if _, err := f.svc.ForceCloseSessionFromPayload(manager, "sess-1", map[string]any{"updates": map[string]any{"status": "force_closed"}}); !apperr.IsConflict(err) {
		t.Fatalf("second force close err = %v, want conflict", err)
	}
	if got := len(f.outbox.ofType(events.POSessionClosed)); got != 1 {
		t.Fatalf("pos.session.closed events = %d, want 1", got)
	}
}

func forceCloseBinding(sessionID string) approval.Binding {
	return approval.Binding{Action: approval.ActionForceCloseSession, ResourceID: sessionID}
}

// newApprovedForceCloseFixture is the close fixture whose authorization port
// treats approver as the only user allowed to approve POS session exceptions;
// the caller (cashier u1 / another cashier) has no force-close authority.
func newApprovedForceCloseFixture(t *testing.T, approver string) closeFixture {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	repo.Seed("CashierSession", map[string]any{
		"id": "sess-1", "tenant_id": "t1", "company_id": "c1", "register_id": "reg-1",
		"cashier_id": "emp-u1", "status": "open", "opening_balance": 100.0,
	})
	repo.Seed("Register", map[string]any{"id": "reg-1", "tenant_id": "t1", "company_id": "c1", "status": "open", "current_balance": 999.0})
	outbox := &recordingOutbox{}
	deps := POSTestDeps(crud.NewCRUDPort(repo))
	deps.Outbox = outbox
	overridePort(deps.Registry, plugincaps.CapAuthorization, realAuthzWithApprover{AuthorizationPort: authztest.RealAuthorizationPort(), approver: approver})
	svc := NewService(deps, testPOSRepo(repo)).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "terminal-user", Role: "cashier"})
	return closeFixture{repo: repo, svc: svc, outbox: outbox, ctx: ctx}
}

// TestForceCloseSession_WithApprovalToken: a caller without force-close
// authority (the terminal's own login on the "Clear cashier sessions" screen)
// force-closes with a server-minted force_close_session approval. The approver
// is recorded as the closer; a token for another session, one whose approver
// is the session's own cashier, and no token at all are refused.
func TestForceCloseSession_WithApprovalToken(t *testing.T) {
	approval.SetSigningSecret("pos-force-close-approval-test")
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })

	mint := func(t *testing.T, approver string, b approval.Binding) string {
		t.Helper()
		tok, err := approval.Issue(approver, "t1", "c1", b, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	forceClose := func(f closeFixture, token string) (any, error) {
		payload := map[string]any{"action": "force_close_session", "session_id": "sess-1", "updates": map[string]any{"status": "force_closed", "notes": "Force closed: clear sessions"}}
		if token != "" {
			payload["approval_token"] = token
		}
		return f.svc.ForceCloseSessionFromPayload(f.ctx, "sess-1", payload)
	}

	t.Run("no authority and no token", func(t *testing.T) {
		f := newApprovedForceCloseFixture(t, "mgr-1")
		if _, err := forceClose(f, ""); !apperr.IsForbidden(err) {
			t.Fatalf("err = %v, want forbidden", err)
		}
	})
	t.Run("token for another session", func(t *testing.T) {
		f := newApprovedForceCloseFixture(t, "mgr-1")
		if _, err := forceClose(f, mint(t, "mgr-1", forceCloseBinding("sess-other"))); !apperr.IsForbidden(err) {
			t.Fatalf("err = %v, want forbidden", err)
		}
		if stored, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1"); stored["status"] != "open" {
			t.Fatalf("refused force close changed status to %v", stored["status"])
		}
	})
	t.Run("approver is the session's own cashier", func(t *testing.T) {
		f := newApprovedForceCloseFixture(t, "u1")
		if _, err := forceClose(f, mint(t, "u1", forceCloseBinding("sess-1"))); !apperr.IsForbidden(err) {
			t.Fatalf("err = %v, want forbidden", err)
		}
	})
	t.Run("approver lacks authority", func(t *testing.T) {
		f := newApprovedForceCloseFixture(t, "mgr-1")
		if _, err := forceClose(f, mint(t, "cashier-2", forceCloseBinding("sess-1"))); !apperr.IsForbidden(err) {
			t.Fatalf("err = %v, want forbidden", err)
		}
	})
	t.Run("valid token closes and records the approver", func(t *testing.T) {
		f := newApprovedForceCloseFixture(t, "mgr-1")
		tok := mint(t, "mgr-1", forceCloseBinding("sess-1"))
		out, err := forceClose(f, tok)
		if err != nil {
			t.Fatalf("force close with approval: %v", err)
		}
		if m, _ := out.(map[string]any); m == nil || m["session"] == nil {
			t.Fatalf("response lost its session: %v", out)
		}
		stored, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1")
		if stored["status"] != "force_closed" || stored["closed_by"] != "mgr-1" {
			t.Fatalf("status/closer = %v/%v, want force_closed/mgr-1", stored["status"], stored["closed_by"])
		}
		if stored["closing_balance"] != nil || stored["variance"] != nil {
			t.Fatalf("uncounted force close recorded a count: %v/%v", stored["closing_balance"], stored["variance"])
		}
		if reg, _ := f.repo.Get(f.ctx, "Register", "reg-1"); reg["status"] != "closed" {
			t.Fatalf("register = %v", reg)
		}
		evs := f.outbox.ofType(events.POSessionClosed)
		if len(evs) != 1 {
			t.Fatalf("pos.session.closed events = %d, want 1", len(evs))
		}
		if payload := eventPayloadMap(t, evs[0]); payload["closed_by"] != "mgr-1" || payload["approved_by"] != "mgr-1" || payload["force_closed"] != true {
			t.Fatalf("event payload = %v", payload)
		}
		// The approval is single-use.
		f2 := newApprovedForceCloseFixture(t, "mgr-1")
		if _, err := forceClose(f2, tok); !apperr.IsForbidden(err) {
			t.Fatalf("replayed token err = %v, want forbidden", err)
		}
	})
}

// TestForceCloseSession_SupervisorKeepsDifferentApprover: a till signed in as
// pos_supervisor already has force-close authority. That must not discard a
// different manager's approval — it is the only way to close the supervisor's
// own session — and a token that does not verify must not take the authority
// away for someone else's session.
func TestForceCloseSession_SupervisorKeepsDifferentApprover(t *testing.T) {
	approval.SetSigningSecret("pos-force-close-supervisor-approval-test")
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })

	mint := func(t *testing.T, approver, sessionID string) string {
		t.Helper()
		tok, err := approval.Issue(approver, "t1", "c1", forceCloseBinding(sessionID), time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	asSupervisor := func(f closeFixture, userID string) closeFixture {
		f.ctx = tenant.WithScope(context.Background(), tenant.Scope{
			TenantID: "t1", CompanyID: "c1", UserID: userID, Role: "pos_supervisor",
		})
		return f
	}
	forceClose := func(f closeFixture, token string) (any, error) {
		payload := map[string]any{
			"action": "force_close_session", "session_id": "sess-1",
			"updates": map[string]any{"status": "force_closed", "notes": "Force closed: clear sessions"},
		}
		if token != "" {
			payload["approval_token"] = token
		}
		return f.svc.ForceCloseSessionFromPayload(f.ctx, "sess-1", payload)
	}

	t.Run("different manager closes the supervisor's own session", func(t *testing.T) {
		f := asSupervisor(newApprovedForceCloseFixture(t, "mgr-1"), "u1")
		out, err := forceClose(f, mint(t, "mgr-1", "sess-1"))
		if err != nil {
			t.Fatalf("force close own session with a different manager: %v", err)
		}
		if m, _ := out.(map[string]any); m == nil || m["session"] == nil {
			t.Fatalf("response lost its session: %v", out)
		}
		stored, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1")
		if stored["status"] != "force_closed" || stored["closed_by"] != "mgr-1" {
			t.Fatalf("status/closer = %v/%v, want force_closed/mgr-1", stored["status"], stored["closed_by"])
		}
	})

	t.Run("own session without a different approver stays open", func(t *testing.T) {
		f := asSupervisor(newApprovedForceCloseFixture(t, "mgr-1"), "u1")
		if _, err := forceClose(f, ""); !apperr.IsForbidden(err) {
			t.Fatalf("err = %v, want forbidden", err)
		}
		if stored, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1"); stored["status"] != "open" {
			t.Fatalf("status = %v, want open", stored["status"])
		}
	})

	t.Run("unusable token still lets the supervisor close someone else's session", func(t *testing.T) {
		f := asSupervisor(newApprovedForceCloseFixture(t, "mgr-1"), "sup-1")
		out, err := forceClose(f, mint(t, "mgr-1", "sess-other"))
		if err != nil {
			t.Fatalf("force close with a token for another session: %v", err)
		}
		if m, _ := out.(map[string]any); m == nil || m["session"] == nil {
			t.Fatalf("response lost its session: %v", out)
		}
		stored, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1")
		if stored["status"] != "force_closed" || stored["closed_by"] != "sup-1" {
			t.Fatalf("status/closer = %v/%v, want force_closed/sup-1", stored["status"], stored["closed_by"])
		}
	})

	t.Run("a valid token is recorded even when the caller can force-close", func(t *testing.T) {
		f := asSupervisor(newApprovedForceCloseFixture(t, "mgr-1"), "sup-1")
		if _, err := forceClose(f, mint(t, "mgr-1", "sess-1")); err != nil {
			t.Fatalf("force close: %v", err)
		}
		stored, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1")
		if stored["status"] != "force_closed" || stored["closed_by"] != "mgr-1" {
			t.Fatalf("status/closer = %v/%v, want force_closed/mgr-1", stored["status"], stored["closed_by"])
		}
	})
}

func sameNumberOrNil(got, want any) bool {
	if want == nil {
		return got == nil
	}
	return got != nil && asFloat(got) == asFloat(want)
}

func snapshotPayloadBool(t *testing.T, snap map[string]any, key string) bool {
	t.Helper()
	v, _ := decodeSnapshotPayload(t, snap["raw_payload"])[key].(bool)
	return v
}

func eventPayloadMap(t *testing.T, e events.Event) map[string]any {
	t.Helper()
	if e.Payload == nil {
		t.Fatalf("event has no payload: %+v", e)
	}
	return e.Payload
}
