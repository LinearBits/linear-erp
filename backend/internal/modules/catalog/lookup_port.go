package catalog

import (
	"context"
	"fmt"
	"strings"

	catalogservice "github.com/LinearBits/linear-erp/internal/modules/catalog/service"
	"github.com/LinearBits/linear-erp/internal/modules/catalog/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// NewCatalogLookupPort creates a product lookup port from the given service.
// This is called during app bootstrap to register the port in the service registry.
func NewCatalogLookupPort(svc catalogservice.Service, repo plugincaps.CRUDPort) plugincaps.CatalogLookupPort {
	return &catalogLookupPortAdapter{svc: svc, repo: repo}
}

// catalogLookupPortAdapter adapts the Catalog Service to implement CatalogLookupPort.
type catalogLookupPortAdapter struct {
	svc  catalogservice.Service
	repo plugincaps.CRUDPort
}

func (a *catalogLookupPortAdapter) GetProduct(ctx context.Context, productID string) (*plugincaps.ProductInfo, error) {
	product, err := a.svc.GetProduct(ctx, productID)
	if err != nil {
		return nil, fmt.Errorf("failed to get product %s: %w", productID, err)
	}
	if product == nil {
		return nil, fmt.Errorf("product %s not found", productID)
	}

	return a.modelToInfo(product), nil
}

func (a *catalogLookupPortAdapter) GetProductBySKU(ctx context.Context, sku string) (*plugincaps.ProductInfo, error) {
	rows, err := a.productsBySKU(ctx, sku, 1)
	if err != nil {
		return nil, fmt.Errorf("failed to search products by SKU %s: %w", sku, err)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("product with SKU %s not found", sku)
	}
	product, err := conv.ToStructResult[types.Product](rows[0])
	if err != nil {
		return nil, fmt.Errorf("decode product with SKU %s: %w", sku, err)
	}
	return a.modelToInfo(&product), nil
}

// productsBySKU filters on the indexed sku column.
func (a *catalogLookupPortAdapter) productsBySKU(ctx context.Context, sku string, limit int32) ([]map[string]any, error) {
	rows, _, err := a.svc.List(ctx, map[string]any{"sku": sku}, limit, 0)
	return rows, err
}

func (a *catalogLookupPortAdapter) ListProductsByCategory(ctx context.Context, categoryID string, limit int) ([]plugincaps.ProductInfo, error) {
	products, _, err := a.svc.ListProducts(ctx, types.ListProductsFilters{
		CategoryID: categoryID,
		Page:       1,
		Size:       limit,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to list products in category %s: %w", categoryID, err)
	}

	result := make([]plugincaps.ProductInfo, 0, len(products))
	for _, p := range products {
		result = append(result, *a.modelToInfo(&p))
	}

	return result, nil
}

func (a *catalogLookupPortAdapter) ListProducts(ctx context.Context, query plugincaps.CatalogProductsQuery) (plugincaps.EntityListPage, error) {
	scope, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return plugincaps.EntityListPage{}, err
	}

	// The till lists what it can sell: an inactive product, or one taken off
	// the POS ("available in POS" off), stays out (archived ones are excluded
	// by the repository).
	filters := map[string]any{
		"tenant_id":        scope.TenantID,
		"company_id":       scope.CompanyID,
		"is_active":        true,
		"available_in_pos": true,
	}
	categoryID := strings.TrimSpace(query.CategoryID)
	brandID := strings.TrimSpace(query.BrandID)
	search := strings.TrimSpace(query.Search)
	if categoryID != "" {
		filters["category_id"] = categoryID
	}
	if brandID != "" {
		filters["brand_id"] = brandID
	}

	limit := query.Limit
	if limit <= 0 {
		limit = 500
	}
	offset := query.Offset

	if search != "" || categoryID != "" || brandID != "" {
		result, err := a.repo.QueryEntityPage(ctx, "Product", plugincaps.QueryPageParams{
			Filters:      filters,
			Query:        search,
			SearchFields: []string{"name", "sku", "barcode"},
			Limit:        limit,
			Offset:       offset,
			IncludeTotal: true,
		})
		if err != nil {
			return plugincaps.EntityListPage{}, fmt.Errorf("search products: %w", err)
		}
		total := int64(0)
		if result.Total != nil {
			total = *result.Total
		}
		items := result.Items
		// A clothes style is found by a size/colour's own SKU or barcode (the
		// till scans the variant's label) when nothing matches the products
		// themselves; its variants are then offered for the cashier to pick.
		// Only then, so a page never overflows the limit or repeats a product.
		if search != "" && offset == 0 && total == 0 && len(items) == 0 {
			extra, err := a.productsByVariantCode(ctx, filters, search, limit)
			if err != nil {
				return plugincaps.EntityListPage{}, err
			}
			items, total = extra, int64(len(extra))
		}
		return plugincaps.EntityListPage{Items: items, Total: total}, nil
	}

	result, err := a.repo.QueryEntityPage(ctx, "Product", plugincaps.QueryPageParams{
		Filters:      filters,
		Limit:        limit,
		Offset:       offset,
		IncludeTotal: true,
	})
	if err != nil {
		return plugincaps.EntityListPage{}, fmt.Errorf("list products: %w", err)
	}
	total := int64(0)
	if result.Total != nil {
		total = *result.Total
	}
	return plugincaps.EntityListPage{Items: result.Items, Total: total}, nil
}

// productsByVariantCode returns up to limit products that have an active
// variant whose SKU or barcode matches search.
func (a *catalogLookupPortAdapter) productsByVariantCode(
	ctx context.Context,
	filters map[string]any,
	search string,
	limit int32,
) ([]map[string]any, error) {
	variantFilters := map[string]any{
		"tenant_id":  filters["tenant_id"],
		"company_id": filters["company_id"],
		"is_active":  true,
	}
	variants, err := a.repo.QueryEntityPage(ctx, "ProductVariant", plugincaps.QueryPageParams{
		Filters:      variantFilters,
		Query:        search,
		SearchFields: []string{"sku", "barcode"},
		Limit:        25,
	})
	if err != nil {
		return nil, fmt.Errorf("search product variants: %w", err)
	}
	have := map[string]bool{}
	ids := make([]string, 0, len(variants.Items))
	for _, v := range variants.Items {
		id := conv.AsString(v["product_id"])
		if id == "" || have[id] || int32(len(ids)) >= limit {
			continue
		}
		have[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, nil
	}
	productFilters := make(map[string]any, len(filters)+1)
	for k, v := range filters {
		productFilters[k] = v
	}
	productFilters["id"] = map[string]any{"$in": ids}
	products, err := a.repo.QueryEntityPage(ctx, "Product", plugincaps.QueryPageParams{
		Filters: productFilters,
		Limit:   int32(len(ids)),
	})
	if err != nil {
		return nil, fmt.Errorf("load products of matching variants: %w", err)
	}
	return products.Items, nil
}

func (a *catalogLookupPortAdapter) listScoped(ctx context.Context, entity string, limit int) ([]map[string]any, error) {
	if limit <= 0 {
		limit = 500
	}
	scope, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	return a.repo.ListData(ctx, entity, map[string]any{
		"tenant_id":  scope.TenantID,
		"company_id": scope.CompanyID,
	}, int32(limit), 0)
}

func (a *catalogLookupPortAdapter) ListCategories(ctx context.Context, limit int) ([]map[string]any, error) {
	return a.listScoped(ctx, "Category", limit)
}

func (a *catalogLookupPortAdapter) ListBrands(ctx context.Context, limit int) ([]map[string]any, error) {
	return a.listScoped(ctx, "Brand", limit)
}

func (a *catalogLookupPortAdapter) ListVariants(ctx context.Context, limit int) ([]map[string]any, error) {
	return a.listScoped(ctx, "ProductVariant", limit)
}

func (a *catalogLookupPortAdapter) GetProductRecord(ctx context.Context, productID string) (map[string]any, error) {
	return a.svc.Get(ctx, productID)
}

func (a *catalogLookupPortAdapter) GetVariantRecord(ctx context.Context, variantID string) (map[string]any, error) {
	return a.svc.Variants().Get(ctx, variantID)
}

func (a *catalogLookupPortAdapter) ListProductRecords(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	return a.svc.List(ctx, filters, limit, offset)
}

func (a *catalogLookupPortAdapter) ListVariantRecords(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	return a.svc.Variants().List(ctx, filters, limit, offset)
}

func productToMap(product *types.Product) (map[string]any, error) {
	if product == nil {
		return nil, fmt.Errorf("product is nil")
	}
	return map[string]any{
		"id":                   product.ID,
		"tenant_id":            product.TenantID,
		"company_id":           product.CompanyID,
		"name":                 product.Name,
		"sku":                  product.SKU,
		"barcode":              product.Barcode,
		"price":                product.Price,
		"cost_price":           product.CostPrice,
		"category_id":          product.CategoryID,
		"brand_id":             product.BrandID,
		"is_active":            product.IsActive,
		"allow_negative_stock": product.AllowNegativeStock,
		"unit_of_measure":      product.UnitOfMeasure,
		"image_url":            product.ImageURL,
		"images":               product.Images,
	}, nil
}

// modelToInfo converts a domain model Product to a portable ProductInfo for cross-module use.
func (a *catalogLookupPortAdapter) modelToInfo(product *types.Product) *plugincaps.ProductInfo {
	return &plugincaps.ProductInfo{
		ProductID: product.ID,
		SKU:       product.SKU,
		Name:      product.Name,
		BasePrice: product.Price,
		Unit:      product.UnitOfMeasure,
		IsActive:  product.IsActive,
		Category:  product.CategoryID,
	}
}

// Ensure catalogLookupPortAdapter implements CatalogLookupPort.
var _ plugincaps.CatalogLookupPort = (*catalogLookupPortAdapter)(nil)
