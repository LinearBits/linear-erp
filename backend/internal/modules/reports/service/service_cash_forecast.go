package service

import (
	"context"
	"fmt"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// CashForecastRequest is the payload of getCashForecast. Left out, the
// forecast runs 13 weeks with every receipt on its due day and all of what
// is overdue counted.
type CashForecastRequest struct {
	TenantID  string `json:"tenant_id,omitempty"`
	CompanyID string `json:"company_id,omitempty"`
	// Weeks is how many weeks to project (1 to 26).
	Weeks int `json:"weeks"`
	// CollectionSlipDays moves every receipt this many days past its due day
	// (0 to 120).
	CollectionSlipDays int `json:"collection_slip_days"`
	// OverdueCollectionPercent is the share of overdue receivables to count
	// on (0 to 100).
	OverdueCollectionPercent *float64 `json:"overdue_collection_percent"`
}

func (r CashForecastRequest) assumptions() (CashAssumptions, error) {
	a := CashAssumptions{Weeks: DefaultForecastWeeks, OverdueCollectionPercent: 100}
	if r.Weeks != 0 {
		if r.Weeks < 1 || r.Weeks > maxForecastWeeks {
			return a, apperr.Validation(fmt.Sprintf("weeks must be from 1 to %d", maxForecastWeeks))
		}
		a.Weeks = r.Weeks
	}
	if r.CollectionSlipDays < 0 || r.CollectionSlipDays > 120 {
		return a, apperr.Validation("collection_slip_days must be from 0 to 120")
	}
	a.CollectionSlipDays = r.CollectionSlipDays
	if r.OverdueCollectionPercent != nil {
		if *r.OverdueCollectionPercent < 0 || *r.OverdueCollectionPercent > 100 {
			return a, apperr.Validation("overdue_collection_percent must be from 0 to 100")
		}
		a.OverdueCollectionPercent = *r.OverdueCollectionPercent
	}
	return a, nil
}

// GetCashForecast projects the company's cash week by week: the balance of
// its cash and bank accounts today, plus what customers owe when it falls
// due, less what is owed to suppliers when it falls due (see
// BuildCashForecast). It reads the ledger and the open items as finance has
// them now; purchase orders not yet billed, payroll and other costs that are
// not open documents are not in it. Open items are in the base currency at
// the rate each document was booked at: what a foreign-currency invoice
// brings in at the rate of the day it is paid may differ.
func (s *DefaultReportService) GetCashForecast(ctx context.Context, req CashForecastRequest) (*CashForecast, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultReportService.GetCashForecast")
	defer span.End()
	if err := s.requireCompanyWideScope(ctx); err != nil {
		return nil, err
	}
	assumptions, err := req.assumptions()
	if err != nil {
		return nil, err
	}
	ctx = logging.WithOperation(ctx, "reports", "GetCashForecast")
	scopeReq := types.ReportRequest{TenantID: req.TenantID, CompanyID: req.CompanyID}
	_, resolved, err := s.buildScopeFilters(ctx, scopeReq)
	if err != nil {
		return nil, logging.LogAndReturn(ctx, "reports.cash_forecast.scope_resolve_failed", fmt.Errorf("resolve report scope: %w", err))
	}
	loc := s.companyLocation(ctx, resolved.CompanyID)
	now := time.Now().In(loc)
	today := calendarDay(now, loc)

	scopeReq.DateTo = today.Format(time.DateOnly)
	cumulative, err := s.statementAccounts(ctx, scopeReq)
	if err != nil {
		return nil, err
	}
	sides := make(map[string][]CashItem, 2)
	for _, side := range []string{plugincaps.SubledgerReceivable, plugincaps.SubledgerPayable} {
		items, err := s.financeLookup.OpenItems(ctx, resolved.TenantID, resolved.CompanyID, side, now)
		if err != nil {
			return nil, logging.LogAndReturn(ctx, "reports.cash_forecast.open_items_failed", fmt.Errorf("%s open items: %w", side, err))
		}
		out := make([]CashItem, 0, len(items))
		for _, it := range items {
			item := CashItem{ID: it.ID, Number: it.Number, PartyID: it.PartyID, Amount: it.Amount}
			if !it.Date.IsZero() {
				item.Date = companyday.OfDocument(it.Date, loc)
			}
			if !it.DueDate.IsZero() {
				item.Due = companyday.OfDocument(it.DueDate, loc)
			}
			if item.Date.IsZero() && item.Due.IsZero() {
				// A document with no date at all is expected now.
				item.Date = today
			}
			out = append(out, item)
		}
		sides[side] = out
	}
	_, decimals, err := s.companyAging(ctx, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	forecast := BuildCashForecast(cashBalance(cumulative), sides[plugincaps.SubledgerReceivable],
		sides[plugincaps.SubledgerPayable], today, assumptions, decimals)
	return &forecast, nil
}
