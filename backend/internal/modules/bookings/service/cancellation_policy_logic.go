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

func (s *Service) resolveCustomerTier(ctx context.Context, data map[string]any) (string, error) {
	for _, key := range []string{"customer_tier", "loyalty_tier", "tier"} {
		if tier := strings.TrimSpace(conv.AsString(data[key])); tier != "" {
			return strings.ToLower(tier), nil
		}
	}
	if s == nil || s.deps.CRUD == nil {
		return "", nil
	}
	customerID := strings.TrimSpace(conv.AsString(data["customer_id"]))
	if customerID == "" {
		return "", nil
	}
	customer, err := s.deps.CRUD.Get(ctx, "Customer", customerID)
	if err != nil {
		if apperr.IsNotFound(err) {
			return "", nil
		}
		return "", err
	}
	for _, key := range []string{"customer_tier", "loyalty_tier", "tier"} {
		if tier := strings.TrimSpace(conv.AsString(customer[key])); tier != "" {
			return strings.ToLower(tier), nil
		}
	}
	return "", nil
}

// evaluateCancellationPolicy evaluates bookings.cancellation_policy before
// cancelling an appointment, resolving booking amount (from total_amount,
// appointment price, or linked BookingService price) and customer tier (from
// Customer loyalty_tier) when missing, and records refund/fee details in
// raw_payload.
func (s *Service) evaluateCancellationPolicy(ctx context.Context, data map[string]any, now time.Time) error {
	if data == nil {
		return nil
	}
	var hoursBefore float64
	if start, err := parseAppointmentTime(data, "appointment_start"); err == nil && !start.IsZero() {
		hoursBefore = start.Sub(now).Hours()
	}
	amount, err := s.resolveBookingAmount(ctx, data)
	if err != nil {
		return err
	}
	customerTier, err := s.resolveCustomerTier(ctx, data)
	if err != nil {
		return err
	}
	cancelledByStaff := cancelledByStaff(ctx)
	if raw, set := data["cancelled_by_staff"]; set {
		cancelledByStaff = conv.ToBool(raw)
	} else if !cancelledByStaff {
		// Legacy fallback only when an explicit customer portal caller cancels.
		scope := tenant.FromContext(ctx)
		cancelledByStaff = strings.EqualFold(scope.Role, "staff_override")
	}
	r, ok := logicinvoke.ResolveOptional(ctx, bookingsCancellationPolicyLogicKey, map[string]any{
		"hours_before_start": hoursBefore,
		"booking_amount":     amount,
		"customer_tier":      customerTier,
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
	// The example rule every company starts with asks for nothing: only a rule
	// the company published does.
	if r.Source.Own() {
		return s.recordCancellationTerms(ctx, data, r.Output)
	}
	return nil
}
