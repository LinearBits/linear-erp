package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/catalog/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
)

// Service is the typed catalog service interface.
type Service interface {
	crud.Service
	Variants() crud.Service
	Categories() crud.Service
	Brands() crud.Service
	UnitOfMeasures() crud.Service
	ProductAttributes() crud.Service
	PriceHistories() crud.Service

	ListProducts(ctx context.Context, filters types.ListProductsFilters) ([]types.Product, int64, error)
	GetProduct(ctx context.Context, id string) (*types.Product, error)

	// Domain-specific methods
	GetProductQuickStats(ctx context.Context, productID string) (*types.ProductQuickStats, error)
	GetProductNavigation(ctx context.Context, req types.ProductNavigationRequest) (types.ProductNavigationResponse, error)
	BulkUpdateProducts(ctx context.Context, rows []types.BulkProductUpdateRow) (*types.BulkUpdateResponse, error)
	GetProductEditHistory(
		ctx context.Context,
		productID string,
		variantID string,
		includeVariants bool,
	) (*types.ProductHistoryResponse, error)
	RollbackProductEditHistory(ctx context.Context, historyID string) (*types.ProductEditHistory, error)
	DuplicateVariant(ctx context.Context, variantID string) (*types.DuplicateVariantResponse, error)
	ImportVariants(ctx context.Context, companyID string, items []types.VariantImportItem) (*types.VariantImportResult, error)
	ImportProducts(ctx context.Context, req types.ImportProductsRequest) (*types.ProductImportResult, error)
	ValidateBarcodes(ctx context.Context, req types.BarcodeValidationRequest) (*types.BarcodeValidationResponse, error)
	LookupBarcode(ctx context.Context, req types.LookupBarcodeRequest) (*types.LookupBarcodeResponse, error)
	SetProductComponents(ctx context.Context, req types.SetProductComponentsRequest) (*types.ProductComponentsResponse, error)
	GetProductComponents(ctx context.Context, req types.GetProductComponentsRequest) (*types.ProductComponentsResponse, error)
	GetItemUnits(ctx context.Context, req ItemUnitsRequest) (*ItemUnitsResponse, error)
}
