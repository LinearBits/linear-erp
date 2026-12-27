package service

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const reservationsSeatingPolicyLogicKey = "reservations.seating_policy"

const (
	// defaultTurn is how long a party keeps its table when the company has no
	// seating rule of its own.
	defaultTurn = 2 * time.Hour
	minTurn     = 15 * time.Minute
	maxTurn     = 12 * time.Hour
)

type seatingPolicyResult struct {
	turnTime    time.Duration
	noShowGrace time.Duration
	requireDep  bool
	depPerGuest float64
	usedLogic   bool
	// own: the company published this rule. The example rule every company
	// starts with neither changes how long a table is held nor asks for money.
	own bool
}

// evaluateReservationSeatingPolicy asks the seating rule about a party. at is
// in the company's time zone: the rule's weekend, day and hour are the
// company's.
func evaluateReservationSeatingPolicy(ctx context.Context, partySize int, at time.Time, area string) seatingPolicyResult {
	isWeekend := !at.IsZero() && (at.Weekday() == time.Friday || at.Weekday() == time.Saturday || at.Weekday() == time.Sunday)
	out := seatingPolicyResult{turnTime: defaultTurn}
	input := map[string]any{
		"party_size": float64(max(partySize, 1)),
		"is_weekend": isWeekend,
		"area":       strings.ToLower(strings.TrimSpace(area)),
		"area_name":  strings.TrimSpace(area),
	}
	if !at.IsZero() {
		input["weekday"], input["hour"] = strings.ToLower(at.Weekday().String()), at.Hour()
	}
	r, ok := logicinvoke.ResolveOptional(ctx, reservationsSeatingPolicyLogicKey, input)
	if !ok || r.Error != "" || !r.UsedLogic {
		return out
	}
	out.usedLogic, out.own = true, r.Source.Own()
	if grace, found := logicinvoke.FloatOutput(r.Output, "no_show_grace_minutes"); found && grace >= 0 {
		out.noShowGrace = time.Duration(grace) * time.Minute
	}
	if !out.own {
		return out
	}
	if mins, found := logicinvoke.FloatOutput(r.Output, "turn_time_minutes"); found && mins > 0 {
		out.turnTime = min(max(time.Duration(mins)*time.Minute, minTurn), maxTurn)
	}
	if dep, found := logicinvoke.BoolOutput(r.Output, "require_deposit"); found {
		out.requireDep = dep
	}
	if perGuest, found := logicinvoke.FloatOutput(r.Output, "deposit_per_guest"); found && perGuest >= 0 {
		out.depPerGuest = perGuest
	}
	return out
}

// seating asks the rule about a reservation, with the area of its table.
func (s *Service) seating(ctx context.Context, data map[string]any) (seatingPolicyResult, error) {
	at, ok := reservationTime(data["reservation_time"])
	if ok {
		at = at.In(companyday.Location(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID))
	}
	area := conv.AsString(data["area"])
	if tableID := strings.TrimSpace(conv.AsString(data["table_layout_id"])); area == "" && tableID != "" {
		table, err := s.deps.CRUD.Get(ctx, "TableLayout", tableID)
		if err != nil && !apperr.IsNotFound(err) {
			return seatingPolicyResult{}, err
		}
		area = conv.AsString(table["area"])
	}
	return evaluateReservationSeatingPolicy(ctx, conv.ToInt(data["party_size"]), at, area), nil
}

// deposit is what the rule asks the whole party for, in the company's currency.
func (s *Service) deposit(ctx context.Context, rule seatingPolicyResult, partySize int) (float64, error) {
	if !rule.requireDep || rule.depPerGuest <= 0 {
		return 0, nil
	}
	decimals, err := plugincaps.CompanyDecimals(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return 0, err
	}
	return money.Round(rule.depPerGuest*float64(max(partySize, 1)), decimals), nil
}

// turnOf is how long a stored reservation keeps its table.
func turnOf(row map[string]any) time.Duration {
	if mins := conv.ToInt(row["turn_minutes"]); mins > 0 {
		return time.Duration(mins) * time.Minute
	}
	return defaultTurn
}

// applySeating writes what the company's rule says about the party to into:
// how long it keeps the table, and the deposit asked for. Money already taken,
// or let go of, is not asked for again.
func (s *Service) applySeating(ctx context.Context, merged, into map[string]any) error {
	rule, err := s.seating(ctx, merged)
	if err != nil {
		return err
	}
	into["turn_minutes"] = nil
	if rule.own {
		into["turn_minutes"] = int(rule.turnTime / time.Minute)
	}
	merged["turn_minutes"] = into["turn_minutes"]
	if status := depositStatus(merged); status != "" && status != depositDue {
		return nil
	}
	amount := 0.0
	if reservationHoldsTable(conv.AsString(merged["status"])) {
		if amount, err = s.deposit(ctx, rule, conv.ToInt(merged["party_size"])); err != nil {
			return err
		}
	}
	if amount <= 0 {
		if depositStatus(merged) != "" {
			into["deposit_status"], into["deposit_amount"] = nil, nil
		}
		return nil
	}
	into["deposit_status"], into["deposit_amount"] = depositDue, amount
	return nil
}
