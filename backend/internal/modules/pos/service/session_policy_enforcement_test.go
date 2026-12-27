package service

import (
	"context"
	"errors"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func ctxWithSessionLogic(t *testing.T, output map[string]any) context.Context {
	t.Helper()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "cashier"})
	runner.Register(&stubSessionLogicExecutor{
		result: &runner.Result{Output: output},
	})
	t.Cleanup(func() { runner.Register(nil) })
	return ctx
}

type stubSessionLogicExecutor struct {
	result *runner.Result
}

func (s *stubSessionLogicExecutor) Execute(_ context.Context, _ string, _ map[string]any, _ string) (*runner.Result, error) {
	return s.result, nil
}

func (s *stubSessionLogicExecutor) HasTables(_ context.Context, _ string) (bool, error) {
	return true, nil
}

func (s *stubSessionLogicExecutor) IsPublished(_ context.Context, _ string) (bool, error) {
	return true, nil
}

func approvedBy(id string, err error) func() (string, error) {
	return func() (string, error) { return id, err }
}

func TestEnforcePOSSessionOpenPolicy_NoLogicAllows(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if err := enforcePOSSessionOpenPolicy(ctx, "reg-1", "cashier-1", "cashier", 100, defaultPosSettings, false, approvedBy("", nil)); err != nil {
		t.Fatalf("expected allow: %v", err)
	}
}

func TestEnforcePOSSessionOpenPolicy_BlocksBySessionPolicy(t *testing.T) {
	ctx := ctxWithSessionLogic(t, map[string]any{"allowed": false, "rejection_reason": "float too high"})
	if err := enforcePOSSessionOpenPolicy(ctx, "reg-1", "cashier-1", "cashier", 9000, defaultPosSettings, false, approvedBy("mgr", nil)); err == nil {
		t.Fatal("expected validation error")
	}
}

func TestEnforcePOSSessionOpenPolicy_RequiresVerifiedApprover(t *testing.T) {
	ctx := ctxWithSessionLogic(t, map[string]any{
		"allowed":          true,
		"require_manager":  true,
		"rejection_reason": "manager must approve large float",
	})
	cases := []struct {
		name    string
		approve func() (string, error)
		wantErr bool
	}{
		{"no approval", approvedBy("", nil), true},
		{"rejected token", approvedBy("", apperr.Forbidden("manager approval is invalid or has expired")), true},
		{"verified approver", approvedBy("mgr-1", nil), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := enforcePOSSessionOpenPolicy(ctx, "reg-1", "cashier-1", "cashier", 500, defaultPosSettings, false, tc.approve)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err=%v wantErr=%v", err, tc.wantErr)
			}
			if tc.name == "no approval" {
				var ae *apperr.AppError
				if !errors.As(err, &ae) || ae.Details.(map[string]any)["reason"] != sessionOpenApprovalRequiredReason {
					t.Fatalf("missing approval-required marker: %#v", err)
				}
				d := ae.Details.(map[string]any)
				if d["approval_action"] != "open_session" || d["resource_id"] != "reg-1" || d["amount"] != 500.0 {
					t.Fatalf("opening approval binding: %#v", d)
				}
			}
		})
	}
}

func TestEnforcePOSSessionCloseAmounts(t *testing.T) {
	cases := []struct {
		name     string
		logic    map[string]any
		recount  bool
		approved bool
		wantErr  bool
	}{
		{"variance block", map[string]any{"variance_action": "block", "rejection_reason": "shortage too large"}, false, false, true},
		{"variance block with manager approval", map[string]any{"variance_action": "block", "require_recount": true}, false, true, false},
		{"recount required", map[string]any{"variance_action": "allow", "require_recount": true}, false, false, true},
		{"recount confirmed", map[string]any{"variance_action": "allow", "require_recount": true}, true, false, false},
		{"allow", map[string]any{"variance_action": "allow"}, false, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := ctxWithSessionLogic(t, tc.logic)
			_, err := enforcePOSSessionCloseAmounts(ctx, "sess-1", defaultPosSettings, posSessionCloseAttempt{recountConfirmed: tc.recount}, tc.approved, 800, 1000)
			if tc.name == "variance block" {
				var ae *apperr.AppError
				if !errors.As(err, &ae) {
					t.Fatalf("missing close refusal: %v", err)
				}
				d := ae.Details.(map[string]any)
				if d["approval_action"] != "close_session_with_variance" || d["resource_id"] != "sess-1" || d["amount"] != 200.0 {
					t.Fatalf("closing approval binding: %#v", d)
				}
			}
			if (err != nil) != tc.wantErr {
				t.Fatalf("err=%v wantErr=%v", err, tc.wantErr)
			}
		})
	}
}

// TestEnforcePOSSessionOpenPolicy_OpeningFloatSetting: Settings → POS
// "supervisor approves an opening float above" is off by default; set, a
// cashier opening with more needs a verified approver, and someone who may
// approve sessions opens without one.
func TestEnforcePOSSessionOpenPolicy_OpeningFloatSetting(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	limit := defaultPosSettings
	limit.OpeningFloatApprovalAbove = 1000
	cases := []struct {
		name       string
		rules      posSettings
		float      float64
		mayApprove bool
		approve    func() (string, error)
		wantReason string
	}{
		{"off by default", defaultPosSettings, 1e6, false, approvedBy("", nil), ""},
		{"at the limit", limit, 1000, false, approvedBy("", nil), ""},
		{"above the limit", limit, 1000.5, false, approvedBy("", nil), sessionOpenApprovalRequiredReason},
		{"above the limit, approved", limit, 5000, false, approvedBy("mgr-1", nil), ""},
		{"above the limit, opener may approve", limit, 5000, true, approvedBy("", nil), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := enforcePOSSessionOpenPolicy(ctx, "reg-1", "cashier-1", "cashier", tc.float, tc.rules, tc.mayApprove, tc.approve)
			if got := closeErrReason(err); got != tc.wantReason {
				t.Fatalf("refusal = %q (%v), want %q", got, err, tc.wantReason)
			}
		})
	}
}

func TestRecountConfirmed(t *testing.T) {
	if !recountConfirmed(map[string]any{"recount_confirmed": true}) {
		t.Fatal("expected recount_confirmed to confirm")
	}
	if recountConfirmed(map[string]any{"recountConfirmed": true}) {
		t.Fatal("only recount_confirmed confirms a recount")
	}
}
