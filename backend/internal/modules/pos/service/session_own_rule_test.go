package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// sessionRuleFrom publishes one answer for every rule, as if it came from the
// company's own revision ("company") or from the platform's default.
func sessionRuleFrom(t *testing.T, source string, output map[string]any) *stubPOSLogicExecutor {
	t.Helper()
	exec := &stubPOSLogicExecutor{result: &runner.Result{Output: output, Trace: map[string]any{"source": source}}}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })
	return exec
}

func signedApprovals(t *testing.T) {
	t.Helper()
	approval.SetSigningSecret("own-session-rule-test")
	approval.SetNonceStore(nil)
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })
}

func TestOpenSession_AClosedRegisterOpenedAgainAnswersToTheCompanysRule(t *testing.T) {
	signedApprovals(t)
	token := func(amount float64) string {
		raw, err := approval.Issue("mgr-1", "t1", "c1", approval.Binding{Action: approval.ActionOpenSession, ResourceID: "reg-1", Amount: &amount}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	refuse := map[string]any{"allowed": false, "require_manager": false, "rejection_reason": "This till is closed for stocktaking"}
	askManager := map[string]any{"allowed": true, "require_manager": true, "rejection_reason": "A manager opens this till"}
	for _, tc := range []struct {
		name, source, register, token string
		answer                        map[string]any
		wantErr, wantStatus           string
	}{
		{"own rule refuses", "company", "closed", "", refuse, "This till is closed for stocktaking", "closed"},
		{"platform default is not asked twice", "platform", "closed", "", refuse, "", "open"},
		{"a till that is open already stays the same session", "company", "open", "", refuse, "", "open"},
		{"own rule asks a manager", "company", "closed", "", askManager, "A manager opens this till", "closed"},
		{"a manager approved the session's own float", "company", "closed", token(40), askManager, "", "open"},
		{"the approval is for another float", "company", "closed", token(99), askManager, approval.RefusalMessage(approval.ErrBinding), "closed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			seedCashierEmployee(repo, "emp-u1", "u1")
			repo.Seed("Register", map[string]any{
				"id": "reg-1", "tenant_id": "t1", "company_id": "c1", "status": tc.register, "current_balance": 40.0,
			})
			repo.Seed("CashierSession", map[string]any{
				"id": "sess-own", "tenant_id": "t1", "company_id": "c1", "register_id": "reg-1",
				"cashier_id": "emp-u1", "status": "open", "opening_balance": 40.0,
			})
			svc := newPOSTestService(repo)
			svc.(*DefaultService).authz = realAuthzWithApprover{AuthorizationPort: authztest.RealAuthorizationPort(), approver: "mgr-1"}
			exec := sessionRuleFrom(t, tc.source, tc.answer)
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier"})

			_, err := svc.OpenSession(ctx, types.OpenSessionRequest{RegisterID: "reg-1", CashierID: "emp-u1", OpeningBalance: 99, ApprovalToken: tc.token})
			if tc.wantErr == "" && err != nil || tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("open: %v, want %q", err, tc.wantErr)
			}
			reg, _ := repo.Get(ctx, "Register", "reg-1")
			if reg["status"] != tc.wantStatus {
				t.Fatalf("register is %v, want %s", reg["status"], tc.wantStatus)
			}
			if tc.register == "closed" && exec.input["opening_float"] != 40.0 {
				t.Fatalf("the rule saw a float of %v, want the 40 the session opened with", exec.input["opening_float"])
			}
			if tc.register == "open" && exec.input != nil {
				t.Fatalf("a till that is open was judged again: %v", exec.input)
			}
		})
	}
}

func TestCloseRule_IsToldHowTheTillIsClosed(t *testing.T) {
	exec := sessionRuleFrom(t, "company", map[string]any{"variance_action": "allow", "require_recount": false})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", Role: "manager"})

	evaluatePOSSessionClosePolicy(ctx, "sess-1", 90, 100, defaultPosSettings, posSessionCloseAttempt{recountConfirmed: true})
	for key, want := range map[string]any{
		"recount_confirmed": true, "forced": false, "drawer_counted": true, "counted_cash": 90.0, "shortage": 10.0, "require_recount": false,
	} {
		if got := exec.input[key]; got != want {
			t.Errorf("a counted close: the rule saw %s %v, want %v", key, got, want)
		}
	}
	// Nobody counted this drawer, so no cash is known to be missing.
	evaluatePOSSessionClosePolicy(ctx, "sess-1", 0, 100, defaultPosSettings, posSessionCloseAttempt{forced: true, drawerUncounted: true})
	for key, want := range map[string]any{
		"recount_confirmed": false, "forced": true, "drawer_counted": false, "counted_cash": 100.0, "shortage": 0.0, "variance": 0.0,
	} {
		if got := exec.input[key]; got != want {
			t.Errorf("an uncounted close: the rule saw %s %v, want %v", key, got, want)
		}
	}
}

func TestCloseSession_KeepsTheWarningOfTheCompanysRule(t *testing.T) {
	warn := map[string]any{"variance_action": "warn", "require_recount": false, "rejection_reason": "The drawer is short"}
	for _, tc := range []struct {
		name, source, note, want, wantNotes string
	}{
		{"own rule", "company", "", "The drawer is short", "Opened by Mona\nWarning at the close: The drawer is short"},
		{"own rule beside the closer's note", "tenant", "Gave wrong change", "The drawer is short", "Opened by Mona\nGave wrong change\nWarning at the close: The drawer is short"},
		{"platform default", "platform", "", "", "Opened by Mona"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newCloseFixture(t, map[string]any{"opening_balance": 100.0, "notes": "Opened by Mona"})
			sessionRuleFrom(t, tc.source, warn)
			update := map[string]any{"closing_balance": 98.0}
			if tc.note != "" {
				update["notes"] = tc.note
			}
			out, err := f.svc.CloseSession(f.ctx, "sess-1", map[string]any{"session_update": update})
			if err != nil {
				t.Fatalf("a warning let the close go through: %v", err)
			}
			answer := out.(map[string]any)
			if got, _ := answer["warning"].(string); got != tc.want {
				t.Fatalf("the till was told %q, want %q", got, tc.want)
			}
			stored, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1")
			if stored["status"] != "closed" || stored["notes"] != tc.wantNotes {
				t.Fatalf("session is %v with notes %q, want closed with %q", stored["status"], stored["notes"], tc.wantNotes)
			}
		})
	}
}

func TestForceClose_AnswersToTheCompanysRule(t *testing.T) {
	signedApprovals(t)
	block := map[string]any{"variance_action": "block", "require_recount": false, "rejection_reason": "Two managers close a till that is short"}
	recount := map[string]any{"variance_action": "allow", "require_recount": true, "rejection_reason": "Count it twice"}
	manager := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "m1", Role: "manager"})
	for _, tc := range []struct {
		name, source         string
		answer               map[string]any
		recounted, approved  bool
		wantReason, wantText string
	}{
		{name: "own rule blocks", source: "company", answer: block, wantReason: sessionCloseApprovalRequiredReason, wantText: "Two managers close a till that is short"},
		{name: "another manager approved", source: "company", answer: block, approved: true},
		{name: "own rule asks for a second count", source: "company", answer: recount, wantReason: sessionCloseRecountRequiredReason, wantText: "Count it twice"},
		{name: "counted a second time", source: "company", answer: recount, recounted: true},
		{name: "platform default does not judge a forced close", source: "platform", answer: block},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newCloseFixture(t, map[string]any{"opening_balance": 100.0})
			f.svc.authz = realAuthzWithApprover{AuthorizationPort: authztest.RealAuthorizationPort(), approver: "mgr-2"}
			exec := sessionRuleFrom(t, tc.source, tc.answer)
			payload := map[string]any{"session_id": "sess-1", "updates": map[string]any{"closing_balance": 90.0}}
			if tc.recounted {
				payload["recount_confirmed"] = true
			}
			if tc.approved {
				amount := 10.0
				token, err := approval.Issue("mgr-2", "t1", "c1", approval.Binding{Action: approval.ActionForceCloseSession, ResourceID: "sess-1", Amount: &amount}, time.Now())
				if err != nil {
					t.Fatal(err)
				}
				payload["approval_token"] = token
			}
			_, err := f.svc.ForceCloseSessionFromPayload(manager, "sess-1", payload)
			if exec.input["forced"] != true || exec.input["recount_confirmed"] != tc.recounted {
				t.Fatalf("the rule saw forced=%v recount_confirmed=%v", exec.input["forced"], exec.input["recount_confirmed"])
			}
			stored, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1")
			if tc.wantReason == "" {
				if err != nil || stored["status"] != "force_closed" {
					t.Fatalf("forced close: %v, session %v", err, stored["status"])
				}
				return
			}
			var refused *apperr.AppError
			if !errors.As(err, &refused) || refused.Message != tc.wantText || closeErrReason(err) != tc.wantReason || stored["status"] != "open" {
				t.Fatalf("forced close: %v (%s), session %v", err, closeErrReason(err), stored["status"])
			}
			if details := refused.Details.(map[string]any); tc.wantReason == sessionCloseApprovalRequiredReason &&
				(details["approval_action"] != approval.ActionForceCloseSession || details["resource_id"] != "sess-1" || details["amount"] != 10.0) {
				t.Fatalf("what a second manager has to approve: %v", details)
			}
		})
	}
}
