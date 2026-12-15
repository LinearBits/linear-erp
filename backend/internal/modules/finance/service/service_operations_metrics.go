package service

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// GetFinanceMetrics reports the finance dashboard's figures, uncached: a
// posting shows at once on every replica.
func (s *DefaultService) GetFinanceMetrics(
	ctx context.Context,
	req types.GetFinanceMetricsRequest,
) (*types.GetFinanceMetricsResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetFinanceMetrics")
	defer span.End()
	ctx = s.ContextWithOp(ctx, "GetFinanceMetrics")

	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return nil, err
	}
	currency, err := s.companyBaseCurrency(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	resp := &types.GetFinanceMetricsResponse{Currency: currency}
	decimals := money.Decimals(currency)
	snap, err := s.financeRepo.AggregateFinanceMetrics(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "finance.metrics.aggregate_failed", "finance.service.GetFinanceMetrics", "aggregate", err)
	}
	if snap != nil {
		resp.TotalInvoiced = money.Round(snap.InvoicedTotal, decimals)
		resp.InvoicesCount = snap.InvoicesCount
		resp.TotalPayments = money.Round(snap.ReceivedPayments, decimals)
		resp.PendingPaymentsAmount = money.Round(snap.PendingPaymentsAmount, decimals)
		resp.PendingPaymentsCount = snap.PendingPaymentsCount
	}
	now := time.Now().UTC()
	// As of the end of the company's today, as every other open-items read:
	// the UTC day leaves out documents dated today in the first hours of a
	// day east of UTC.
	asOf, err := s.asOfEndOfDay(ctx, resolved.CompanyID, "")
	if err != nil {
		return nil, err
	}
	items, err := s.financeRepo.OpenItems(ctx, resolved.TenantID, resolved.CompanyID, types.SideReceivable, asOf)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "finance.metrics.open_items_failed", "finance.service.GetFinanceMetrics", "open_items", err)
	}
	// Overdue by the company's day: a due date is a calendar date.
	today := companyday.Today(ctx, s.deps.CRUD, resolved.CompanyID, now)
	for _, it := range items {
		if it.Kind != "invoice" || it.Amount <= 0 {
			continue
		}
		resp.UnpaidAmount += it.Amount
		resp.UnpaidCount++
		// Overdue once its due day has passed.
		if !it.DueDate.IsZero() && it.DueDate.UTC().Before(today) {
			resp.OverdueAmount += it.Amount
			resp.OverdueCount++
		}
	}
	resp.UnpaidAmount = money.Round(resp.UnpaidAmount, decimals)
	resp.OverdueAmount = money.Round(resp.OverdueAmount, decimals)
	if resp.TotalInvoiced > 0 {
		collected := max(resp.TotalInvoiced-resp.UnpaidAmount, 0)
		resp.CollectionRate = min(collected/resp.TotalInvoiced*100, 100)
	}
	return resp, nil
}

func normalizeInvoiceMetricsType(raw string) (string, error) {
	invoiceType := strings.ToLower(strings.TrimSpace(raw))
	switch invoiceType {
	case "", "sales", "purchase":
		return invoiceType, nil
	default:
		return "", apperr.Validation("invoice_type must be sales, purchase, or empty")
	}
}

// GetInvoiceMetrics returns the caller company's invoice list KPI aggregates.
func (s *DefaultService) GetInvoiceMetrics(
	ctx context.Context,
	req types.InvoiceListMetricsRequest,
) (*types.InvoiceListMetricsSnapshot, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetInvoiceMetrics")
	defer span.End()
	ctx = s.ContextWithOp(ctx, "GetInvoiceMetrics")

	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" || scope.CompanyID == "" {
		return nil, apperr.Validation("a company is required")
	}
	invoiceType, err := normalizeInvoiceMetricsType(req.InvoiceType)
	if err != nil {
		return nil, err
	}
	if s.financeRepo == nil {
		return nil, apperr.ServiceUnavailable("finance repository is not initialized")
	}
	return s.financeRepo.AggregateInvoiceMetrics(ctx, scope.TenantID, scope.CompanyID, invoiceType)
}
