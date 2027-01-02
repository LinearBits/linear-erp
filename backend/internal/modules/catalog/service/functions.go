package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/catalog/types"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func RegisterFunctions(registry *functions.Registry, svc Service) {
	functions.RegisterTyped(
		registry,
		"bulkUpdateProducts",
		func(ctx context.Context, req types.BulkUpdateProductsRequest) (any, error) {
			rows, err := req.ParseRows()
			if err != nil {
				return nil, err
			}
			return svc.BulkUpdateProducts(ctx, rows)
		},
		functions.WithPermission("product", plugincaps.ActionEdit),
	)

	functions.RegisterTyped(registry, "productEditHistory", func(ctx context.Context, req struct {
		Action     string  `json:"action"`
		ProductID  string  `json:"product_id"`
		VariantID  *string `json:"variant_id"`
		IncludeVar *bool   `json:"include_variants"`
		HistoryID  string  `json:"history_id"`
	},
	) (any, error) {
		switch req.Action {
		case "list":
			includeVariants := true
			if req.IncludeVar != nil {
				includeVariants = *req.IncludeVar
			}
			var vid string
			if req.VariantID != nil {
				vid = *req.VariantID
			}
			return svc.GetProductEditHistory(ctx, req.ProductID, vid, includeVariants)
		case "rollback":
			return svc.RollbackProductEditHistory(ctx, req.HistoryID)
		default:
			return nil, apperr.Validation("productEditHistory action must be list or rollback")
		}
	}, functions.WithPermission("product", plugincaps.ActionView))

	functions.RegisterTyped(registry, "duplicateVariant", func(ctx context.Context, req struct {
		VariantID string `json:"variant_id"`
	},
	) (any, error) {
		return svc.DuplicateVariant(ctx, req.VariantID)
	}, functions.WithPermission("productvariant", plugincaps.ActionCreate))

	functions.RegisterTyped(registry, "importVariantsFromCsv", func(ctx context.Context, req struct {
		CompanyID string                    `json:"company_id,omitempty"`
		Variants  []types.VariantImportItem `json:"variants"`
	},
	) (any, error) {
		return svc.ImportVariants(ctx, req.CompanyID, req.Variants)
	}, functions.WithPermission("productvariant", plugincaps.ActionCreate))

	functions.RegisterTyped(registry, "importProducts", func(ctx context.Context, req types.ImportProductsRequest) (any, error) {
		return svc.ImportProducts(ctx, req)
	}, functions.WithPermission("product", plugincaps.ActionCreate), functions.WithWholeCompany())

	functions.RegisterTyped(
		registry,
		"validateBarcodesUnique",
		func(ctx context.Context, req types.BarcodeValidationRequest) (any, error) {
			return svc.ValidateBarcodes(ctx, req)
		},
		functions.WithPermission("product", plugincaps.ActionView),
		functions.WithReadOnly(),
	)

	functions.RegisterTyped(registry, "getProductNavigation", svc.GetProductNavigation,
		functions.WithPermission("product", plugincaps.ActionView), functions.WithReadOnly())

	functions.RegisterTyped(registry, "getProductQuickStats", func(ctx context.Context, req struct {
		ProductID string `json:"product_id"`
	},
	) (any, error) {
		if req.ProductID == "" {
			return nil, apperr.Validation("product_id is required")
		}
		return svc.GetProductQuickStats(ctx, req.ProductID)
	}, functions.WithPermission("product", plugincaps.ActionView), functions.WithReadOnly())

	functions.RegisterTyped(
		registry,
		"lookupBarcode",
		func(ctx context.Context, req types.LookupBarcodeRequest) (any, error) {
			return svc.LookupBarcode(ctx, req)
		},
		functions.WithPermission("product", plugincaps.ActionView),
		functions.WithReadOnly(),
	)

	functions.RegisterTyped(registry, "getProductComponents", svc.GetProductComponents,
		functions.WithPermission("product", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "setProductComponents", svc.SetProductComponents,
		functions.WithPermission("product", plugincaps.ActionEdit))
	functions.RegisterTyped(registry, "getItemUnits", svc.GetItemUnits,
		functions.WithPermission("product", plugincaps.ActionView), functions.WithReadOnly())
}
