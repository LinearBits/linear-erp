package service

import (
	"context"
	"log/slog"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// GetProductVariants returns all variants for a single product, scoped to the
// caller's tenant/company. This endpoint is called on-demand when a cashier
// taps a product that has variants, instead of bulk-loading all variants at
// POS init time.
func (s *DefaultService) GetProductVariants(
	ctx context.Context,
	req types.GetProductVariantsRequest,
) (*types.ProductVariantsResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetProductVariants")
	defer span.End()
	ctx = logging.WithOperation(ctx, "pos", "GetProductVariants")

	productID := strings.TrimSpace(req.ProductID)
	if productID == "" {
		return nil, apperr.BadRequest("product_id is required")
	}

	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return nil, err
	}

	// Fetch variants filtered by product_id + tenant/company scope.
	scopeFilters := map[string]any{
		"tenant_id":  resolved.TenantID,
		"company_id": resolved.CompanyID,
		"product_id": productID,
	}

	items, _, err := s.catalogLookup.ListVariantRecords(ctx, scopeFilters, 500, 0)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx,
			"pos.get_product_variants.list_failed",
			"GetProductVariants", "list_variants", err)
	}

	variants, convErr := conv.ToStructResult[[]types.ProductVariant](items)
	if convErr != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "pos.get_product_variants.conversion_warning",
			slog.String("product_id", productID),
			slog.String("error", convErr.Error()),
		)
		variants = []types.ProductVariant{}
	}
	if err := s.applyVariantRegisterStock(ctx, resolved, req.RegisterID, productID, variants); err != nil {
		return nil, err
	}

	return &types.ProductVariantsResponse{
		Success:   true,
		ProductID: productID,
		Variants:  variants,
		Total:     len(variants),
	}, nil
}
