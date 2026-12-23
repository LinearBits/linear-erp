package service

import (
	"context"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// GetProfitLossByCostCenter splits the profit and loss by cost center. The
// columns come from the same query as the total, so they add up to it.
func (s *DefaultReportService) GetProfitLossByCostCenter(ctx context.Context, req types.ReportRequest) (*types.ProfitLossByCostCenterResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultReportService.GetProfitLossByCostCenter")
	defer span.End()
	if err := s.requireCompanyWideScope(ctx); err != nil {
		return nil, err
	}
	_, resolved, err := s.buildScopeFilters(ctx, req)
	if err != nil {
		return nil, err
	}
	rows, err := s.financeLookup.AggregateLedgersByCostCenter(ctx, resolved.TenantID, resolved.CompanyID, req.DateFrom, req.DateTo)
	if err != nil {
		return nil, logging.LogAndReturn(ctx, "reports.cost_centers.ledger_failed", fmt.Errorf("aggregate ledger by cost center: %w", err))
	}
	centers, err := s.financeLookup.CostCenters(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, logging.LogAndReturn(ctx, "reports.cost_centers.list_failed", fmt.Errorf("list cost centers: %w", err))
	}
	resp := buildProfitLossByCostCenter(rows, centers)
	resp.DateFrom, resp.DateTo = req.DateFrom, req.DateTo
	roundStatementAmounts(&resp)
	return &resp, nil
}

// buildProfitLossByCostCenter gives a column to every cost center in use and
// to every other one with income or costs in the window. Whatever names no
// cost center the company has is unassigned.
func buildProfitLossByCostCenter(rows []plugincaps.FinanceCostCenterLedgerRow, centers []plugincaps.FinanceCostCenter) types.ProfitLossByCostCenterResponse {
	known := make(map[string]bool, len(centers))
	for _, c := range centers {
		known[c.ID] = true
	}
	byCenter := map[string][]plugincaps.FinanceLedgerAggregateRow{}
	var company []plugincaps.FinanceLedgerAggregateRow
	at := map[string]int{}
	for _, row := range rows {
		if row.AccountType != "revenue" && row.AccountType != "expense" {
			continue
		}
		id := row.CostCenterID
		if !known[id] {
			id = ""
		}
		byCenter[id] = append(byCenter[id], row.FinanceLedgerAggregateRow)
		if i, ok := at[row.AccountID]; ok {
			company[i].Debit += row.Debit
			company[i].Credit += row.Credit
			continue
		}
		at[row.AccountID] = len(company)
		company = append(company, row.FinanceLedgerAggregateRow)
	}
	statement := func(rows []plugincaps.FinanceLedgerAggregateRow) types.ProfitLossResponse {
		return buildProfitLoss(statementAccounts(rows))
	}
	out := types.ProfitLossByCostCenterResponse{
		Columns:    []types.CostCenterProfitLoss{},
		Unassigned: statement(byCenter[""]),
		Total:      statement(company),
	}
	for _, c := range centers {
		if !c.Active && len(byCenter[c.ID]) == 0 {
			continue
		}
		out.Columns = append(out.Columns, types.CostCenterProfitLoss{
			CostCenterID: c.ID, Code: c.Code, Name: c.Name, Kind: c.Kind, ParentID: c.ParentID, Active: c.Active,
			Statement: statement(byCenter[c.ID]),
		})
	}
	return out
}
