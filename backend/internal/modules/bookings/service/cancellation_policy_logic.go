package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const bookingsCancellationPolicyLogicKey = "bookings.cancellation_policy"

// evaluateBookingCancellationPolicy evaluates bookings.cancellation_policy
// before cancelling an appointment and records refund/fee details in
// raw_payload.
func evaluateBookingCancellationPolicy(ctx context.Context, data map[string]any, now time.Time) error {
	if data == nil {
		return nil
	}
	var hoursBefore float64
	if start, err := parseAppointmentTime(data, "appointment_start"); err == nil && !start.IsZero() {
		hoursBefore = start.Sub(now).Hours()
	}
	amount := conv.ToFloat64(data["total_amount"])
	if amount == 0 {
		amount = conv.ToFloat64(data["price"])
	}
	if amount < 0 {
		amount = 0
	}
	scope := tenant.FromContext(ctx)
	cancelledByStaff := scope.Role != "" && !strings.EqualFold(scope.Role, "customer")
	r, ok := logicinvoke.ResolveOptional(ctx, bookingsCancellationPolicyLogicKey, map[string]any{
		"hours_before_start": hoursBefore,
		"booking_amount":     amount,
		"customer_tier":      strings.ToLower(strings.TrimSpace(conv.AsString(data["customer_tier"]))),
		"cancelled_by_staff": cancelledByStaff,
	})
	if !ok || r.Error != "" || !r.UsedLogic {
		return nil
	}
	if allowed, found := logicinvoke.BoolOutput(r.Output, "allowed"); found && !allowed {
		reason, _ := logicinvoke.StringOutput(r.Output, "reason")
		if reason == "" {
			return apperr.Validation("appointment cannot be cancelled under company cancellation policy")
		}
		return apperr.Validation(fmt.Sprintf("appointment cannot be cancelled under company cancellation policy (%s)", strings.ReplaceAll(reason, "_", " ")))
	}
	payload, _ := conv.JSONObject(data["raw_payload"])
	if payload == nil {
		payload = map[string]any{}
	}
	policyOut := map[string]any{}
	if pct, found := logicinvoke.FloatOutput(r.Output, "refund_percent"); found {
		policyOut["refund_percent"] = pct
	}
	if fee, found := logicinvoke.FloatOutput(r.Output, "cancellation_fee"); found {
		policyOut["cancellation_fee"] = fee
	}
	if reason, found := logicinvoke.StringOutput(r.Output, "reason"); found {
		policyOut["reason"] = reason
	}
	if len(policyOut) > 0 {
		payload["cancellation_policy"] = policyOut
		data["raw_payload"] = payload
	}
	return nil
}
