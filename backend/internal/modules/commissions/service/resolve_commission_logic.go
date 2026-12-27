package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

const commissionsCalculateLogicKey = "commissions.calculate"

// resolveCommissionLogic is swapped in tests to simulate published tables.
var resolveCommissionLogic = logicinvoke.ResolveOptional

type commissionLogicResult struct {
	Amount float64
	Tier   string
	RuleID string
	Source logicinvoke.Source
	Used   bool
}

// evaluateCommissionLogic asks the table about a sale or an invoice.
// commissionType is the type of the commission rule that covers it, blank when
// none does.
func evaluateCommissionLogic(ctx context.Context, in commissionCalcInput, commissionType string) commissionLogicResult {
	ctx, span := observability.StartServiceSpan(ctx, "service.EvaluateCommissionCalculate")
	defer span.End()
	input := map[string]any{
		"employee_id":     in.EmployeeID,
		"sale_id":         in.SaleID,
		"invoice_id":      in.InvoiceID,
		"sale_total":      in.Base,
		"sales_channel":   in.SalesChannel,
		"commission_type": commissionType,
	}
	r, ok := resolveCommissionLogic(ctx, commissionsCalculateLogicKey, input)
	if !ok || r.Error != "" || len(r.Output) == 0 {
		return commissionLogicResult{}
	}
	out := commissionLogicResult{Source: r.Source}
	parsedAmount := false
	if v, ok := r.Output["commission_amount"].(float64); ok {
		out.Amount = v
		parsedAmount = true
	}
	if v, ok := r.Output["amount"].(float64); ok && !parsedAmount {
		out.Amount = v
		parsedAmount = true
	}
	if !parsedAmount {
		return commissionLogicResult{}
	}
	if t, ok := r.Output["tier"].(string); ok {
		out.Tier = t
	}
	if id, ok := r.Output["rule_id"].(string); ok {
		out.RuleID = id
	}
	out.Used = true
	return out
}
