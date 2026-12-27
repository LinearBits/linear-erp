package service

import (
	"context"
	"encoding/json"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/bookings/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// cancellationRule answers bookings.cancellation_policy from a function, as a
// rule written in source.
type cancellationRule struct {
	source string
	texts  []string
	answer func(in map[string]any) map[string]any
	asked  []map[string]any
}

func (r *cancellationRule) Execute(_ context.Context, key string, in map[string]any, _ string) (*runner.Result, error) {
	if key != bookingsCancellationPolicyLogicKey {
		return &runner.Result{}, nil
	}
	r.asked = append(r.asked, in)
	return &runner.Result{Output: r.answer(in), Trace: map[string]any{"source": r.source, "revision": 3}}, nil
}
func (*cancellationRule) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*cancellationRule) IsPublished(context.Context, string) (bool, error) { return true, nil }
func (r *cancellationRule) Own(context.Context, string) (bool, error) {
	return r.source == "company", nil
}
func (r *cancellationRule) OwnTexts(context.Context, string) ([]string, error) {
	return r.texts, nil
}

// lateRule keeps 60 percent, or 25, of what is given up less than a day ahead
// by the customer.
func lateRule(in map[string]any) map[string]any {
	if in["cancelled_by_staff"] == true || in["hours_before_start"].(float64) >= 24 {
		return map[string]any{"allowed": true, "refund_percent": 100.0, "cancellation_fee": 0.0}
	}
	return map[string]any{"allowed": true, "refund_percent": 40.0, "cancellation_fee": 25.0, "reason": "late_change"}
}

func never(map[string]any) map[string]any {
	return map[string]any{"allowed": false, "reason": "final_booking"}
}

func publish(t *testing.T, source string, answer func(map[string]any) map[string]any, texts ...string) *cancellationRule {
	t.Helper()
	rule := &cancellationRule{source: source, answer: answer, texts: texts}
	runner.Register(rule)
	t.Cleanup(func() { runner.Register(nil) })
	return rule
}

var ruleNow = time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)

// routeFixture is a company with one VIP customer and a booking of 80 that
// starts in three hours.
func routeFixture(t *testing.T) (*Service, map[string]any) {
	t.Helper()
	deps, repo := depstest.Stored(t, "Appointment", map[string]any{
		"id": "ap-1", "status": "confirmed", "customer_id": "cu-1", "price": 80.0, "currency": "USD",
		"appointment_start": ruleNow.Add(3 * time.Hour).Format(time.RFC3339), "raw_payload": map[string]any{"from": "phone"},
	})
	repo.Seed("Customer", map[string]any{"id": "cu-1", "status": "VIP", "loyalty_tier": "Gold"})
	deps.Clock = pluginkit.FixedClock{Fixed: ruleNow}
	return New(deps), appointment(t, repo, "ap-1")
}

func moveTo(d time.Duration) map[string]any {
	return map[string]any{"appointment_start": ruleNow.Add(d).Format(time.RFC3339)}
}

func TestMovingABookingAsksTheCancellationRule(t *testing.T) {
	svc, stored := routeFixture(t)
	rule := publish(t, "company", lateRule)
	patch := moveTo(200 * time.Hour)
	if err := svc.PrepareMove(types.ByCustomer(context.Background()), stored, patch); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"hours_before_start": 3.0, "booking_amount": 80.0, "customer_tier": "gold", "customer_status": "vip",
		"cancelled_by_staff": false, "action": "move",
	}
	if len(rule.asked) != 1 || !maps.Equal(rule.asked[0], want) {
		t.Fatalf("asked %+v, want %+v", rule.asked, want)
	}
	raw := patch["raw_payload"].(map[string]any)
	if raw["from"] != "phone" || len(logicinvoke.DecisionsFromPayload(raw)) != 1 {
		t.Fatalf("raw_payload = %+v", raw)
	}

	// Called off long before the new start, it costs what the late move did.
	moved := maps.Clone(stored)
	maps.Copy(moved, patch)
	later := maps.Clone(moved)
	if err := svc.CancelBooking(context.Background(), later, ""); err != nil {
		t.Fatal(err)
	}
	if later["cancellation_status"] != "open" || later["cancellation_fee"] != 25.0 || later["cancellation_refund_percent"] != 40.0 {
		t.Fatalf("cancelled after a late move: %+v", later)
	}
	got, err := svc.cancellation(context.Background(), later, false)
	if err != nil || got.Reason != "late change" || !got.LateMove || got.Keep != 25 {
		t.Fatalf("terms = %+v, %v", got, err)
	}
	// The company calls it off: the customer's move costs nothing.
	ours := maps.Clone(moved)
	if err := svc.CancelBooking(byStaff(context.Background()), ours, ""); err != nil || ours["cancellation_status"] != nil {
		t.Fatalf("cancelled by staff after a late move: %v %+v", err, ours)
	}
}

func TestAMoveByStaffCostsTheCustomerNothing(t *testing.T) {
	svc, stored := routeFixture(t)
	rule := publish(t, "company", func(in map[string]any) map[string]any {
		return map[string]any{"allowed": true, "cancellation_fee": 25.0}
	})
	patch := moveTo(200 * time.Hour)
	if err := svc.PrepareMove(context.Background(), stored, patch); err != nil {
		t.Fatal(err)
	}
	if len(rule.asked) != 1 || rule.asked[0]["cancelled_by_staff"] != true {
		t.Fatalf("asked %+v", rule.asked)
	}
	if raw, _ := patch["raw_payload"].(map[string]any); raw["logic_applied"] == nil || raw["late_move"] != nil {
		t.Fatalf("raw_payload = %+v", raw)
	}
}

func TestARuleCanRefuseAMove(t *testing.T) {
	svc, stored := routeFixture(t)
	publish(t, "company", never)
	err := svc.PrepareMove(context.Background(), stored, moveTo(200*time.Hour))
	if !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "Your cancellation rule does not allow this booking to be moved (final booking).") {
		t.Fatalf("moved by staff: %v", err)
	}
	err = svc.PrepareMove(types.ByCustomer(context.Background()), stored, moveTo(200*time.Hour))
	if !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "This booking cannot be moved here (final booking). Please contact us directly.") {
		t.Fatalf("moved by the customer: %v", err)
	}
}

func TestWhatIsNoMove(t *testing.T) {
	svc, stored := routeFixture(t)
	rule := publish(t, "company", never)
	with := func(row map[string]any, field string, value any) map[string]any {
		row = maps.Clone(row)
		row[field] = value
		return row
	}
	for name, c := range map[string]struct {
		ctx           context.Context
		stored, patch map[string]any
	}{
		"a note":                       {context.Background(), stored, map[string]any{"description": "Bring the file"}},
		"the same start, as text":      {context.Background(), stored, moveTo(3 * time.Hour)},
		"a draft":                      {context.Background(), with(stored, "status", "draft"), moveTo(9 * time.Hour)},
		"a cancelled booking":          {context.Background(), with(stored, "status", "cancelled"), moveTo(9 * time.Hour)},
		"when the visit really was":    {context.Background(), stored, with(moveTo(-1*time.Hour), "status", "completed")},
		"the save of a booking action": {crud.WithLifecyclePersist(context.Background()), stored, moveTo(9 * time.Hour)},
	} {
		if err := svc.PrepareMove(c.ctx, c.stored, c.patch); err != nil || c.patch["raw_payload"] != nil {
			t.Errorf("%s: %v %+v", name, err, c.patch)
		}
	}
	if len(rule.asked) != 0 {
		t.Fatalf("the rule was asked %d times", len(rule.asked))
	}
}

// The example every company starts with refuses nothing and leaves nothing on
// the booking, whatever it says.
func TestTheExampleRuleLeavesOtherRoutesAlone(t *testing.T) {
	svc, stored := routeFixture(t)
	example := publish(t, "platform", never, "no_show")
	patch := moveTo(200 * time.Hour)
	if err := svc.PrepareMove(types.ByCustomer(context.Background()), stored, patch); err != nil || patch["raw_payload"] != nil {
		t.Fatalf("moved: %v %+v", err, patch)
	}
	if err := svc.AfterAppointmentLifecycle(context.Background(), "ap-1", crud.LifecycleArchive, stored); err != nil {
		t.Fatalf("archived: %v", err)
	}
	if len(example.asked) != 0 {
		t.Fatalf("the example was asked %v", example.asked)
	}
	missed := maps.Clone(stored)
	missed["appointment_start"] = ruleNow.Add(-time.Hour).Format(time.RFC3339)
	if err := svc.MarkNoShow(context.Background(), missed); err != nil || missed["status"] != "no_show" || missed["cancellation_status"] != nil {
		t.Fatalf("no-show: %v %+v", err, missed)
	}
}

func TestArchivingABookingAsksTheCancellationRule(t *testing.T) {
	svc, stored := routeFixture(t)
	archive := func(row map[string]any) error {
		return svc.AfterAppointmentLifecycle(context.Background(), "ap-1", crud.LifecycleArchive, row)
	}
	with := func(fields map[string]any) map[string]any {
		row := maps.Clone(stored)
		maps.Copy(row, fields)
		return row
	}
	rule := publish(t, "company", lateRule)
	if err := archive(stored); err != nil {
		t.Fatalf("a booking the company may drop: %v", err)
	}
	if len(rule.asked) != 1 || rule.asked[0]["action"] != "archive" || rule.asked[0]["cancelled_by_staff"] != true || rule.asked[0]["hours_before_start"] != 3.0 {
		t.Fatalf("asked %+v", rule.asked)
	}
	const first = "Cancel it first, then archive it."
	if err := archive(with(map[string]any{"invoice_id": "inv-1"})); !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), first) {
		t.Fatalf("a billed booking goes back to its customer first: %v", err)
	}

	publish(t, "company", func(map[string]any) map[string]any {
		return map[string]any{"allowed": true, "refund_percent": 50.0}
	})
	if err := archive(stored); !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), first) {
		t.Fatalf("a booking that owes half of its price: %v", err)
	}

	rule = publish(t, "company", never)
	if err := archive(stored); !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "does not allow this booking to be archived (final booking)") {
		t.Fatalf("a rule that says no: %v", err)
	}
	rule.asked = nil
	if err := svc.AfterAppointmentLifecycle(context.Background(), "ap-1", crud.LifecycleRestore, stored); err != nil {
		t.Fatalf("restored: %v", err)
	}
	for name, row := range map[string]map[string]any{
		"cancelled": with(map[string]any{"status": "cancelled"}),
		"draft":     with(map[string]any{"status": "draft"}),
		"past":      with(map[string]any{"appointment_start": ruleNow.Add(-time.Hour)}),
	} {
		if err := archive(row); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(rule.asked) != 0 {
		t.Fatalf("asked about a booking that gives up no time: %+v", rule.asked)
	}
}

// A rule that names no-shows decides about them; one that does not leaves them
// to the no-show fee of the settings.
func TestARuleThatNamesNoShowsDecidesAboutThem(t *testing.T) {
	missedNow := func(t *testing.T, percent string) (*Service, map[string]any, *bookingInvoices, context.Context) {
		svc, repo, invoices, ctx := noShowFixture(t, percent)
		return svc, appointment(t, repo, "ap-1"), invoices, ctx
	}
	byAction := func(in map[string]any) map[string]any {
		if in["action"] == "no_show" {
			return map[string]any{"allowed": true, "refund_percent": 20.0, "reason": "did_not_come"}
		}
		return map[string]any{"allowed": true}
	}

	svc, data, invoices, ctx := missedNow(t, "25")
	rule := publish(t, "company", byAction, "cancel", "no_show")
	if err := svc.MarkNoShow(ctx, data); err != nil {
		t.Fatal(err)
	}
	if len(rule.asked) != 1 || rule.asked[0]["action"] != "no_show" || rule.asked[0]["cancelled_by_staff"] != false || rule.asked[0]["hours_before_start"] != -2.0 {
		t.Fatalf("asked %+v", rule.asked)
	}
	if data["status"] != "no_show" || data["cancellation_status"] != "open" || data["cancellation_fee"] != 32.0 || invoices.calls != 0 {
		t.Fatalf("booking = %+v, %d invoices", data, invoices.calls)
	}
	got, err := svc.cancellation(ctx, data, false)
	if err != nil || !got.ByRule || !got.NoShow || got.Reason != "did not come" || got.Keep != 32 {
		t.Fatalf("terms = %+v, %v", got, err)
	}
	if len(logicinvoke.DecisionsFromPayload(data["raw_payload"])) != 1 {
		t.Fatalf("raw_payload = %+v", data["raw_payload"])
	}

	svc, data, invoices, ctx = missedNow(t, "25")
	rule = publish(t, "company", byAction, "cancel")
	if err := svc.MarkNoShow(ctx, data); err != nil || len(rule.asked) != 0 {
		t.Fatalf("a rule that does not name no-shows: %v, asked %+v", err, rule.asked)
	}
	if data["cancellation_fee"] != 10.0 || data["cancellation_settled_by"] != "fee_invoice" || invoices.calls != 1 {
		t.Fatalf("the fee of the settings: %+v, %d invoices", data, invoices.calls)
	}

	svc, data, _, ctx = missedNow(t, "")
	publish(t, "company", never, "no_show")
	if err := svc.MarkNoShow(ctx, data); !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "to be marked as a no-show (final booking)") || data["status"] != "confirmed" {
		t.Fatalf("a rule that says no: %v %+v", err, data)
	}
}

// What a workflow cancels, the company cancels: no late fee for the customer,
// unless the step says that the customer called it off.
func TestAWorkflowCancelsForTheCompany(t *testing.T) {
	publish(t, "company", lateRule)
	workflow := events.WithWorkflowOrigin(context.Background(), events.WorkflowOrigin{WorkflowID: "wf-1", Depth: 1})
	for name, c := range map[string]struct {
		ctx     context.Context
		fn      string
		payload map[string]any
		fee     any
	}{
		"a person at the desk":                {context.Background(), "cancelBooking", nil, 25.0},
		"a workflow":                          {workflow, "cancelBooking", nil, nil},
		"a workflow, for the customer":        {workflow, "cancelBookingForCustomer", nil, 25.0},
		"a call that names who it was":        {workflow, "cancelBooking", map[string]any{"cancelled_by": "customer"}, 25.0},
		"a person who cancels for the shop":   {context.Background(), "cancelBooking", map[string]any{"cancelled_by": "staff"}, nil},
		"a person who cancels for a customer": {context.Background(), "cancelBookingForCustomer", nil, 25.0},
	} {
		svc, _ := routeFixture(t)
		reg := functions.NewRegistry()
		RegisterFunctions(reg, svc)
		payload := map[string]any{"id": "ap-1", "reason": "Closed today"}
		maps.Copy(payload, c.payload)
		raw, _ := json.Marshal(payload)
		out, err := reg.Dispatch(c.ctx, c.fn, raw)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if row := out.(map[string]any); row["status"] != "cancelled" || row["cancellation_reason"] != "Closed today" || row["cancellation_fee"] != c.fee {
			t.Errorf("%s: %+v, want fee %v", name, row, c.fee)
		}
	}
}
