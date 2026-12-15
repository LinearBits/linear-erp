package service

import (
	"context"
	"fmt"
	"math"
	"sort"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
)

func (s *DefaultService) stockValuationByProducts(ctx context.Context, tenantID, companyID string, cmds []stockMutationCommand) (map[string]float64, error) {
	values := make(map[string]float64, len(cmds))
	for _, cmd := range cmds {
		values[cmd.ProductID] = 0
	}
	ids := make([]string, 0, len(values))
	for id := range values {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for start := 0; start < len(ids); start += valuationIDChunk {
		chunk := ids[start:min(start+valuationIDChunk, len(ids))]
		result, err := s.valuation.CalculateInventoryValuation(ctx, types.CalculateInventoryValuationRequest{
			TenantID: tenantID, CompanyID: companyID, ProductIDs: chunk,
		})
		if err != nil {
			return nil, err
		}
		for _, item := range result.Items {
			if _, requested := values[item.ProductID]; !requested {
				continue
			}
			// Negative stock is valued negatively (see CalculateInventoryValuation).
			if math.IsNaN(item.TotalValuation) || math.IsInf(item.TotalValuation, 0) {
				return nil, fmt.Errorf("invalid inventory valuation for product %s", item.ProductID)
			}
			values[item.ProductID] = item.TotalValuation
		}
	}
	return values, nil
}
