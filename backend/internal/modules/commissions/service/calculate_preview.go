package service

import (
	"context"
	"log/slog"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

// CalculateCommissionInput is the payload for calculateCommission.
type CalculateCommissionInput struct {
	EmployeeID   string  `json:"employee_id"`
	SaleID       string  `json:"sale_id"`
	SaleTotal    float64 `json:"sale_total"`
	SalesChannel string  `json:"sales_channel"`
}

// CalculateCommission previews the commission for a pre-tax sale amount using
// the same rules/logic precedence as materialized entries. A calculation that
// fails is an error, not a preview of zero.
func (s *Service) CalculateCommission(ctx context.Context, in CalculateCommissionInput) (map[string]any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service.CalculateCommission")
	defer span.End()
	decimals, err := s.companyDecimals(ctx)
	var calc commissionCalc
	if err == nil {
		calc, err = s.calculate(ctx, commissionCalcInput{
			EmployeeID:   in.EmployeeID,
			SaleID:       in.SaleID,
			SalesChannel: strings.ToLower(strings.TrimSpace(in.SalesChannel)),
			Base:         in.SaleTotal,
			Decimals:     decimals,
		})
	}
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "commissions.calculate_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "commissions.service.calculate_commission"),
		)
		return nil, err
	}
	out := map[string]any{
		"commission_amount":  calc.Amount,
		"tier":               calc.Tier,
		"rule_id":            calc.LogicRuleID,
		"commission_rule_id": calc.CommissionRuleID,
		"used_logic":         calc.UsedLogic,
		"source":             calc.Source,
	}
	setIfNotEmpty(out, "earn_on", calc.EarnOn)
	// The applied CommissionRule, for the simulator: its name, its type and
	// what it pays (a percent, or a fixed amount per sale). A tiered rule's
	// rate is in its logic table, so it has none here.
	if calc.CommissionRuleID != "" {
		out["rule_name"] = calc.RuleName
		out["commission_type"] = calc.RuleType
		if calc.RuleType != commissionTypeTiered {
			out["rate"] = calc.RuleRate
		}
	}
	return out, nil
}
