package service

import (
	"context"

	salesrepo "github.com/LinearBits/linear-erp/internal/modules/sales/repository"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *DefaultService) documentMetrics() documentMetricsStore {
	if s.metricsRepo != nil {
		return s.metricsRepo
	}
	if repo, ok := s.salesRepo.(documentMetricsStore); ok {
		return repo
	}
	if s.deps.DB != nil {
		return salesrepo.NewRepository(s.deps.DB)
	}
	return nil
}

func companyScope(ctx context.Context) (tenant.Scope, error) {
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" || scope.CompanyID == "" {
		return scope, apperr.Validation("a company is required")
	}
	return scope, nil
}

// GetSalesOrderMetrics returns the caller company's sales-order KPI aggregates.
func (s *DefaultService) GetSalesOrderMetrics(ctx context.Context) (*types.DocumentListMetricsSnapshot, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetSalesOrderMetrics")
	defer span.End()
	scope, err := companyScope(ctx)
	if err != nil {
		return nil, err
	}
	repo := s.documentMetrics()
	if repo == nil {
		return nil, apperr.ServiceUnavailable("sales repository is not initialized")
	}
	return repo.AggregateSalesOrderMetrics(ctx, scope.TenantID, scope.CompanyID)
}

// GetQuotationMetrics returns the caller company's quotation KPI aggregates.
func (s *DefaultService) GetQuotationMetrics(ctx context.Context) (*types.DocumentListMetricsSnapshot, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetQuotationMetrics")
	defer span.End()
	scope, err := companyScope(ctx)
	if err != nil {
		return nil, err
	}
	repo := s.documentMetrics()
	if repo == nil {
		return nil, apperr.ServiceUnavailable("sales repository is not initialized")
	}
	return repo.AggregateQuotationMetrics(ctx, scope.TenantID, scope.CompanyID)
}
