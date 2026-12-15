package plugincaps

import (
	"context"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// CRUDCatalogLookup adapts platform.crud for catalog-domain reads without importing feature modules.
type CRUDCatalogLookup struct {
	crud CRUDPort
}

// NewCRUDCatalogLookup returns a CatalogLookupPort backed by CRUDPort.
func NewCRUDCatalogLookup(crud CRUDPort) CatalogLookupPort {
	return &CRUDCatalogLookup{crud: crud}
}

func (p *CRUDCatalogLookup) GetProduct(ctx context.Context, productID string) (*ProductInfo, error) {
	row, err := p.GetProductRecord(ctx, productID)
	if err != nil {
		return nil, err
	}
	return &ProductInfo{
		ProductID: productID,
		Name:      crudStringify(row["name"]),
		SKU:       crudStringify(row["sku"]),
		BasePrice: crudToFloat64(row["price"]),
	}, nil
}

func (p *CRUDCatalogLookup) GetProductBySKU(ctx context.Context, sku string) (*ProductInfo, error) {
	items, _, err := p.crud.List(ctx, "Product", map[string]any{"sku": sku}, 5, 0)
	if err != nil {
		logCRUDFailure(ctx, "plugincaps.catalog.get_product_by_sku_failed", "plugincaps.CRUDCatalogLookup.GetProductBySKU", "crud_list", err)
		return nil, err
	}
	for _, row := range items {
		if crudStringify(row["sku"]) == sku {
			return &ProductInfo{
				ProductID: crudStringify(row["id"]),
				Name:      crudStringify(row["name"]),
				SKU:       sku,
				BasePrice: crudToFloat64(row["price"]),
			}, nil
		}
	}
	return nil, apperr.NotFound("Product", sku)
}

func (p *CRUDCatalogLookup) ListProductsByCategory(ctx context.Context, categoryID string, limit int) ([]ProductInfo, error) {
	if limit <= 0 {
		limit = 25
	}
	items, _, err := p.crud.List(ctx, "Product", map[string]any{"category_id": categoryID}, int32(limit), 0)
	if err != nil {
		logCRUDFailure(ctx, "plugincaps.catalog.list_products_by_category_failed", "plugincaps.CRUDCatalogLookup.ListProductsByCategory", "crud_list", err)
		return nil, err
	}
	out := make([]ProductInfo, 0, len(items))
	for _, row := range items {
		out = append(out, ProductInfo{
			ProductID: crudStringify(row["id"]),
			Name:      crudStringify(row["name"]),
			SKU:       crudStringify(row["sku"]),
			BasePrice: crudToFloat64(row["price"]),
		})
	}
	return out, nil
}

func (p *CRUDCatalogLookup) ListProducts(ctx context.Context, query CatalogProductsQuery) (EntityListPage, error) {
	filters := map[string]any{}
	if query.CategoryID != "" {
		filters["category_id"] = query.CategoryID
	}
	if query.BrandID != "" {
		filters["brand_id"] = query.BrandID
	}
	if strings.TrimSpace(query.Search) != "" {
		result, err := p.crud.QueryEntityPage(ctx, "Product", QueryPageParams{
			Filters: filters, Query: query.Search,
			SearchFields: []string{"name", "sku", "barcode"},
			Limit:        query.Limit, Offset: query.Offset, IncludeTotal: true,
		})
		if err != nil {
			logCRUDFailure(ctx, "plugincaps.catalog.list_products_query_failed", "plugincaps.CRUDCatalogLookup.ListProducts", "query_entity_page", err)
			return EntityListPage{}, err
		}
		total := int64(0)
		if result.Total != nil {
			total = *result.Total
		}
		return EntityListPage{Items: result.Items, Total: total}, nil
	}
	items, total, err := p.listRecords(ctx, "Product", "plugincaps.catalog.list_products_failed", "plugincaps.CRUDCatalogLookup.ListProducts", filters, query.Limit, query.Offset)
	if err != nil {
		return EntityListPage{}, err
	}
	return EntityListPage{Items: items, Total: total}, nil
}

func (p *CRUDCatalogLookup) listCapped(ctx context.Context, entity, event, location string, limit int) ([]map[string]any, error) {
	return crudListCapped(ctx, p.crud, entity, event, location, limit)
}

func (p *CRUDCatalogLookup) getRecord(ctx context.Context, entity, id, requiredMsg, event, location string) (map[string]any, error) {
	return crudGetRecord(ctx, p.crud, entity, id, requiredMsg, event, location)
}

func (p *CRUDCatalogLookup) listRecords(ctx context.Context, entity, event, location string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	return crudListRecords(ctx, p.crud, entity, event, location, filters, limit, offset)
}

func (p *CRUDCatalogLookup) ListCategories(ctx context.Context, limit int) ([]map[string]any, error) {
	return p.listCapped(ctx, "Category", "plugincaps.catalog.list_categories_failed", "plugincaps.CRUDCatalogLookup.ListCategories", limit)
}

func (p *CRUDCatalogLookup) ListBrands(ctx context.Context, limit int) ([]map[string]any, error) {
	return p.listCapped(ctx, "Brand", "plugincaps.catalog.list_brands_failed", "plugincaps.CRUDCatalogLookup.ListBrands", limit)
}

func (p *CRUDCatalogLookup) ListVariants(ctx context.Context, limit int) ([]map[string]any, error) {
	return p.listCapped(ctx, "ProductVariant", "plugincaps.catalog.list_variants_failed", "plugincaps.CRUDCatalogLookup.ListVariants", limit)
}

func (p *CRUDCatalogLookup) GetProductRecord(ctx context.Context, productID string) (map[string]any, error) {
	return p.getRecord(ctx, "Product", productID, "product_id is required", "plugincaps.catalog.get_product_record_failed", "plugincaps.CRUDCatalogLookup.GetProductRecord")
}

func (p *CRUDCatalogLookup) GetVariantRecord(ctx context.Context, variantID string) (map[string]any, error) {
	return p.getRecord(ctx, "ProductVariant", variantID, "variant_id is required", "plugincaps.catalog.get_variant_record_failed", "plugincaps.CRUDCatalogLookup.GetVariantRecord")
}

func (p *CRUDCatalogLookup) ListProductRecords(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	return p.listRecords(ctx, "Product", "plugincaps.catalog.list_product_records_failed", "plugincaps.CRUDCatalogLookup.ListProductRecords", filters, limit, offset)
}

func (p *CRUDCatalogLookup) ListVariantRecords(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	return p.listRecords(ctx, "ProductVariant", "plugincaps.catalog.list_variant_records_failed", "plugincaps.CRUDCatalogLookup.ListVariantRecords", filters, limit, offset)
}

var _ CatalogLookupPort = (*CRUDCatalogLookup)(nil)
