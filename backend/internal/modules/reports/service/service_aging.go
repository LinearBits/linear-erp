package service

import (
	"context"
	"fmt"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/financesettings"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// agingSide selects customer receivables (AR) or supplier payables (AP).
type agingSide int

const (
	agingReceivable agingSide = iota
	agingPayable
)

// GetARAgingReport ages the receivables open items: customer invoices, and
// credit notes and unapplied payments as negatives.
func (s *DefaultReportService) GetARAgingReport(ctx context.Context, req types.ReportRequest) (*types.AgingReportResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultReportService.GetARAgingReport")
	defer span.End()
	if err := s.requireCompanyWideScope(ctx); err != nil {
		return nil, err
	}
	resp, err := s.buildAgingReport(ctx, req, agingReceivable)
	if err != nil {
		return nil, logging.LogAndReturn(
			ctx,
			"reports.aging.build_failed",
			fmt.Errorf("build AR aging report: %w", err),
		)
	}
	return resp, nil
}

// GetAPAgingReport ages the payables open items: supplier bills, and credit
// notes and unapplied payments as negatives. Purchase orders are commitments,
// not payables, and are not aged.
func (s *DefaultReportService) GetAPAgingReport(ctx context.Context, req types.ReportRequest) (*types.AgingReportResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultReportService.GetAPAgingReport")
	defer span.End()
	if err := s.requireCompanyWideScope(ctx); err != nil {
		return nil, err
	}
	resp, err := s.buildAgingReport(ctx, req, agingPayable)
	if err != nil {
		return nil, logging.LogAndReturn(
			ctx,
			"reports.aging.build_failed",
			fmt.Errorf("build AP aging report: %w", err),
		)
	}
	return resp, nil
}

// buildAgingReport buckets the side's open items as of the report date by
// days past due: invoices and bills by due date, credit notes and unapplied
// payments (negative) by their date. Finance computes what was open then:
// allocations and voids made after the date do not count.
func (s *DefaultReportService) buildAgingReport(
	ctx context.Context,
	req types.ReportRequest,
	side agingSide,
) (*types.AgingReportResponse, error) {
	ctx = logging.WithOperation(ctx, "reports", "buildAgingReport")
	_, resolved, err := s.buildScopeFilters(ctx, types.ReportRequest{
		TenantID: req.TenantID, CompanyID: req.CompanyID, DateTo: req.DateTo,
	})
	if err != nil {
		return nil, logging.LogAndReturn(
			ctx,
			"reports.aging.scope_resolve_failed",
			fmt.Errorf("resolve report scope: %w", err),
		)
	}
	loc := s.companyLocation(ctx, resolved.CompanyID)
	// "Now" on the company's calendar: finance compares document dates with
	// asOf's calendar date, and after midnight in the company's timezone the
	// server's date (UTC) is still yesterday, which left out every invoice
	// dated today.
	asOf := time.Now().In(loc)
	if req.DateTo != "" {
		if end, ok := dayEnd(req.DateTo, loc); ok && end.Before(asOf) {
			asOf = end
		}
	}
	name := plugincaps.SubledgerReceivable
	if side == agingPayable {
		name = plugincaps.SubledgerPayable
	}
	limits, decimals, err := s.companyAging(ctx, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	labels := financesettings.AgingLabels(limits)
	buckets := make(map[string]float64, len(labels))
	for _, l := range labels {
		buckets[l] = 0
	}
	resp := &types.AgingReportResponse{Buckets: buckets, BucketOrder: labels}
	items, err := s.financeLookup.OpenItems(ctx, resolved.TenantID, resolved.CompanyID, name, asOf)
	if err != nil {
		return nil, logging.LogAndReturn(ctx, "reports.aging.open_items_failed", fmt.Errorf("open items: %w", err))
	}
	asOfDay := calendarDay(asOf, loc)
	for _, it := range items {
		due := it.DueDate
		if it.Amount < 0 || due.IsZero() {
			due = it.Date
		}
		days := int(asOfDay.Sub(companyday.OfDocument(due, loc)).Hours() / 24)
		buckets[labels[financesettings.AgingBucketIndex(limits, days)]] += it.Amount
		resp.TotalOutstanding += it.Amount
	}
	for k, v := range buckets {
		buckets[k] = money.Round(v, decimals)
	}
	resp.TotalOutstanding = money.Round(resp.TotalOutstanding, decimals)
	return resp, nil
}

// companyAging is the company's aging day limits (Settings → Finance) and the
// minor units of its base currency, which the buckets are rounded to.
func (s *DefaultReportService) companyAging(ctx context.Context, companyID string) ([]int, int, error) {
	limits, decimals := financesettings.DefaultAgingBuckets, money.MaxDecimals
	if s.repo == nil {
		return limits, decimals, nil
	}
	company, err := s.repo.Get(ctx, "Company", companyID)
	if err != nil && !apperr.IsClientStatus(err) {
		return nil, 0, fmt.Errorf("read the company's aging limits: %w", err)
	}
	if err != nil || company == nil {
		//nolint:nilerr // intentional fallback/not-found return
		return limits, decimals, nil
	}
	return financesettings.AgingBuckets(financesettings.Settings(company["settings"])),
		money.Decimals(crud.Stringify(company["currency"])), nil
}

// calendarDay is midnight UTC of t's calendar date in loc, so day differences
// are whole days regardless of DST.
func calendarDay(t time.Time, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
