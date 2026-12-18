package service

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

const reservationsSeatingPolicyLogicKey = "reservations.seating_policy"

type seatingPolicyResult struct {
	turnTime     time.Duration
	noShowGrace  time.Duration
	requireDep   bool
	depPerGuest  float64
	usedLogic    bool
}

func evaluateReservationSeatingPolicy(ctx context.Context, partySize int, at time.Time, area string) seatingPolicyResult {
	isWeekend := !at.IsZero() && (at.Weekday() == time.Friday || at.Weekday() == time.Saturday || at.Weekday() == time.Sunday)
	r, ok := logicinvoke.ResolveOptional(ctx, reservationsSeatingPolicyLogicKey, map[string]any{
		"party_size": float64(max(partySize, 1)),
		"is_weekend": isWeekend,
		"area":       strings.ToLower(strings.TrimSpace(area)),
	})
	if !ok || r.Error != "" || !r.UsedLogic {
		return seatingPolicyResult{turnTime: reservationSlot}
	}
	out := seatingPolicyResult{turnTime: reservationSlot, usedLogic: true}
	if mins, found := logicinvoke.FloatOutput(r.Output, "turn_time_minutes"); found && mins >= 15 {
		out.turnTime = time.Duration(mins) * time.Minute
	}
	if grace, found := logicinvoke.FloatOutput(r.Output, "no_show_grace_minutes"); found && grace >= 0 {
		out.noShowGrace = time.Duration(grace) * time.Minute
	}
	if dep, found := logicinvoke.BoolOutput(r.Output, "require_deposit"); found {
		out.requireDep = dep
	}
	if perGuest, found := logicinvoke.FloatOutput(r.Output, "deposit_per_guest"); found && perGuest >= 0 {
		out.depPerGuest = perGuest
	}
	return out
}
