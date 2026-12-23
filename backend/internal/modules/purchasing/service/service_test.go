package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/purchasing/types"
)

type stubMetricsRepo struct {
	types.Repository
	tenantID, companyID string
}

func (s *stubMetricsRepo) AggregatePurchaseOrderMetrics(_ context.Context, tenantID, companyID string) (*types.PurchaseOrderMetricsSnapshot, error) {
	s.tenantID, s.companyID = tenantID, companyID
	return &types.PurchaseOrderMetricsSnapshot{
		TotalCount: 3, TotalAmount: 1500, AmountsByCurrency: map[string]float64{"EGP": 1000, "USD": 500},
	}, nil
}
