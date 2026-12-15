package service

import (
	"context"
	"sort"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/defaultwarehouse"
	"github.com/LinearBits/linear-erp/internal/platform/docpricing"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Catalog list requests are capped at 1000 rows by the entity repository.
const catalogLookupBatchSize = 500

func listCatalogRecordsByIDs(
	ctx context.Context,
	tenantID, companyID string,
	ids map[string]struct{},
	list func(context.Context, map[string]any, int32, int32) ([]map[string]any, int64, error),
) ([]map[string]any, error) {
	idList := make([]string, 0, len(ids))
	for id := range ids {
		idList = append(idList, id)
	}
	sort.Strings(idList)

	rows := make([]map[string]any, 0, len(ids))
	for start := 0; start < len(idList); start += catalogLookupBatchSize {
		end := min(start+catalogLookupBatchSize, len(idList))
		filters := pagination.SkipTotal(map[string]any{"id": map[string]any{"$in": idList[start:end]}})
		if tenantID != "" {
			filters["tenant_id"] = tenantID
		}
		if companyID != "" {
			filters["company_id"] = companyID
		}
		page, _, err := list(ctx, filters, int32(end-start), 0)
		if err != nil {
			return nil, err
		}
		rows = append(rows, page...)
	}
	return rows, nil
}

// loadProductsByIDs loads the sale's products and their catalog tax profiles.
func (s *DefaultService) loadProductsByIDs(
	ctx context.Context,
	TenantID, CompanyID string,
	ids map[string]struct{},
) (map[string]*types.Product, map[string]docpricing.TaxSettings, error) {
	if len(ids) == 0 {
		return nil, nil, nil
	}

	maps, err := listCatalogRecordsByIDs(ctx, TenantID, CompanyID, ids, s.catalogLookup.ListProductRecords)
	if err != nil {
		return nil, nil, logging.LogAndReturn(ctx, "sales.batch_load.Product.failed", err)
	}
	cachePricingCatalogRows(ctx, "Product", maps)

	Items, err := conv.ToStructResult[[]types.Product](maps)
	if err != nil {
		return nil, nil, err
	}

	out := make(map[string]*types.Product, len(Items))
	for i := range Items {
		out[Items[i].ID] = &Items[i]
	}
	profiles := make(map[string]docpricing.TaxSettings, len(maps))
	for _, row := range maps {
		profiles[conv.AsString(row["id"])], _ = docpricing.TaxSettingsFromRow(row)
	}
	return out, profiles, nil
}

func (s *DefaultService) loadVariantsByIDs(
	ctx context.Context,
	ids map[string]struct{},
) (map[string]*types.ProductVariant, map[string]docpricing.TaxSettings, error) {
	if len(ids) == 0 {
		return nil, nil, nil
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, nil, err
	}

	maps, err := listCatalogRecordsByIDs(ctx, resolved.TenantID, resolved.CompanyID, ids, s.catalogLookup.ListVariantRecords)
	if err != nil {
		return nil, nil, logging.LogAndReturn(ctx, "sales.batch_load.ProductVariant.failed", err)
	}
	cachePricingCatalogRows(ctx, "ProductVariant", maps)

	Items, err := conv.ToStructResult[[]types.ProductVariant](maps)
	if err != nil {
		return nil, nil, err
	}

	out := make(map[string]*types.ProductVariant, len(Items))
	for i := range Items {
		out[Items[i].ID] = &Items[i]
	}
	// A variant's own tax settings replace the product's.
	profiles := make(map[string]docpricing.TaxSettings)
	for _, row := range maps {
		if settings, set := docpricing.TaxSettingsFromRow(row); set {
			profiles[conv.AsString(row["id"])] = settings
		}
	}
	return out, profiles, nil
}

// productsWithVariants returns which of the products have variants: their
// stock is held per variant, so they sell only as a variant.
func (s *DefaultService) productsWithVariants(
	ctx context.Context,
	tenantID, companyID string,
	ids map[string]struct{},
) (map[string]struct{}, error) {
	out := make(map[string]struct{})
	if len(ids) == 0 {
		return out, nil
	}
	filters := pagination.SkipTotal(map[string]any{"__fields": []string{"product_id"}})
	if tenantID != "" {
		filters["tenant_id"] = tenantID
	}
	if companyID != "" {
		filters["company_id"] = companyID
	}
	batch := int32(pagination.InternalScanBatch)
	productIDs := setKeys(ids)
	for start := 0; start < len(productIDs); start += catalogLookupBatchSize {
		end := min(start+catalogLookupBatchSize, len(productIDs))
		filters["product_id"] = map[string]any{"$in": productIDs[start:end]}
		foundBefore := len(out)
		for offset := int32(0); ; offset += batch {
			page, _, err := s.catalogLookup.ListVariantRecords(ctx, filters, batch, offset)
			if err != nil {
				return nil, logging.LogAndReturn(ctx, "sales.batch_load.ProductVariant.by_product_failed", err)
			}
			for _, row := range page {
				out[conv.AsString(row["product_id"])] = struct{}{}
			}
			if len(page) < int(batch) || len(out)-foundBefore == end-start {
				break
			}
		}
	}
	return out, nil
}

// resolveSaleWarehouseID is the warehouse sale lines without their own
// warehouse_id draw from: the payload's, else the register's, else the
// company's default warehouse (the oldest active one, the same the POS
// product list reads).
func (s *DefaultService) resolveSaleWarehouseID(ctx context.Context, p saleParams) (string, error) {
	if p.WarehouseID != "" {
		return p.WarehouseID, nil
	}
	if p.RegisterID != "" {
		rawReg, err := s.posLookup.GetRegister(ctx, p.RegisterID)
		if err != nil {
			return "", s.LogInfraError(ctx, "sales.pos.register_fetch", err)
		}
		reg, err := conv.ToStructResult[registerWarehouse](rawReg)
		if err != nil {
			return "", logging.LogInfraErrorAndReturn(
				ctx, "sales.stock.map_register_failed", "sales.service", "map_register", err,
			)
		}
		if reg.ID != "" && reg.WarehouseID != "" {
			return reg.WarehouseID, nil
		}
	}
	if p.CompanyID != "" {
		return defaultwarehouse.ID(ctx, p.CompanyID, s.inventoryLookup.ListWarehouses)
	}
	return "", nil
}

// registerWarehouse is the part of a POS register a sale reads.
type registerWarehouse struct {
	ID          string `json:"id"`
	WarehouseID string `json:"warehouse_id"`
}
