package service

import (
	"context"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// NewLeaveTypeService constructs the validated CRUD service for LeaveType.
func NewLeaveTypeService(deps pluginkit.ServiceDeps) *crud.CompositeService {
	cfg := crud.EntityConfigFor("LeaveType", "hr")
	cfg.NormalizeCreate = func(_ context.Context, data map[string]any) error {
		return normalizeLeaveType(data, true)
	}
	cfg.NormalizeUpdate = func(_ context.Context, _ string, data map[string]any) error {
		return normalizeLeaveType(data, false)
	}
	return crud.NewCompositeServiceFromDeps(cfg, deps)
}

func normalizeLeaveType(data map[string]any, create bool) error {
	if _, ok := data["status"]; ok {
		return apperr.Validation("a leave type is active through is_active and does not store status")
	}
	// A client that sends the stored record back includes its is_sample
	// column: an update drops it, so it is never written.
	if _, ok := data["is_sample"]; ok {
		if create {
			return apperr.Forbidden("a leave type cannot be marked sample")
		}
		delete(data, "is_sample")
	}
	if err := normalizeLeaveTypeName(data, create); err != nil {
		return err
	}
	if err := normalizeLeaveTypeDays(data, create); err != nil {
		return err
	}
	if err := normalizeLeaveTypeCarryOver(data, create); err != nil {
		return err
	}
	if err := normalizeLeaveTypeNotice(data, create); err != nil {
		return err
	}
	if err := normalizeLeaveTypeFlag(data, "is_paid", create, true); err != nil {
		return err
	}
	if err := normalizeLeaveTypeAccrualMethod(data, create); err != nil {
		return err
	}
	if err := normalizeLeavingPayout(data, create); err != nil {
		return err
	}
	return normalizeLeaveTypeFlag(data, "is_active", create, true)
}

func normalizeLeaveTypeAccrualMethod(data map[string]any, create bool) error {
	raw, ok := data["accrual_method"]
	if !ok && !create {
		return nil
	}
	method := strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
	switch method {
	case "":
		if create || raw == nil {
			data["accrual_method"] = accrualNone
			return nil
		}
		return apperr.Validation("accrual method must be none or monthly")
	case accrualNone, accrualMonthly:
		data["accrual_method"] = method
		return nil
	default:
		return apperr.Validation("accrual method must be none or monthly")
	}
}

// normalizeLeavingPayout: what unused days are worth to somebody who leaves;
// blank is nothing.
func normalizeLeavingPayout(data map[string]any, create bool) error {
	raw, ok := data["leaving_payout"]
	if !ok && !create {
		return nil
	}
	how := strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
	switch how {
	case "":
		how = leavingPayoutNone
	case leavingPayoutNone, leavingPayoutEarned, leavingPayoutBalance:
	default:
		return apperr.Validation("unused days of somebody who leaves are paid as none, earned or balance")
	}
	data["leaving_payout"] = how
	return nil
}

func normalizeLeaveTypeName(data map[string]any, create bool) error {
	raw, ok := data["name"]
	if !ok {
		if create {
			return apperr.Validation("a leave type needs a name")
		}
		return nil
	}
	name := strings.TrimSpace(conv.AsString(raw))
	if name == "" {
		return apperr.Validation("a leave type needs a name")
	}
	data["name"] = name
	return nil
}

// normalizeLeaveTypeDays: the yearly entitlement; a form left blank sends
// null, which is none (0), as for a type saved without it.
func normalizeLeaveTypeDays(data map[string]any, create bool) error {
	raw, ok := data["days_per_year"]
	if text, isText := raw.(string); isText && strings.TrimSpace(text) == "" {
		raw = nil
	}
	if !ok || raw == nil {
		if create || ok {
			data["days_per_year"] = 0.0
		}
		return nil
	}
	days, ok := conv.AsFloat64(raw)
	if !ok || days < 0 || days > 999.99 || !leaveTypeDaysScale(days) {
		return apperr.Validation("days per year is zero or a positive number with at most two decimal places")
	}
	data["days_per_year"] = days
	return nil
}

// normalizeLeaveTypeCarryOver: the most unused days that roll into the next
// year (0, the default, lets them lapse).
func normalizeLeaveTypeCarryOver(data map[string]any, create bool) error {
	raw, ok := data["carry_over_max_days"]
	if text, isText := raw.(string); isText && strings.TrimSpace(text) == "" {
		raw = nil
	}
	if !ok || raw == nil {
		if create || (ok && raw == nil) {
			data["carry_over_max_days"] = 0.0
		}
		return nil
	}
	days, ok := conv.AsFloat64(raw)
	if !ok || days < 0 || days > 999.99 || !leaveTypeDaysScale(days) {
		return apperr.Validation("days carried over is zero or a positive number with at most two decimal places")
	}
	data["carry_over_max_days"] = days
	return nil
}

// normalizeLeaveTypeNotice: how many days ahead a request must start
// (0, the default, is no notice).
func normalizeLeaveTypeNotice(data map[string]any, create bool) error {
	raw, ok := data["min_notice_days"]
	if text, isText := raw.(string); isText && strings.TrimSpace(text) == "" {
		raw = nil
	}
	if !ok || raw == nil {
		if create || (ok && raw == nil) {
			data["min_notice_days"] = 0
		}
		return nil
	}
	days, ok := conv.AsWholeInt(raw)
	if !ok || days < 0 || days > 365 {
		return apperr.Validation("notice is a whole number of days from 0 to 365")
	}
	data["min_notice_days"] = days
	return nil
}

func leaveTypeDaysScale(days float64) bool {
	scaled := days * 100
	return math.Abs(scaled-math.Round(scaled)) < 0.000001
}

func normalizeLeaveTypeFlag(data map[string]any, field string, create bool, fallback bool) error {
	raw, ok := data[field]
	if !ok {
		if create {
			data[field] = fallback
		}
		return nil
	}
	value, ok := raw.(bool)
	if !ok {
		return apperr.Validation(field + " must be true or false")
	}
	data[field] = value
	return nil
}
