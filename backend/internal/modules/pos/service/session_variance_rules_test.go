package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/possettings"

	"github.com/LinearBits/linear-erp/internal/platform/approval"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

func closeErrReason(err error) string {
	var ae *apperr.AppError
	if !errors.As(err, &ae) {
		if err == nil {
			return ""
		}
		return err.Error()
	}
	if d, _ := ae.Details.(map[string]any); d != nil {
		if reason, ok := d["reason"].(string); ok {
			return reason
		}
	}
	return ae.Error()
}

// TestCloseSession_VarianceRules: from the reason threshold the closer must
// say why the drawer is off; from the approval threshold the session's own
// cashier needs someone else's approval, while a manager closing another
// cashier's till carries that authority.
func TestCloseSession_VarianceRules(t *testing.T) {
	approval.SetSigningSecret("pos-session-variance-rules-test")
	t.Cleanup(func() { approval.SetSigningSecret("") })

	t.Run("small difference closes without a reason", func(t *testing.T) {
		f := newCloseFixture(t, map[string]any{"opening_balance": 100.0})
		if _, err := f.svc.CloseSession(f.ctx, "sess-1", map[string]any{"session_update": map[string]any{"closing_balance": 98.0}}); err != nil {
			t.Fatalf("close: %v", err)
		}
	})

	t.Run("a difference of exactly the reason threshold closes without a reason", func(t *testing.T) {
		f := newCloseFixture(t, map[string]any{"opening_balance": 100.0})
		if _, err := f.svc.CloseSession(f.ctx, "sess-1", map[string]any{"session_update": map[string]any{"closing_balance": 95.0}}); err != nil {
			t.Fatalf("close: %v", err)
		}
	})

	t.Run("a difference above the reason threshold needs a reason", func(t *testing.T) {
		f := newCloseFixture(t, map[string]any{"opening_balance": 100.0})
		_, err := f.svc.CloseSession(f.ctx, "sess-1", map[string]any{"session_update": map[string]any{"closing_balance": 94.0}})
		if got := closeErrReason(err); got != sessionCloseReasonRequiredReason {
			t.Fatalf("reason = %q, want %q", got, sessionCloseReasonRequiredReason)
		}
		stored, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1")
		if stored["status"] != "open" {
			t.Fatalf("refused close changed status to %v", stored["status"])
		}
		if _, err := f.svc.CloseSession(f.ctx, "sess-1", map[string]any{"session_update": map[string]any{"closing_balance": 94.0, "notes": "Gave too much change"}}); err != nil {
			t.Fatalf("close with reason: %v", err)
		}
	})

	t.Run("the session's cashier needs an approval for a large difference", func(t *testing.T) {
		f := newCloseFixture(t, map[string]any{"opening_balance": 100.0})
		payload := map[string]any{"session_update": map[string]any{"closing_balance": 70.0, "notes": "Unrecorded payout"}}
		_, err := f.svc.CloseSession(f.ctx, "sess-1", payload)
		if got := closeErrReason(err); got != sessionCloseApprovalRequiredReason {
			t.Fatalf("reason = %q, want %q", got, sessionCloseApprovalRequiredReason)
		}
		f.svc.deps.Registry.Deregister(plugincaps.CapAuthorization)
		f.svc.deps.Registry.Register(plugincaps.CapAuthorization, realAuthzWithApprover{AuthorizationPort: authztest.RealAuthorizationPort(), approver: "mgr-1"})
		tok, err := approval.Issue("mgr-1", "t1", "c1", closeSessionBinding("sess-1", 30), time.Now())
		if err != nil {
			t.Fatal(err)
		}
		payload["approval_token"] = tok
		if _, err := f.svc.CloseSession(f.ctx, "sess-1", payload); err != nil {
			t.Fatalf("approved close: %v", err)
		}
	})

	t.Run("a manager closing another cashier's till needs no second approval", func(t *testing.T) {
		f := newCloseFixture(t, map[string]any{"opening_balance": 100.0})
		manager := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "mgr-1", Role: "manager"})
		if _, err := f.svc.CloseSession(manager, "sess-1", map[string]any{"session_update": map[string]any{"closing_balance": 70.0, "notes": "Unrecorded payout"}}); err != nil {
			t.Fatalf("manager close: %v", err)
		}
	})
}

func seedPOSSetting(f closeFixture, key string, value any) {
	f.repo.Seed("SystemSetting", map[string]any{
		"id": "pos-" + key, "tenant_id": "t1", "company_id": "c1",
		"category": "pos", "setting_key": key, "setting_value": value,
	})
}

// TestCloseSession_CompanyVarianceThresholds: the company's Settings → POS
// thresholds replace the defaults on the next close, whatever JSON shape the
// settings page stored them in.
func TestCloseSession_CompanyVarianceThresholds(t *testing.T) {
	approval.SetSigningSecret("pos-session-company-thresholds-test")
	t.Cleanup(func() { approval.SetSigningSecret("") })

	cases := []struct {
		name    string
		reason  any
		approve any
		counted float64
		notes   string
		want    string
	}{
		{name: "3 off with a reason threshold of 2 needs a reason", reason: 2.0, approve: 10.0, counted: 97, want: sessionCloseReasonRequiredReason},
		{name: "3 off with a reason closes", reason: 2.0, approve: 10.0, counted: 97, notes: "Short change"},
		{name: "12 off with an approval threshold of 10 needs a supervisor", reason: 2.0, approve: 10.0, counted: 88, notes: "Payout", want: sessionCloseApprovalRequiredReason},
		{name: "thresholds stored as JSON text", reason: json.RawMessage(`"2"`), approve: json.RawMessage(`10`), counted: 88, notes: "Payout", want: sessionCloseApprovalRequiredReason},
		{name: "a higher approval threshold lets 30 off close with a reason", reason: 5.0, approve: 50.0, counted: 70, notes: "Payout"},
		{name: "a reason threshold of 0 asks for a reason on any difference", reason: 0.0, approve: 20.0, counted: 99.99, want: sessionCloseReasonRequiredReason},
		{name: "a reason threshold of 0 lets a balanced drawer close", reason: 0.0, approve: 0.0, counted: 100},
		{name: "a negative threshold keeps the default", reason: -1.0, approve: 20.0, counted: 97},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newCloseFixture(t, map[string]any{"opening_balance": 100.0})
			seedPOSSetting(f, possettings.KeyVarianceReasonThreshold, tc.reason)
			seedPOSSetting(f, possettings.KeyVarianceApprovalThreshold, tc.approve)
			update := map[string]any{"closing_balance": tc.counted}
			if tc.notes != "" {
				update["notes"] = tc.notes
			}
			_, err := f.svc.CloseSession(f.ctx, "sess-1", map[string]any{"session_update": update})
			if got := closeErrReason(err); got != tc.want {
				t.Fatalf("refusal = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestTillCloseSettings(t *testing.T) {
	t.Run("defaults when the company saved nothing", func(t *testing.T) {
		f := newCloseFixture(t, nil)
		got, err := f.svc.posSettingsFor(f.ctx, "c1")
		if err != nil || got != defaultPosSettings {
			t.Fatalf("settings = %+v, %v; want %+v", got, err, defaultPosSettings)
		}
	})
	t.Run("an approval threshold below the reason threshold lowers it", func(t *testing.T) {
		f := newCloseFixture(t, nil)
		seedPOSSetting(f, possettings.KeyVarianceReasonThreshold, 15.0)
		seedPOSSetting(f, possettings.KeyVarianceApprovalThreshold, 8.0)
		seedPOSSetting(f, possettings.KeyBlindClose, json.RawMessage(`true`))
		got, err := f.svc.posSettingsFor(f.ctx, "c1")
		want := defaultPosSettings
		want.ReasonThreshold, want.ApprovalThreshold, want.BlindClose = 8, 8, true
		if err != nil || got != want {
			t.Fatalf("settings = %+v, %v", got, err)
		}
	})
	t.Run("another company's settings do not apply", func(t *testing.T) {
		f := newCloseFixture(t, nil)
		f.repo.Seed("SystemSetting", map[string]any{
			"id": "other", "tenant_id": "t1", "company_id": "c2",
			"category": "pos", "setting_key": possettings.KeyBlindClose, "setting_value": true,
		})
		got, _ := f.svc.posSettingsFor(f.ctx, "c1")
		if got.BlindClose {
			t.Fatal("blind close leaked from another company")
		}
	})
}

// TestSessionSummary_ReturnsCompanyCloseRules: the POS shows the rules the
// server enforces, including blind close.
func TestSessionSummary_ReturnsCompanyCloseRules(t *testing.T) {
	f := newCloseFixture(t, map[string]any{"opening_balance": 100.0})
	seedPOSSetting(f, possettings.KeyVarianceReasonThreshold, 2.0)
	seedPOSSetting(f, possettings.KeyVarianceApprovalThreshold, 10.0)
	seedPOSSetting(f, possettings.KeyBlindClose, true)
	// A supervisor reads the rules; a blind cashier does not (session_blind_close_test).
	supervisor := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "sup-1", Role: "supervisor"})
	res, err := f.svc.GetSessionSummaryFromPayload(supervisor, "sess-1")
	if err != nil {
		t.Fatal(err)
	}
	summary, _ := res.(map[string]any)["summary"].(map[string]any)
	if summary["variance_reason_threshold"] != 2.0 || summary["variance_approval_threshold"] != 10.0 || summary["blind_close"] != true {
		t.Fatalf("summary close rules = %v / %v / %v", summary["variance_reason_threshold"], summary["variance_approval_threshold"], summary["blind_close"])
	}
}

// TestForceCloseSession_CountedCloseFollowsVarianceRules: a counted force close
// by someone who may not force-close (or by the session's own cashier) follows
// the till-close rules: a note past the reason threshold, and past the
// approval threshold a force-close approval bound to this difference, so an
// approval that names no amount cannot wave a short drawer through. A manager
// closing someone else's till keeps their own authority.
func TestForceCloseSession_CountedCloseFollowsVarianceRules(t *testing.T) {
	approval.SetSigningSecret("pos-force-close-variance-rules-test")
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })

	mint := func(t *testing.T, b approval.Binding) string {
		t.Helper()
		tok, err := approval.Issue("mgr-1", "t1", "c1", b, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	forceClose := func(f closeFixture, ctx context.Context, counted float64, note, token string) error {
		updates := map[string]any{"status": "force_closed", "closing_balance": counted}
		if note != "" {
			updates["notes"] = note
		}
		payload := map[string]any{"action": "force_close_session", "session_id": "sess-1", "updates": updates}
		if token != "" {
			payload["approval_token"] = token
		}
		_, err := f.svc.ForceCloseSessionFromPayload(ctx, "sess-1", payload)
		return err
	}
	status := func(f closeFixture) any {
		stored, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1")
		return stored["status"]
	}
	bound := func(amount float64) approval.Binding {
		b := forceCloseBinding("sess-1")
		b.Amount = &amount
		return b
	}
	ownCashier := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier"})

	t.Run("an approval without the amount does not cover a short drawer", func(t *testing.T) {
		f := newApprovedForceCloseFixture(t, "mgr-1")
		err := forceClose(f, f.ctx, 70, "Force closed: requested by cashier", mint(t, forceCloseBinding("sess-1")))
		if got := closeErrReason(err); got != sessionCloseApprovalRequiredReason {
			t.Fatalf("reason = %q, want %q", got, sessionCloseApprovalRequiredReason)
		}
		var ae *apperr.AppError
		if !errors.As(err, &ae) {
			t.Fatalf("err = %v", err)
		}
		if d, _ := ae.Details.(map[string]any); d["approval_action"] != approval.ActionForceCloseSession || d["amount"] != 30.0 || d["resource_id"] != "sess-1" {
			t.Fatalf("details = %v, want the force-close approval bound to 30", ae.Details)
		}
		if got := status(f); got != "open" {
			t.Fatalf("refused force close changed status to %v", got)
		}
	})
	t.Run("an approval for the difference closes it", func(t *testing.T) {
		f := newApprovedForceCloseFixture(t, "mgr-1")
		if err := forceClose(f, f.ctx, 70, "Force closed: requested by cashier", mint(t, bound(30))); err != nil {
			t.Fatalf("force close with a bound approval: %v", err)
		}
		if got := status(f); got != "force_closed" {
			t.Fatalf("status = %v", got)
		}
	})
	t.Run("the session's own cashier needs it too", func(t *testing.T) {
		f := newApprovedForceCloseFixture(t, "mgr-1")
		err := forceClose(f, ownCashier, 70, "Force closed: my drawer", mint(t, forceCloseBinding("sess-1")))
		if got := closeErrReason(err); got != sessionCloseApprovalRequiredReason {
			t.Fatalf("reason = %q, want %q", got, sessionCloseApprovalRequiredReason)
		}
	})
	t.Run("a difference past the reason threshold needs a note", func(t *testing.T) {
		f := newApprovedForceCloseFixture(t, "mgr-1")
		err := forceClose(f, f.ctx, 94, "", mint(t, forceCloseBinding("sess-1")))
		if got := closeErrReason(err); got != sessionCloseReasonRequiredReason {
			t.Fatalf("reason = %q, want %q", got, sessionCloseReasonRequiredReason)
		}
	})
	t.Run("a small difference closes on the plain approval", func(t *testing.T) {
		f := newApprovedForceCloseFixture(t, "mgr-1")
		if err := forceClose(f, f.ctx, 98, "", mint(t, forceCloseBinding("sess-1"))); err != nil {
			t.Fatalf("force close: %v", err)
		}
	})
	t.Run("a manager closing someone else's till keeps today's authority", func(t *testing.T) {
		f := newApprovedForceCloseFixture(t, "mgr-1")
		manager := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "mgr-2", Role: "manager"})
		if err := forceClose(f, manager, 70, "", ""); err != nil {
			t.Fatalf("manager force close: %v", err)
		}
	})
}
