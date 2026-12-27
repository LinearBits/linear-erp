package service

import (
	"context"
	"fmt"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// GetBudgetVsActual reports, for the budgets of a fiscal year, one row per
// budget line the budget check enforces (approved or locked lines of approved
// budgets, plus those of closed budgets): the line amount against the posted
// ledger of its account over the line's own period, in the account's natural
// direction. Lines, not the year, set the periods, so a budget for a fiscal
// year that is not a calendar year reports exactly what is enforced.
func (s *DefaultReportService) GetBudgetVsActual(
	ctx context.Context,
	req types.BudgetVsActualRequest,
) (*types.BudgetVsActualResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultReportService.GetBudgetVsActual")
	defer span.End()
	ctx = logging.WithOperation(ctx, "reports", "GetBudgetVsActual")
	if err := s.requireCompanyWideScope(ctx); err != nil {
		return nil, err
	}

	scope, err := resolveReportScope(ctx, req.ReportRequest)
	if err != nil {
		return nil, logging.LogAndReturn(ctx, "reports.budget.scope_failed", fmt.Errorf("resolve scope: %w", err))
	}
	fiscalYear := req.FiscalYear
	if fiscalYear == 0 {
		fiscalYear = time.Now().In(s.companyLocation(ctx, scope.CompanyID)).Year()
	}
	if fiscalYear < 1000 || fiscalYear > 9999 {
		return nil, apperr.Validation("fiscal_year must be a four-digit year")
	}
	lines, err := s.budgeting.BudgetLinesForYear(ctx, scope.TenantID, scope.CompanyID, fiscalYear)
	if err != nil {
		return nil, logging.LogAndReturn(ctx, "reports.budget.list_lines_failed", fmt.Errorf("list budget lines: %w", err))
	}
	return buildBudgetVsActual(fiscalYear, lines), nil
}

// buildBudgetVsActual reports each line with what budgeting measured for it:
// the posted ledger on its account over its period and the purchase orders
// still open against it, the figures the budget check enforces.
func buildBudgetVsActual(fiscalYear int, lines []plugincaps.BudgetLineReport) *types.BudgetVsActualResponse {
	resp := &types.BudgetVsActualResponse{FiscalYear: fiscalYear, Rows: make([]types.BudgetVsActualRow, 0, len(lines))}
	for _, l := range lines {
		resp.Rows = append(resp.Rows, types.BudgetVsActualRow{
			LineID:       l.ID,
			LineName:     l.Name,
			LineStatus:   l.Status,
			BudgetID:     l.BudgetID,
			BudgetName:   l.BudgetName,
			BudgetStatus: l.BudgetStatus,
			AccountID:    l.AccountID,
			AccountCode:  l.AccountCode,
			AccountName:  l.AccountName,
			AccountType:  l.AccountType,
			PeriodStart:  l.PeriodStart.Format(time.DateOnly),
			PeriodEnd:    l.PeriodEnd.Format(time.DateOnly),
			Budgeted:     l.Amount,
			Actual:       l.Actual,
			Encumbered:   l.Encumbered,
			Variance:     l.Amount - l.Actual,
			Available:    l.Amount - l.Actual - l.Encumbered,
		})
		resp.TotalBudgeted += l.Amount
		resp.TotalActual += l.Actual
		resp.TotalEncumbered += l.Encumbered
	}
	resp.TotalVariance = resp.TotalBudgeted - resp.TotalActual
	return resp
}
