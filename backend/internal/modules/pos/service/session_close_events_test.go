package service

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/possettings"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// A counted close stores the drawer's cash in and cash out, and a difference
// over the reason threshold publishes its own workflow trigger.
func TestCloseSession_StoresCashMovementsAndPublishesVarianceExceeded(t *testing.T) {
	f := newCloseFixture(t, map[string]any{"opening_balance": 100.0})
	f.repo.Seed("CashMovement", map[string]any{
		"id": "m-in", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-1",
		"movement_type": types.CashMovementCashIn, "amount": 20.0,
	})
	f.repo.Seed("CashMovement", map[string]any{
		"id": "m-out", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-1",
		"movement_type": types.CashMovementDrop, "amount": 5.0,
	})
	// Expected 100 + 20 − 5 = 115; counted 105 is 10 short (reason 5 < 10 ≤ approval 20).
	res, err := f.svc.closeSession(f.ctx, "sess-1", sessionCloseInput{counted: f64(105), fields: map[string]any{"notes": "Gave wrong change"}})
	if err != nil {
		t.Fatalf("close: %v", err)
	}
	if res.expected != 115 || res.variance != -10 {
		t.Fatalf("expected/variance = %v/%v, want 115/-10", res.expected, res.variance)
	}
	stored, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1")
	if asFloat(stored["cash_in"]) != 20 || asFloat(stored["cash_out"]) != 5 {
		t.Fatalf("stored cash in/out = %v/%v, want 20/5", stored["cash_in"], stored["cash_out"])
	}
	exceeded := f.outbox.ofType(events.POSessionVarianceExceeded)
	if len(exceeded) != 1 {
		t.Fatalf("variance_exceeded events = %d, want 1", len(exceeded))
	}
	payload := exceeded[0].Payload
	if asFloat(payload["variance"]) != -10 || payload["direction"] != "short" || payload["over_approval"] != false {
		t.Fatalf("variance event payload = %v", payload)
	}
	if got := len(f.outbox.ofType(events.POSessionForceClosed)); got != 0 {
		t.Fatalf("a counted close published %d force_closed events", got)
	}
}

func TestCloseSession_BalancedCloseHasNoVarianceEvent(t *testing.T) {
	f := newCloseFixture(t, map[string]any{"opening_balance": 100.0})
	if _, err := f.svc.closeSession(f.ctx, "sess-1", sessionCloseInput{counted: f64(103)}); err != nil {
		t.Fatalf("close: %v", err)
	}
	// 3 over is within the 5 reason threshold.
	if got := len(f.outbox.ofType(events.POSessionVarianceExceeded)); got != 0 {
		t.Fatalf("variance_exceeded events = %d, want 0", got)
	}
}

func TestForceClose_PublishesForceClosed(t *testing.T) {
	f := newCloseFixture(t, map[string]any{"opening_balance": 100.0})
	manager := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "m1", Role: "manager"})
	if _, err := f.svc.ForceCloseSessionFromPayload(manager, "sess-1", map[string]any{"updates": map[string]any{"notes": "Force closed: left"}}); err != nil {
		t.Fatalf("force close: %v", err)
	}
	forced := f.outbox.ofType(events.POSessionForceClosed)
	if len(forced) != 1 || forced[0].Payload["closed_by"] != "m1" || forced[0].Payload["drawer_uncounted"] != true {
		t.Fatalf("force_closed events = %v", forced)
	}
	if got := len(f.outbox.ofType(events.POSessionClosed)); got != 1 {
		t.Fatalf("pos.session.closed events = %d, want 1", got)
	}
	// An uncounted force close is not a cash difference.
	if got := len(f.outbox.ofType(events.POSessionVarianceExceeded)); got != 0 {
		t.Fatalf("variance_exceeded events = %d, want 0", got)
	}
}

func TestUpdateSessionCannotChangeStatus(t *testing.T) {
	f := newCloseFixture(t, map[string]any{"opening_balance": 100.0})
	manager := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "m1", Role: "manager"})
	_, err := f.svc.UpdateSessionFromPayload(manager, "sess-1", map[string]any{"updates": map[string]any{"status": "force_closed"}})
	if !apperr.IsBadRequest(err) {
		t.Fatalf("status update err = %v, want validation", err)
	}
	stored, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1")
	if stored["status"] != "open" {
		t.Fatalf("status = %v, want open", stored["status"])
	}
}

func TestUpdateSessionKeepsClosedSessionNotes(t *testing.T) {
	f := newCloseFixture(t, map[string]any{"opening_balance": 100.0})
	if _, err := f.svc.closeSession(f.ctx, "sess-1", sessionCloseInput{counted: f64(98), fields: map[string]any{"notes": "Gave wrong change"}}); err != nil {
		t.Fatalf("close: %v", err)
	}
	before, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1")
	_, err := f.svc.UpdateSessionFromPayload(f.ctx, "sess-1", map[string]any{"updates": map[string]any{"notes": ""}})
	if !apperr.IsConflict(err) {
		t.Fatalf("notes edit after close err = %v, want conflict", err)
	}
	after, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1")
	if after["notes"] != before["notes"] || before["notes"] == "" {
		t.Fatalf("notes = %q, want the close notes %q kept", after["notes"], before["notes"])
	}
}

func TestNewSessionNumber(t *testing.T) {
	got := newSessionNumber(time.UnixMilli(1791548916539))
	if !regexp.MustCompile(`^SES-48916539-[0-9A-F]{4}$`).MatchString(got) {
		t.Fatalf("session number = %q", got)
	}
}

func TestRemoteApprovalEventRowCarriesNoToken(t *testing.T) {
	amount := 200.0
	row := remoteApprovalEventRow(types.RemoteApproval{
		ID: "apr-1", Status: remoteApprovalApproved,
		Payload: map[string]any{
			"binding":        map[string]any{"action": approval.ActionCashOut, "resource_id": "sess-1", "amount": amount},
			"metadata":       map[string]any{"register_name": "Front"},
			"approval_token": "secret",
		},
	})
	raw, _ := row["raw_payload"].(map[string]any)
	if row["entity_type"] != "POSApproval" || row["entity_id"] != "apr-1" || row["status"] != remoteApprovalApproved {
		t.Fatalf("row = %v", row)
	}
	if raw["reference"] != "Cash out · Front" || raw["amount"] != amount || raw["approval_token"] != nil {
		t.Fatalf("raw_payload = %v", raw)
	}
}

func TestCashOutApprovalLimit(t *testing.T) {
	f := newCloseFixture(t, map[string]any{"opening_balance": 500.0})
	f.repo.Seed("SystemSetting", map[string]any{
		"id": "ss-1", "tenant_id": "t1", "company_id": "c1", "category": possettings.Category,
		"setting_key": possettings.KeyCashOutApprovalThreshold, "setting_value": "100",
	})
	drop := func(ctx context.Context, amount float64, key string) error {
		_, err := f.svc.RecordDrawerCash(ctx, RecordDrawerCashRequest{
			RegisterID: "reg-1", SessionID: "sess-1", MovementType: types.CashMovementDrop,
			Amount: amount, Reason: "Safe drop", IdempotencyKey: key,
		})
		return err
	}
	if err := drop(f.ctx, 80, "k-1"); err != nil {
		t.Fatalf("drop under the limit: %v", err)
	}
	err := drop(f.ctx, 150, "k-2")
	var details map[string]any
	var appErr *apperr.AppError
	if errors.As(err, &appErr) {
		details, _ = appErr.Details.(map[string]any)
	}
	if !apperr.IsForbidden(err) || details["reason"] != cashOutApprovalRequiredReason || details["amount"] != 150.0 {
		t.Fatalf("drop over the limit err = %v details = %v, want cash_out_approval_required", err, details)
	}
	manager := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "m1", Role: "manager"})
	if err := drop(manager, 150, "k-3"); err != nil {
		t.Fatalf("a manager's drop needs no approval: %v", err)
	}
}

// pos.session.closed is the close's record event: it carries the status move,
// and the session write publishes no generic entity event beside it, so a
// workflow on the close and on "any record status changed" starts once.
func TestCloseSession_ClosedEventIsTheRecordChange(t *testing.T) {
	f := newCloseFixture(t, map[string]any{"opening_balance": 100.0})
	if _, err := f.svc.closeSession(f.ctx, "sess-1", sessionCloseInput{counted: f64(100)}); err != nil {
		t.Fatalf("close: %v", err)
	}
	closed := f.outbox.ofType(events.POSessionClosed)
	if len(closed) != 1 {
		t.Fatalf("pos.session.closed events = %d, want 1", len(closed))
	}
	if change, status := events.RecordChangeOf(closed[0]); change != events.RecordUpdated || status != "closed" {
		t.Fatalf("record change = %q/%q, want updated/closed", change, status)
	}
	registerMoved := false
	for _, generic := range []events.Type{events.EntityStatusChanged, events.EntityUpdated} {
		for _, ev := range f.outbox.ofType(generic) {
			if ev.EntityID == "sess-1" {
				t.Fatalf("session close also published %s", generic)
			}
			registerMoved = registerMoved || ev.EntityID == "reg-1"
		}
	}
	// The register's own write still publishes its generic record event.
	if !registerMoved {
		t.Fatal("register close published no record event; the fixture does not record generic events")
	}
}

// A retried approved drop (same idempotency key and token, the first response
// lost) returns the booked movement instead of refusing the spent approval.
func TestCashOutApprovalReplayReturnsTheBookedDrop(t *testing.T) {
	approval.SetSigningSecret("pos-cash-out-replay-test")
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })
	f := newCloseFixture(t, map[string]any{"opening_balance": 500.0})
	f.repo.Seed("SystemSetting", map[string]any{
		"id": "ss-1", "tenant_id": "t1", "company_id": "c1", "category": possettings.Category,
		"setting_key": possettings.KeyCashOutApprovalThreshold, "setting_value": "100",
	})
	f.svc.deps.Registry.Deregister(plugincaps.CapAuthorization)
	f.svc.deps.Registry.Register(plugincaps.CapAuthorization, realAuthzWithApprover{AuthorizationPort: authztest.RealAuthorizationPort(), approver: "mgr-1"})
	amount := 150.0
	tok, err := approval.Issue("mgr-1", "t1", "c1", approval.Binding{Action: approval.ActionCashOut, ResourceID: "sess-1", Amount: &amount}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	req := RecordDrawerCashRequest{
		RegisterID: "reg-1", SessionID: "sess-1", MovementType: types.CashMovementDrop,
		Amount: amount, Reason: "Safe drop", IdempotencyKey: "drop-approved", ApprovalToken: tok,
	}
	first, err := f.svc.RecordDrawerCash(f.ctx, req)
	if err != nil {
		t.Fatalf("approved drop: %v", err)
	}
	again, err := f.svc.RecordDrawerCash(f.ctx, req)
	if err != nil || again == nil || again.ID != first.ID {
		t.Fatalf("retried approved drop = %+v, %v; want the booked movement %s", again, err, first.ID)
	}
	req.IdempotencyKey = "drop-approved-2"
	_, err = f.svc.RecordDrawerCash(f.ctx, req)
	if !apperr.IsForbidden(err) {
		t.Fatalf("a second drop on a spent approval = %v, want forbidden", err)
	}
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("expected *AppError, got %v", err)
	}
	if details, _ := appErr.Details.(map[string]any); details["reason"] != "approval_used" {
		t.Fatalf("refused cash-out approval details = %v, want reason=approval_used", appErr.Details)
	}
	// Closing the session afterwards still lets a retried booked drop replay without failing the shift check.
	if _, uerr := f.repo.Update(f.ctx, "CashierSession", "sess-1", map[string]any{"status": "closed"}); uerr != nil {
		t.Fatal(uerr)
	}
	req.IdempotencyKey = "drop-approved"
	replayedAfterClose, err := f.svc.RecordDrawerCash(f.ctx, req)
	if err != nil || replayedAfterClose == nil || replayedAfterClose.ID != first.ID {
		t.Fatalf("replayed drop after session close = %+v, %v; want booked movement %s", replayedAfterClose, err, first.ID)
	}
	_, count, err := f.repo.List(f.ctx, "CashMovement", map[string]any{"register_id": "reg-1"}, 10, 0)
	if err != nil || count != 1 {
		t.Fatalf("cash movements = %d, %v; want 1", count, err)
	}
}

// The day's end-of-day report reads a closed session's tender rollups, so a
// close records what it took in tenders the sale counters do not keep.
func TestCloseSession_RecordsOtherTakings(t *testing.T) {
	sale := func(id, method string, total float64) map[string]any {
		return map[string]any{"id": id, "tenant_id": "t1", "company_id": "c1", "session_id": "sess-1", "status": "completed", "payment_method": method, "total": total}
	}
	f := newCloseFixture(t, map[string]any{"opening_balance": 100.0},
		sale("s-cash", "cash", 30), sale("s-card", "card", 10), sale("s-gift", "gift_card", 20),
		sale("s-bank", "bank_transfer", 15), sale("s-credit", "store_credit", 4.5))
	if _, err := f.svc.closeSession(f.ctx, "sess-1", sessionCloseInput{counted: f64(130)}); err != nil {
		t.Fatalf("close: %v", err)
	}
	stored, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1")
	if got := asFloat(stored["total_other"]); got != 39.5 {
		t.Fatalf("total_other = %v, want 39.5 (gift card + bank transfer + store credit)", stored["total_other"])
	}
}

// The cash-out limit holds for the session's drops together: a drop split
// into smaller ones still needs a supervisor once the drops pass the limit.
func TestCashOutApprovalLimitIsCumulativePerSession(t *testing.T) {
	f := newCloseFixture(t, map[string]any{"opening_balance": 500.0})
	f.repo.Seed("SystemSetting", map[string]any{
		"id": "ss-1", "tenant_id": "t1", "company_id": "c1", "category": possettings.Category,
		"setting_key": possettings.KeyCashOutApprovalThreshold, "setting_value": "100",
	})
	drop := func(ctx context.Context, amount float64, key string) error {
		_, err := f.svc.RecordDrawerCash(ctx, RecordDrawerCashRequest{
			RegisterID: "reg-1", SessionID: "sess-1", MovementType: types.CashMovementDrop,
			Amount: amount, Reason: "Safe drop", IdempotencyKey: key,
		})
		return err
	}
	if err := drop(f.ctx, 60, "k-1"); err != nil {
		t.Fatalf("first drop under the limit: %v", err)
	}
	if err := drop(f.ctx, 40, "k-2"); err != nil {
		t.Fatalf("drops reaching the limit exactly: %v", err)
	}
	err := drop(f.ctx, 10, "k-3")
	var details map[string]any
	var appErr *apperr.AppError
	if errors.As(err, &appErr) {
		details, _ = appErr.Details.(map[string]any)
	}
	if !apperr.IsForbidden(err) || details["reason"] != cashOutApprovalRequiredReason || details["amount"] != 10.0 || details["session_drops"] != 100.0 {
		t.Fatalf("drop past the session's limit err = %v details = %v, want cash_out_approval_required", err, details)
	}
	// A cash-in is not a drop and does not count.
	if _, err := f.svc.RecordDrawerCash(f.ctx, RecordDrawerCashRequest{
		RegisterID: "reg-1", SessionID: "sess-1", MovementType: types.CashMovementCashIn,
		Amount: 500, Reason: "Float", IdempotencyKey: "k-4",
	}); err != nil {
		t.Fatalf("cash in: %v", err)
	}
	manager := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "m1", Role: "manager"})
	if err := drop(manager, 10, "k-5"); err != nil {
		t.Fatalf("a manager's drop needs no approval: %v", err)
	}
}
