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
	// limit is where overtime starts and what it pays, as far as the rule says
	// it. Payroll reads it and takes the rest from the settings of HR.
	limit            map[string]any
	requiresApproval bool
	refused          bool
	reason           string
}

func (r overtimePolicyResult) because() string {
	if r.reason == "" {
		return ""
	}
	return " (" + r.reason + ")"
}

// evaluateTimesheetOvertimePolicy asks timesheets.overtime_policy about a
// timesheet as a whole, which is how the built-in rule is asked: it is told
// neither the days off nor the longest day.
func evaluateTimesheetOvertimePolicy(ctx context.Context, data map[string]any) (overtimePolicyResult, error) {
	scope := tenant.FromContext(ctx)
	weeklyHours := conv.ToFloat64(data["total_hours"])
	dailyHours := conv.ToFloat64(data["max_daily_hours"])
	if dailyHours <= 0 && weeklyHours > 0 {
		dailyHours = weeklyHours / 5
	}
	isWeekend, _ := data["is_weekend"].(bool)
	isHoliday, _ := data["is_holiday"].(bool)
	out := askOvertimePolicy(ctx, map[string]any{
		"daily_hours":   dailyHours,
		"weekly_hours":  weeklyHours,
		"is_weekend":    isWeekend,
		"is_holiday":    isHoliday,
		"employee_role": strings.TrimSpace(scope.Role),
	})
	if out.refused {
		return out, logicinvoke.Refused(ctx, timesheetsOvertimePolicyLogicKey,
			apperr.Validation(fmt.Sprintf("timesheet hours are not allowed by company overtime policy%s", out.because())))
	}
	return out, nil
}

// askOvertimePolicy asks the rule once. The answer is empty when it cannot
// decide.
func askOvertimePolicy(ctx context.Context, facts map[string]any) overtimePolicyResult {
	r, ok := logicinvoke.ResolveOptional(ctx, timesheetsOvertimePolicyLogicKey, facts)
	if !ok || r.Error != "" || !r.UsedLogic {
		return overtimePolicyResult{}
	}
	reason, _ := logicinvoke.StringOutput(r.Output, "reason")
	out := overtimePolicyResult{reason: strings.ReplaceAll(strings.TrimSpace(reason), "_", " ")}
	if allowed, found := logicinvoke.BoolOutput(r.Output, "allowed"); found && !allowed {
		out.refused = true
		return out
	}
	out.limit = map[string]any{}
	if threshold, found := logicinvoke.FloatOutput(r.Output, "overtime_threshold_hours"); found && threshold >= 0 {
		out.limit["overtime_threshold_hours"] = threshold
	}
	if mult, found := logicinvoke.FloatOutput(r.Output, "overtime_multiplier"); found && mult > 0 {
		out.limit["overtime_multiplier"] = mult
	}
	if req, found := logicinvoke.BoolOutput(r.Output, "requires_approval"); found {
		out.requiresApproval = req
	}
	return out
}
