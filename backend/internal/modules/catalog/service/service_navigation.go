package service

import (
	"context"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/catalog/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *DefaultService) GetProductNavigation(
	ctx context.Context,
	req types.ProductNavigationRequest,
) (types.ProductNavigationResponse, error) {
	id := strings.TrimSpace(req.ProductID)
	if id == "" {
		return types.ProductNavigationResponse{}, apperr.Validation("product_id is required")
	}
	row, err := s.repo.Get(ctx, "Product", id)
	if err != nil {
		return types.ProductNavigationResponse{}, err
	}
	if row == nil || s.authz == nil || !s.authz.PassesDataScope(ctx, "Product", row) {
		return types.ProductNavigationResponse{}, apperr.NotFound("product", id)
	}

	resolved, err := tenant.ResolveScope(ctx, crud.Stringify(row["tenant_id"]), crud.Stringify(row["company_id"]))
	if err != nil {
		return types.ProductNavigationResponse{}, err
	}
	ctx = tenant.WithScope(ctx, resolved.Scope)
	var product struct {
		CreatedAt time.Time `json:"created_at"`
		Archived  bool      `json:"archived"`
	}
	if err := conv.ToStruct(row, &product); err != nil {
		return types.ProductNavigationResponse{}, err
	}
	filters := s.authz.ApplyDataScopeToFilters(ctx, "Product", map[string]any{
		"tenant_id": resolved.TenantID, "company_id": resolved.CompanyID,
		"deleted_at": nil, "archived": product.Archived,
	})
	params := plugincaps.QueryPageParams{
		Filters: filters, IncludeArchived: product.Archived,
	}

	anchor := product.CreatedAt.UTC().Format(time.RFC3339Nano)
	newer, err := s.productNavigationCount(ctx, params, map[string]any{
		"field": "created_at", "operator": "greater_than", "value": anchor,
	})
	if err != nil {
		return types.ProductNavigationResponse{}, err
	}
	ties, err := s.productNavigationCount(ctx, params,
		map[string]any{"field": "created_at", "operator": "equals", "value": anchor},
		map[string]any{"field": "id", "operator": "less_than", "value": id, "field_type": "text"},
	)
	if err != nil {
		return types.ProductNavigationResponse{}, err
	}

	params.Offset = int32(min(max(newer+ties-1, 0), math.MaxInt32))
	params.Limit = 3
	params.Sort = "-created_at,id"
	params.IncludeTotal = true
	page, err := s.repo.QueryEntityPage(ctx, "Product", params)
	if err != nil {
		return types.ProductNavigationResponse{}, err
	}
	response := types.ProductNavigationResponse{}
	for index, item := range page.Items {
		if crud.Stringify(item["id"]) != id {
			continue
		}
		response.Position = int64(params.Offset) + int64(index) + 1
		if page.Total != nil {
			response.Total = *page.Total
		}
		if index > 0 {
			response.PreviousID = crud.Stringify(page.Items[index-1]["id"])
		}
		if index+1 < len(page.Items) {
			response.NextID = crud.Stringify(page.Items[index+1]["id"])
		}
		break
	}
	return response, nil
}

func (s *DefaultService) productNavigationCount(
	ctx context.Context,
	params plugincaps.QueryPageParams,
	rules ...any,
) (int64, error) {
	params.AdvancedQuery = map[string]any{"custom_rules": rules}
	return s.repo.CountEntity(ctx, "Product", params)
}
