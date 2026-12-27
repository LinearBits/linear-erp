package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/process"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestNormalizePosInitMode(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in      string
		want    posInitMode
		wantErr bool
	}{
		{"full", posModeFull, false},
		{"", posModeFull, false},
		{"essential", posModeEssential, false},
		{"offline", "", true},
		{"register_only", posModeRegisterOnly, false},
		{"bogus", "", true},
	}
	for _, tc := range tests {
		got, err := normalizePosInitMode(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("expected error for %q", tc.in)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Fatalf("normalizePosInitMode(%q) = %v, %v want %v", tc.in, got, err, tc.want)
		}
	}
}

func TestEvaluatePOSSessionOpenPolicy_BlocksWhenLogicSaysSo(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", Role: "cashier"})
	runner.Register(&stubPOSLogicExecutor{
		result: &runner.Result{Output: map[string]any{"allowed": false, "rejection_reason": "drawer locked"}},
	})
	t.Cleanup(func() { runner.Register(nil) })

	out := evaluatePOSSessionOpenPolicy(ctx, "reg-1", "cashier-1", "cashier", 100, defaultPosSettings)
	if out.Allowed || out.RejectionReason == "" || !out.UsedLogic {
		t.Fatalf("out=%+v", out)
	}
}

// A till session's JWT role is a pos_* marker; the policy tables are written
// for the ERP role it stands in for.
func TestSessionPolicies_ReadTheERPRoleOfATillSession(t *testing.T) {
	for marker, want := range map[string]string{
		"pos_cashier": "cashier", "pos_supervisor": "supervisor", "pos_admin": "company_admin", "manager": "manager",
	} {
		exec := &stubPOSLogicExecutor{result: &runner.Result{Output: map[string]any{"allowed": true}}}
		runner.Register(exec)
		ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", Role: marker})

		evaluatePOSSessionOpenPolicy(ctx, "reg-1", "cashier-1", tenant.FromContext(ctx).Role, 9000, defaultPosSettings)
		if got := exec.input["cashier_role"]; got != want {
			t.Errorf("open policy for %s saw cashier_role %v, want %s", marker, got, want)
		}
		evaluatePOSSessionClosePolicy(ctx, "sess-1", 100, 100, defaultPosSettings, posSessionCloseAttempt{})
		if got := exec.input["cashier_role"]; got != want {
			t.Errorf("close policy for %s saw cashier_role %v, want %s", marker, got, want)
		}
	}
	t.Cleanup(func() { runner.Register(nil) })
}

// startCountingProcessRunner would hand back a stale "allow" for every start.
type startCountingProcessRunner struct {
	process.Runner
	starts int
}

func (r *startCountingProcessRunner) Start(context.Context, string, map[string]any, string) (*process.ProcessRun, error) {
	r.starts++
	return &process.ProcessRun{Status: "success", Output: map[string]any{"variance_action": "allow"}}, nil
}

// The close policy is evaluated on the published rule every time (preview
// and close alike) and never starts a process run keyed by the session: such
// a run would replay its first answer and wait on a signal nobody sends.
func TestEvaluatePOSSessionClosePolicy_StartsNoProcessRun(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", Role: "cashier"})
	runs := &startCountingProcessRunner{}
	process.Register(runs)
	runner.Register(&stubPOSLogicExecutor{
		result: &runner.Result{Output: map[string]any{"variance_action": "block", "require_recount": true}},
	})
	t.Cleanup(func() { process.Register(nil); runner.Register(nil) })

	for range 2 {
		out := evaluatePOSSessionClosePolicy(ctx, "sess-1", 90, 100, defaultPosSettings, posSessionCloseAttempt{})
		if out.VarianceAction != "block" || !out.RequireRecount || !out.UsedLogic {
			t.Fatalf("close policy = %+v, want the published rule's block with a recount", out)
		}
	}
	if runs.starts != 0 {
		t.Fatalf("close policy started %d process runs, want none", runs.starts)
	}
}

// The session rules see the company's Settings → POS thresholds, so a rule
// written against them follows the settings page.
func TestSessionPolicies_SeeTheCompanyThresholds(t *testing.T) {
	exec := &stubPOSLogicExecutor{result: &runner.Result{Output: map[string]any{"allowed": true}}}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", Role: "cashier"})
	rules := posSettings{ReasonThreshold: 7, ApprovalThreshold: 300, OpeningFloatApprovalAbove: 2500}

	evaluatePOSSessionOpenPolicy(ctx, "reg-1", "cashier-1", "cashier", 100, rules)
	if got := exec.input["opening_float_approval_above"]; got != 2500.0 {
		t.Errorf("open rule saw opening_float_approval_above %v, want 2500", got)
	}
	evaluatePOSSessionClosePolicy(ctx, "sess-1", 860, 1000, rules, posSessionCloseAttempt{})
	for key, want := range map[string]float64{
		"variance_reason_threshold": 7, "variance_approval_threshold": 300, "shortage": 140,
	} {
		if got := exec.input[key]; got != want {
			t.Errorf("close rule saw %s %v, want %v", key, got, want)
		}
	}
	evaluatePOSSessionClosePolicy(ctx, "sess-1", 1010, 1000, rules, posSessionCloseAttempt{})
	if got := exec.input["shortage"]; got != 0.0 {
		t.Errorf("an over drawer has shortage %v, want 0", got)
	}
}

func TestMapSessionCloseOutput(t *testing.T) {
	t.Parallel()
	out := mapSessionCloseOutput(map[string]any{
		"require_recount": true, "variance_action": "block", "rejection_reason": "variance",
	})
	if !out.RequireRecount || out.VarianceAction != "block" || out.RejectionReason != "variance" {
		t.Fatalf("got %+v", out)
	}
}

// A till opens and closes although its rule cannot run or decides nothing. The
// limit for opening floats of Settings → POS holds all the same.
func TestSessionPolicies_LeaveItToTheSettingsWithoutAnAnswer(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", Role: "cashier"})
	t.Cleanup(func() { runner.Register(nil) })
	nobody := func() (string, error) { return "", nil }
	rules := posSettings{OpeningFloatApprovalAbove: 500}
	for what, result := range map[string]*runner.Result{
		"cannot run": {Error: "zen evaluation failed"}, "answers nothing": {Output: map[string]any{}},
	} {
		runner.Register(&stubPOSLogicExecutor{result: result})
		if err := enforcePOSSessionOpenPolicy(ctx, "reg-1", "cashier-1", "cashier", 100, rules, false, nobody); err != nil {
			t.Errorf("a rule that %s keeps the register closed: %v", what, err)
		}
		if err := enforcePOSSessionOpenPolicy(ctx, "reg-1", "cashier-1", "cashier", 900, rules, false, nobody); err == nil {
			t.Errorf("with a rule that %s a float over the limit needs nobody", what)
		}
		if warning, err := enforcePOSSessionCloseAmounts(ctx, "sess-1", rules, posSessionCloseAttempt{}, false, 98, 100); err != nil || warning != "" {
			t.Errorf("a rule that %s keeps the register open: %q, %v", what, warning, err)
		}
	}
}

func TestResolveCashierRole(t *testing.T) {
	t.Parallel()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{BaseRoleType: "supervisor"})
	if got := tenant.EffectiveRole(ctx, "cashier"); got != "supervisor" {
		t.Fatalf("got %q", got)
	}
}

type stubPOSLogicExecutor struct {
	result *runner.Result
	input  map[string]any
}

func (s *stubPOSLogicExecutor) Execute(_ context.Context, _ string, input map[string]any, _ string) (*runner.Result, error) {
	s.input = input
	return s.result, nil
}

func (s *stubPOSLogicExecutor) HasTables(_ context.Context, _ string) (bool, error) {
	return true, nil
}

func (s *stubPOSLogicExecutor) IsPublished(_ context.Context, _ string) (bool, error) {
	return true, nil
}
