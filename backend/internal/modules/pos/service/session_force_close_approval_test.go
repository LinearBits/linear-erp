package service

import (
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/approval"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

func TestForceCloseSessionApprovalBinding(t *testing.T) {
	approval.SetSigningSecret("semantic-force-close-test")
	approval.SetNonceStore(nil)
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })
	for _, tc := range []struct {
		name, approver, tenant, company, action, resource string
		allowed                                           bool
	}{
		{"valid", "mgr-1", "t1", "c1", approval.ActionForceCloseSession, "sess-1", true},
		{"wrong company", "mgr-1", "t1", "c2", approval.ActionForceCloseSession, "sess-1", false},
		{"wrong tenant", "mgr-1", "t2", "c1", approval.ActionForceCloseSession, "sess-1", false},
		{"wrong action", "mgr-1", "t1", "c1", approval.ActionCloseSession, "sess-1", false},
		{"wrong session", "mgr-1", "t1", "c1", approval.ActionForceCloseSession, "sess-other", false},
		{"own drawer", "u1", "t1", "c1", approval.ActionForceCloseSession, "sess-1", false},
		{"unauthorized approver", "cashier-other", "t1", "c1", approval.ActionForceCloseSession, "sess-1", false},
		{"no approval", "", "t1", "c1", approval.ActionForceCloseSession, "sess-1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newCloseFixture(t, map[string]any{"opening_balance": 100.0})
			f.ctx = userCtx("terminal-user", "cashier")
			auth := realAuthzWithApprover{AuthorizationPort: authztest.RealAuthorizationPort(), approver: "mgr-1"}
			f.svc.authz = auth
			registry := functions.NewRegistry()
			registerPosSessionFunctions(registry, f.svc, auth)
			payload := map[string]any{
				"action": "force_close_session", "session_id": "sess-1",
				"updates": map[string]any{"notes": "Force closed: approved recovery"},
			}
			if tc.approver != "" {
				token, err := approval.Issue(tc.approver, tc.tenant, tc.company, approval.Binding{Action: tc.action, ResourceID: tc.resource}, time.Now())
				if err != nil {
					t.Fatal(err)
				}
				payload["approval_token"] = token
			}
			out, err := dispatchMap(t, registry, f.ctx, "sessionOperations", payload)
			stored, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1")
			if !tc.allowed {
				if !apperr.IsForbidden(err) || stored["status"] != "open" {
					t.Fatalf("refused close: err=%v session=%v", err, stored)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if out["session"] == nil || stored["status"] != "force_closed" || stored["closed_by"] != "mgr-1" || stored["closing_balance"] != nil || stored["variance"] != nil {
				t.Fatalf("close result=%v session=%v", out, stored)
			}
			fresh := newCloseFixture(t, map[string]any{"opening_balance": 100.0})
			fresh.ctx = f.ctx
			fresh.svc.authz = auth
			if _, err := fresh.svc.ForceCloseSessionFromPayload(fresh.ctx, "sess-1", payload); !apperr.IsForbidden(err) {
				t.Fatalf("replay: %v", err)
			}
		})
	}
}

func TestCountedCloseOwnSessionOnClosedRegister(t *testing.T) {
	f := newCloseFixture(t, map[string]any{"opening_balance": 100.0})
	if _, err := f.repo.Update(f.ctx, "Register", "reg-1", map[string]any{"status": "closed"}); err != nil {
		t.Fatal(err)
	}
	registry := functions.NewRegistry()
	registerPosSessionFunctions(registry, f.svc, authztest.RealAuthorizationPort())
	_, err := dispatchMap(t, registry, f.ctx, "sessionOperations", map[string]any{
		"action": "close_session", "session_id": "sess-1", "session_update": map[string]any{"closing_balance": 100.0},
	})
	if err != nil {
		t.Fatal(err)
	}
	stored, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1")
	if stored["status"] != "closed" || stored["closed_by"] != "u1" || asFloat(stored["closing_balance"]) != 100 {
		t.Fatalf("session=%v", stored)
	}
}
