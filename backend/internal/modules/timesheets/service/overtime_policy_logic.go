package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const timesheetsOvertimePolicyLogicKey = "timesheets.overtime_policy"

type overtimePolicyResult struct {
	overtimeThresholdHours float64
	overtimeMultiplier     float64
	requiresApproval       bool
	usedLogic              bool
}

// evaluateTimesheetOvertimePolicy evaluates timesheets.overtime_policy when a
// timesheet is submitted.
func evaluateTimesheetOvertimePolicy(ctx context.Context, data map[string]any) (overtimePolicyResult, error) {
	scope := tenant.FromContext(ctx)
	weeklyHours := conv.ToFloat64(data["total_hours"])
	dailyHours := conv.ToFloat64(data["max_daily_hours"])
	if dailyHours <= 0 && weeklyHours > 0 {
		dailyHours = weeklyHours / 5
	}
	isWeekend, _ := data["is_weekend"].(bool)
	isHoliday, _ := data["is_holiday"].(bool)
	r, ok := logicinvoke.ResolveOptional(ctx, timesheetsOvertimePolicyLogicKey, map[string]any{
		"daily_hours":   dailyHours,
		"weekly_hours":  weeklyHours,
		"is_weekend":    isWeekend,
		"is_holiday":    isHoliday,
		"employee_role": strings.TrimSpace(scope.Role),
	})
	if !ok || r.Error != "" || !r.UsedLogic {
		return overtimePolicyResult{}, nil
	}
	out := overtimePolicyResult{usedLogic: true, overtimeMultiplier: 1}
	if allowed, found := logicinvoke.BoolOutput(r.Output, "allowed"); found && !allowed {
		reason, _ := logicinvoke.StringOutput(r.Output, "reason")
		if reason == "" {
			return out, apperr.Validation("timesheet hours are not allowed by company overtime policy")
		}
		return out, apperr.Validation(fmt.Sprintf("timesheet hours are not allowed by company overtime policy (%s)", strings.ReplaceAll(reason, "_", " ")))
	}
	if threshold, found := logicinvoke.FloatOutput(r.Output, "overtime_threshold_hours"); found && threshold >= 0 {
		out.overtimeThresholdHours = threshold
	}
	if mult, found := logicinvoke.FloatOutput(r.Output, "overtime_multiplier"); found && mult > 0 {
		out.overtimeMultiplier = mult
	}
	if req, found := logicinvoke.BoolOutput(r.Output, "requires_approval"); found {
		out.requiresApproval = req
	}
	return out, nil
}
