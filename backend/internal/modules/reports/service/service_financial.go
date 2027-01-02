package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// Ledger reports (statements, tax, aging, transactions) are not cached: a
// posting must show at once, and each is one aggregate query.

// aggregateLedgers sums posted ledger lines per account through finance (the
// one ledger query: posted and reversed journals only, on their accounting
// date).
func (s *DefaultReportService) aggregateLedgers(
	ctx context.Context,
	req types.ReportRequest,
) ([]plugincaps.FinanceLedgerAggregateRow, error) {
	_, resolved, err := s.buildScopeFilters(ctx, req)
	if err != nil {
		return nil, logging.LogAndReturn(
			ctx,
			"reports.ledgers.scope_resolve_failed",
			fmt.Errorf("resolve report scope: %w", err),
		)
	}
	rows, err := s.financeLookup.AggregateLedgers(ctx, resolved.TenantID, resolved.CompanyID, req.DateFrom, req.DateTo)
	if err != nil {
		return nil, logging.LogAndReturn(
			ctx,
			"reports.ledgers.finance_lookup_failed",
			fmt.Errorf("aggregate ledgers via finance lookup: %w", err),
		)
	}
	return rows, nil
}

// requireCompanyWideScope refuses ledger statements to a caller limited to
// their own records: a statement is company-wide by nature.
func (s *DefaultReportService) requireCompanyWideScope(ctx context.Context) error {
	if s.authz != nil && plugincaps.SeesPartOfCompany(ctx, s.authz, "") {
		return apperr.Forbidden("financial statements are not available to roles limited to part of the company's records")
	}
	return nil
}

// statementAccounts aggregates the posted ledger over the request's window
// into accounts with their natural balances.
func (s *DefaultReportService) statementAccounts(ctx context.Context, req types.ReportRequest) ([]types.StatementAccount, error) {
	if err := s.requireCompanyWideScope(ctx); err != nil {
		return nil, err
	}
	rows, err := s.aggregateLedgers(ctx, req)
	if err != nil {
		return nil, err
	}
	return statementAccounts(rows), nil
}

// GetTrialBalance lists every account with a balance over the window, on its
// debit or credit side.
func (s *DefaultReportService) GetTrialBalance(ctx context.Context, req types.ReportRequest) (*types.TrialBalanceResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultReportService.GetTrialBalance")
	defer span.End()
	accounts, err := s.statementAccounts(ctx, req)
	if err != nil {
		return nil, err
	}
	resp := buildTrialBalance(accounts)
	resp.DateFrom, resp.DateTo = req.DateFrom, req.DateTo
	roundStatementAmounts(&resp)
	return &resp, nil
}

// GetProfitLoss is revenue less cost of sales and expenses over the window.
func (s *DefaultReportService) GetProfitLoss(ctx context.Context, req types.ReportRequest) (*types.ProfitLossResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultReportService.GetProfitLoss")
	defer span.End()
	accounts, err := s.statementAccounts(ctx, req)
	if err != nil {
		return nil, err
	}
	resp := buildProfitLoss(accounts)
	resp.DateFrom, resp.DateTo = req.DateFrom, req.DateTo
	roundStatementAmounts(&resp)
	return &resp, nil
}

// GetBalanceSheet is the position at DateTo (every posting up to it). The
// earnings since the company's fiscal year started are this year's profit;
// earlier earnings are shown under retained earnings. An unbalanced ledger is
// reported as such (IsBalanced, Difference, Unclassified), never hidden.
func (s *DefaultReportService) GetBalanceSheet(ctx context.Context, req types.ReportRequest) (*types.BalanceSheetResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultReportService.GetBalanceSheet")
	defer span.End()
	_, resolved, err := s.buildScopeFilters(ctx, req)
	if err != nil {
		return nil, err
	}
	loc := s.companyLocation(ctx, resolved.CompanyID)
	asOf := strings.TrimSpace(req.DateTo)
	if asOf == "" {
		asOf = time.Now().In(loc).Format(time.DateOnly)
	}
	fyAsOf := asOf
	if parsed, ok := dayStart(asOf, loc); ok {
		fyAsOf = parsed.Format(time.DateOnly)
	}
	cumulative, err := s.statementAccounts(ctx, types.ReportRequest{TenantID: req.TenantID, CompanyID: req.CompanyID, DateTo: asOf})
	if err != nil {
		return nil, err
	}
	startMonth, err := s.companyFiscalYearStart(ctx, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	fyStart := fiscalYearStart(fyAsOf, startMonth)
	yearToDate, err := s.statementAccounts(ctx, types.ReportRequest{TenantID: req.TenantID, CompanyID: req.CompanyID, DateFrom: fyStart, DateTo: asOf})
	if err != nil {
		return nil, err
	}
	resp := buildBalanceSheet(cumulative, netEarnings(yearToDate))
	resp.FiscalYearStart, resp.DateTo = fyStart, asOf
	roundStatementAmounts(&resp)
	return &resp, nil
}

// GetCashFlow is the indirect-method cash flow over the window from the
// ledger; it ties to the movement on the cash and bank accounts.
func (s *DefaultReportService) GetCashFlow(ctx context.Context, req types.ReportRequest) (*types.CashFlowResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultReportService.GetCashFlow")
	defer span.End()
	period, err := s.statementAccounts(ctx, req)
	if err != nil {
		return nil, err
	}
	cumulative, err := s.statementAccounts(ctx, types.ReportRequest{TenantID: req.TenantID, CompanyID: req.CompanyID, DateTo: req.DateTo})
	if err != nil {
		return nil, err
	}
	resp := buildCashFlow(period, cashBalance(cumulative))
	resp.DateFrom, resp.DateTo = req.DateFrom, req.DateTo
	roundStatementAmounts(&resp)
	return &resp, nil
}

// companyFiscalYearStart is the month (1-12) the company's fiscal year starts.
func (s *DefaultReportService) companyFiscalYearStart(ctx context.Context, companyID string) (int, error) {
	company, err := s.repo.Get(ctx, "Company", companyID)
	if err != nil && !apperr.IsClientStatus(err) {
		return 0, fmt.Errorf("read the company's fiscal year: %w", err)
	}
	if err != nil || company == nil {
		//nolint:nilerr // intentional fallback/not-found return
		return 1, nil
	}
	return int(conv.ToFloat64(company["fiscal_year_start"])), nil
}

// fiscalYearStart is the first day (YYYY-MM-DD) of the fiscal year holding
// asOf, for a fiscal year starting in startMonth (1-12; January otherwise).
func fiscalYearStart(asOf string, startMonth int) string {
	if startMonth < 1 || startMonth > 12 {
		startMonth = 1
	}
	d, err := time.Parse("2006-01-02", asOf[:min(10, len(asOf))])
	if err != nil {
		d = time.Now().UTC()
	}
	year := d.Year()
	if int(d.Month()) < startMonth {
		year--
	}
	return time.Date(year, time.Month(startMonth), 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
}
