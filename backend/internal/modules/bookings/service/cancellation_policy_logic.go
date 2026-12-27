package service

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/bookings/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const bookingsCancellationPolicyLogicKey = "bookings.cancellation_policy"

// What the rule is asked about: a booking that is called off, one that gets
// another start, one that leaves the calendar through the archive, or one
// whose customer did not come. Each gives up the time the booking held.
const (
	askedToCancel  = "cancel"
	askedToMove    = "move"
	askedToArchive = "archive"
	askedNoShow    = "no_show"
)

// evaluateBookingCancellationPolicy evaluates bookings.cancellation_policy
// without repository lookups (used by standalone unit callers).
func evaluateBookingCancellationPolicy(ctx context.Context, data map[string]any, now time.Time) error {
	return (&Service{}).evaluateCancellationPolicy(ctx, data, now)
}

func (s *Service) resolveBookingAmount(ctx context.Context, data map[string]any) (float64, error) {
	if amount, set := conv.AsFloat64(data["total_amount"]); set && amount != 0 {
		if amount < 0 {
			return 0, nil
		}
		return amount, nil
	}
	var amount float64
	if s != nil && s.deps.CRUD != nil {
		price, _, _, _, err := s.bookingPrice(ctx, data)
		if err != nil {
			return 0, err
		}
		amount = price
	} else {
		amount = conv.ToFloat64(data["price"])
	}
	if amount < 0 {
		return 0, nil
	}
	return amount, nil
}

// customerStanding is the loyalty tier of the booking's customer and the
// status staff gave them (active, vip, blocked), both in lower case.
func (s *Service) customerStanding(ctx context.Context, data map[string]any) (tier, status string, err error) {
	var customer map[string]any
	if id := strings.TrimSpace(conv.AsString(data["customer_id"])); id != "" && s != nil && s.deps.CRUD != nil {
		if customer, err = s.deps.CRUD.Get(ctx, "Customer", id); err != nil && !apperr.IsNotFound(err) {
			return "", "", err
		}
	}
	for _, row := range []map[string]any{data, customer} {
		for _, key := range []string{"customer_tier", "loyalty_tier", "tier"} {
			if tier = lowered(row[key]); tier != "" {
				return tier, lowered(customer["status"]), nil
			}
		}
	}
	return "", lowered(customer["status"]), nil
}

func lowered(v any) string { return strings.ToLower(strings.TrimSpace(conv.AsString(v))) }

// cancellationAnswer is what the rule said about a booking.
type cancellationAnswer struct {
	out map[string]any
	// own: the company published the rule. The example every company starts
	// with asks for nothing.
	own bool
	// amount is the price the rule was asked with.
	amount float64
}

// refusal is what the person who makes the change reads when the rule says no.
func (a *cancellationAnswer) refusal(ctx context.Context, action string) error {
	if allowed, found := logicinvoke.BoolOutput(a.out, "allowed"); !found || allowed {
		return nil
	}
	what := map[string]string{
		askedToCancel: "cancelled", askedToMove: "moved", askedToArchive: "archived", askedNoShow: "marked as a no-show",
	}[action]
	why := ""
	if reason, _ := logicinvoke.StringOutput(a.out, "reason"); reason != "" {
		why = " (" + strings.ReplaceAll(reason, "_", " ") + ")"
	}
	if types.MadeByCustomer(ctx) {
		return apperr.Validation(fmt.Sprintf("This booking cannot be %s here%s. Please contact us directly.", what, why))
	}
	return logicinvoke.Refused(ctx, bookingsCancellationPolicyLogicKey,
		apperr.Validation(fmt.Sprintf("Your cancellation rule does not allow this booking to be %s%s.", what, why)))
}

// askCancellationRule asks bookings.cancellation_policy about a booking as it
// is before the change. The price is its total_amount, its own price or its
// service's. nil: no rule can answer, and nothing stands in the way.
func (s *Service) askCancellationRule(ctx context.Context, data map[string]any, now time.Time, action string, byStaff bool) (*cancellationAnswer, error) {
	var hoursBefore float64
	if start, err := parseAppointmentTime(data, "appointment_start"); err == nil && start != nil {
		hoursBefore = start.Sub(now).Hours()
	}
	amount, err := s.resolveBookingAmount(ctx, data)
	if err != nil {
		return nil, err
	}
	tier, status, err := s.customerStanding(ctx, data)
	if err != nil {
		return nil, err
	}
	r, ok := logicinvoke.ResolveOptional(ctx, bookingsCancellationPolicyLogicKey, map[string]any{
		"hours_before_start": hoursBefore,
		"booking_amount":     amount,
		"customer_tier":      tier,
		"customer_status":    status,
		"cancelled_by_staff": byStaff,
		"action":             action,
	})
	if !ok || r.Error != "" || !r.UsedLogic {
		return nil, nil
	}
	return &cancellationAnswer{out: r.Output, own: r.Source.Own(), amount: amount}, nil
}

// ownCancellationRule reports whether the company wrote the rule that runs. A
// move and an archive are asked about only then: the example every company
// starts with is about cancelling.
func ownCancellationRule(ctx context.Context) bool {
	own, err := runner.Own(ctx, bookingsCancellationPolicyLogicKey)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "bookings.cancellation_policy.read_failed", logging.ErrorAttr(err))
	}
	return err == nil && own
}

// evaluateCancellationPolicy asks the rule before an appointment is cancelled
// and keeps its answer in raw_payload. What the company's own rule asks for is
// recorded on the booking.
func (s *Service) evaluateCancellationPolicy(ctx context.Context, data map[string]any, now time.Time) error {
	if data == nil {
		return nil
	}
	staff := cancelledByStaff(ctx)
	if raw, set := data["cancelled_by_staff"]; set {
		staff = conv.ToBool(raw)
	} else if !staff {
		// Legacy fallback only when an explicit customer portal caller cancels.
		staff = strings.EqualFold(tenant.FromContext(ctx).Role, "staff_override")
	}
	answer, err := s.askCancellationRule(ctx, data, now, askedToCancel, staff)
	if err != nil || answer == nil {
		return err
	}
	if err := answer.refusal(ctx, askedToCancel); err != nil {
		return err
	}
	said := map[string]any{}
	for _, field := range []string{"refund_percent", "cancellation_fee"} {
		if value, found := logicinvoke.FloatOutput(answer.out, field); found {
			said[field] = value
		}
	}
	if reason, found := logicinvoke.StringOutput(answer.out, "reason"); found {
		said["reason"] = reason
	}
	if answer.own {
		terms, err := s.termsOf(ctx, data, answer)
		if err != nil {
			return err
		}
		if !staff {
			terms = terms.orStricter(lateMoveOf(data))
		}
		if terms != nil {
			terms.record(data)
			said = terms.said()
		}
	}
	keepSaid(data, said)
	return nil
}

// keepSaid stores what the rule said about a booking on it.
func keepSaid(data, said map[string]any) {
	if len(said) == 0 {
		return
	}
	payload, _ := conv.JSONObject(data["raw_payload"])
	if payload == nil {
		payload = map[string]any{}
	}
	payload[saidField] = said
	data["raw_payload"] = payload
}

// askAboutNoShow asks the company's cancellation rule about a customer who did
// not come, when that rule names no_show. nil: the no-show fee of the settings
// counts.
func (s *Service) askAboutNoShow(ctx context.Context, data map[string]any) (*cancellationAnswer, error) {
	texts, err := runner.OwnTexts(ctx, bookingsCancellationPolicyLogicKey)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "bookings.cancellation_policy.read_failed", logging.ErrorAttr(err))
		return nil, nil
	}
	if !slices.Contains(texts, askedNoShow) {
		return nil, nil
	}
	answer, err := s.askCancellationRule(ctx, data, s.deps.Now(ctx), askedNoShow, false)
	if err != nil || answer == nil || !answer.own {
		return nil, err
	}
	return answer, answer.refusal(ctx, askedNoShow)
}

// PrepareMove asks the company's cancellation rule before a booking that holds
// its time gets another start: whoever moves gives the old time up as one who
// cancels does. stored is the locked row and patch the change to it. A rule
// that allows no change refuses the move. What a late change costs is kept for
// a customer who moves the booking themselves: calling it off afterwards costs
// at least that, however far away the new time is. Only a rule the company
// published counts.
func (s *Service) PrepareMove(ctx context.Context, stored, patch map[string]any) error {
	if _, set := patch["appointment_start"]; !set || crud.IsLifecyclePersist(ctx) || !holdsAppointmentSlot(appointmentStatusOf(stored)) {
		return nil
	}
	if _, set := patch["status"]; set && !upcomingAppointmentStatuses[appointmentStatusOf(patch)] {
		return nil
	}
	before, err := parseAppointmentTime(stored, "appointment_start")
	if err != nil {
		return err
	}
	next, err := parseAppointmentTime(patch, "appointment_start")
	if err != nil || before == nil || sameAppointmentTime(before, next) || !ownCancellationRule(ctx) {
		return err
	}
	customer := types.MadeByCustomer(ctx)
	asked, decisions := logicinvoke.WithDecisions(ctx)
	answer, err := s.askCancellationRule(asked, stored, s.deps.Now(ctx), askedToMove, !customer)
	if err != nil || answer == nil || !answer.own {
		return err
	}
	if err := answer.refusal(ctx, askedToMove); err != nil {
		return err
	}
	raw := patch["raw_payload"]
	if raw == nil {
		raw = stored["raw_payload"]
	}
	payload, ok := logicinvoke.PayloadWithDecisions(raw, decisions.List())
	if !ok {
		return nil
	}
	if customer {
		terms, err := s.termsOf(asked, stored, answer)
		if err != nil {
			return err
		}
		if terms = terms.orStricter(lateMoveOf(stored)); terms.costs() {
			payload[lateMoveField] = terms.said()
		}
	}
	patch["raw_payload"] = payload
	return nil
}

// AfterAppointmentLifecycle asks the company's cancellation rule before a
// booking still to come is archived: that frees its time and shows its
// customer that it was cancelled. Nobody decides a fee or a refund on an
// archived booking, so one the rule asks for sends staff to cancel it first.
func (s *Service) AfterAppointmentLifecycle(ctx context.Context, _, action string, row map[string]any) error {
	if action != crud.LifecycleArchive || !holdsAppointmentSlot(appointmentStatusOf(row)) {
		return nil
	}
	now := s.deps.Now(ctx)
	if start, err := parseAppointmentTime(row, "appointment_start"); err != nil || start == nil || !start.After(now) || !ownCancellationRule(ctx) {
		return err
	}
	answer, err := s.askCancellationRule(ctx, row, now, askedToArchive, true)
	if err != nil || answer == nil || !answer.own {
		return err
	}
	if err := answer.refusal(ctx, askedToArchive); err != nil {
		return err
	}
	terms, err := s.termsOf(ctx, row, answer)
	if err != nil {
		return err
	}
	if terms.open(row) {
		return logicinvoke.Refused(ctx, bookingsCancellationPolicyLogicKey,
			apperr.Validation("Your cancellation rule asks a fee or a refund for this booking. Cancel it first, then archive it.").
				WithDetails(map[string]any{"reason": "cancel_first"}))
	}
	return nil
}
