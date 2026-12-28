package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/possettings"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// blindFigureKeys are the summary figures a blind closer must not read before
// the close: the expected cash, the takings and the thresholds.
var blindFigureKeys = []string{
	"expected_cash", "total_sales", "total_cash", "total_card", "net_sales",
	"variance_reason_threshold", "variance_approval_threshold",
}

// TestBlindClose_ReadsHideTheFiguresFromTheCashier: with blind close on, the
// session's own cashier reads no expected cash, takings or thresholds for an
// open session, from the summary or the session record; a supervisor does.
func TestBlindClose_ReadsHideTheFiguresFromTheCashier(t *testing.T) {
	f := newCloseFixture(t, map[string]any{"opening_balance": 100.0, "total_cash": 40.0, "total_sales": 40.0})
	seedPOSSetting(f, possettings.KeyBlindClose, true)

	res, err := f.svc.GetSessionSummaryFromPayload(f.ctx, "sess-1")
	if err != nil {
		t.Fatal(err)
	}
	out := res.(map[string]any)
	summary := out["summary"].(map[string]any)
	for _, key := range blindFigureKeys {
		if _, ok := summary[key]; ok {
			t.Errorf("cashier's blind summary carries %s = %v", key, summary[key])
		}
	}
	if summary["blind_close"] != true {
		t.Fatalf("blind_close = %v, want true", summary["blind_close"])
	}
	session := out["session"].(map[string]any)
	got, err := f.svc.GetSessionFromPayload(f.ctx, "sess-1")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []map[string]any{session, got.(map[string]any)["session"].(map[string]any)} {
		for _, key := range []string{"total_cash", "total_sales", "expected_balance"} {
			if v, ok := row[key]; ok && v != nil {
				t.Errorf("cashier's blind session record carries %s = %v", key, v)
			}
		}
	}

	list, err := f.svc.GetSessions(f.ctx, types.GetSessionsRequest{Status: "open"})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Sessions) != 1 || list.Sessions[0].DisplayBalance != 0 || list.Sessions[0].TotalCash != 0 || list.Sessions[0].TotalSales != 0 {
		t.Fatalf("cashier's blind session list carries figures: %+v", list.Sessions)
	}

	supervisor := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "sup-1", Role: "supervisor"})
	res, err = f.svc.GetSessionSummaryFromPayload(supervisor, "sess-1")
	if err != nil {
		t.Fatal(err)
	}
	if summary := res.(map[string]any)["summary"].(map[string]any); summary["expected_cash"] == nil || summary["variance_approval_threshold"] == nil {
		t.Fatalf("supervisor's summary lost its figures: %v", summary)
	}
}

// TestBlindClose_TheFirstCountIsFinal: a blind closer's first count is the
// count: the refusal that asks for a note or an approval names the difference,
// a different count afterwards is refused, and the approval binds to the
// server's difference.
func TestBlindClose_TheFirstCountIsFinal(t *testing.T) {
	approval.SetSigningSecret("pos-blind-close-count-test")
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })
	f := newCloseFixture(t, map[string]any{"opening_balance": 100.0})
	seedPOSSetting(f, possettings.KeyBlindClose, true)
	closeWith := func(counted float64, note, token string) error {
		payload := map[string]any{"session_update": map[string]any{"closing_balance": counted, "notes": note}}
		if token != "" {
			payload["approval_token"] = token
		}
		_, err := f.svc.CloseSession(f.ctx, "sess-1", payload)
		return err
	}

	err := closeWith(70, "", "")
	if got := closeErrReason(err); got != sessionCloseReasonRequiredReason {
		t.Fatalf("reason = %q, want %q", got, sessionCloseReasonRequiredReason)
	}
	var ae *apperr.AppError
	if !errors.As(err, &ae) || ae.Details.(map[string]any)["variance"] != -30.0 {
		t.Fatalf("refusal does not name the difference: %v", err)
	}
	if got := closeErrReason(closeWith(100, "Recounted", "")); got != sessionCloseCountSubmittedReason {
		t.Fatalf("a changed count = %q, want %q", got, sessionCloseCountSubmittedReason)
	}
	err = closeWith(70, "Paid a supplier from the drawer", "")
	if got := closeErrReason(err); got != sessionCloseApprovalRequiredReason {
		t.Fatalf("reason = %q, want %q", got, sessionCloseApprovalRequiredReason)
	}
	if !errors.As(err, &ae) || ae.Details.(map[string]any)["amount"] != 30.0 {
		t.Fatalf("approval refusal does not name the amount: %v", err)
	}
	f.svc.deps.Registry.Deregister(plugincaps.CapAuthorization)
	f.svc.deps.Registry.Register(plugincaps.CapAuthorization, realAuthzWithApprover{AuthorizationPort: authztest.RealAuthorizationPort(), approver: "mgr-1"})
	tok, err := approval.Issue("mgr-1", "t1", "c1", closeSessionBinding("sess-1", 30), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := closeWith(70, "Paid a supplier from the drawer", tok); err != nil {
		t.Fatalf("approved close: %v", err)
	}
}

// TestBlindClose_AForceCloseApprovalKeepsTheCount: a blind closer who learned
// the difference from a refused close cannot replace the count on record by
// force-closing on a supervisor's plain approval. A supervisor closing in their
// own name counts afresh.
func TestBlindClose_AForceCloseApprovalKeepsTheCount(t *testing.T) {
	approval.SetSigningSecret("pos-blind-force-close-test")
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })
	f := newApprovedForceCloseFixture(t, "mgr-1")
	seedPOSSetting(f, possettings.KeyBlindClose, true)
	if _, err := f.repo.Update(f.ctx, "CashierSession", "sess-1", map[string]any{"raw_payload": map[string]any{"blind_count": 70.0}}); err != nil {
		t.Fatal(err)
	}
	forceClose := func(ctx context.Context, token string) error {
		payload := map[string]any{"action": "force_close_session", "session_id": "sess-1", "updates": map[string]any{
			"status": "force_closed", "closing_balance": 100.0, "notes": "Force closed: recounted",
		}}
		if token != "" {
			payload["approval_token"] = token
		}
		_, err := f.svc.ForceCloseSessionFromPayload(ctx, "sess-1", payload)
		return err
	}
	tok, err := approval.Issue("mgr-1", "t1", "c1", forceCloseBinding("sess-1"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if got := closeErrReason(forceClose(f.ctx, tok)); got != sessionCloseCountSubmittedReason {
		t.Fatalf("a recount on a force-close approval = %q, want %q", got, sessionCloseCountSubmittedReason)
	}
	if stored, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1"); stored["status"] != "open" {
		t.Fatalf("refused force close changed status to %v", stored["status"])
	}
	supervisor := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "sup-1", Role: "supervisor"})
	if err := forceClose(supervisor, ""); err != nil {
		t.Fatalf("supervisor's own force close: %v", err)
	}
}
