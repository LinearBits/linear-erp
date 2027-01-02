package service

import (
	"context"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/defaultwarehouse"
	"github.com/LinearBits/linear-erp/internal/platform/docpricing"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Catalog list requests are capped at 1000 rows by the entity repository.
const catalogLookupBatchSize = 500

func sortedCatalogIDs(ids map[string]struct{}) []string {
	list := setKeys(ids)
	slices.Sort(list)
	return list
}

func listCatalogRecordsByIDs(
	ctx context.Context,
	tenantID, companyID string,
	ids map[string]struct{},
	list func(context.Context, map[string]any, int32, int32) ([]map[string]any, int64, error),
) ([]map[string]any, error) {
	idList := sortedCatalogIDs(ids)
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
) (map[string]*types.Product, map[string]docpricing.TaxSettings, map[string]string, error) {
	if len(ids) == 0 {
		return nil, nil, nil, nil
	}

	maps, err := listCatalogRecordsByIDs(ctx, TenantID, CompanyID, ids, s.catalogLookup.ListProductRecords)
	if err != nil {
		return nil, nil, nil, logging.LogAndReturn(ctx, "sales.batch_load.Product.failed", err)
	}
	cachePricingCatalogRows(ctx, "Product", maps)

	Items, err := conv.ToStructResult[[]types.Product](maps)
	if err != nil {
		return nil, nil, nil, err
	}

	out := make(map[string]*types.Product, len(Items))
	for i := range Items {
		out[Items[i].ID] = &Items[i]
	}
	profiles := make(map[string]docpricing.TaxSettings, len(maps))
	unsellable := make(map[string]string)
	for _, row := range maps {
		id := conv.AsString(row["id"])
		profiles[id], _ = docpricing.TaxSettingsFromRow(row)
		if why := catalogRowUnsellable(row); why != "" {
			unsellable[id] = why
		}
	}
	return out, profiles, unsellable, nil
}

// Why the till may not sell a catalog row (catalogRowUnsellable).
const (
	unsellableInactive   = "is inactive"
	unsellableArchived   = "is archived"
	unsellableNotForSale = "is not for sale"
	unsellableNotAtTill  = "is not sold at the till"
)

// catalogRowUnsellable says why checkout may not sell a product or variant
// row, or "" when it may. Only a column the row carries counts, so a row read
// without one sells: a stale or offline cart cannot sell what the catalog
// took off sale.
func catalogRowUnsellable(row map[string]any) string {
	if v, ok := row["is_active"].(bool); ok && !v {
		return unsellableInactive
	}
	if v, ok := row["archived"].(bool); ok && v {
		return unsellableArchived
	}
	if v, ok := row["is_sellable"].(bool); ok && !v {
		return unsellableNotForSale
	}
	if v, ok := row["available_in_pos"].(bool); ok && !v {
		return unsellableNotAtTill
	}
	return ""
}

func (s *DefaultService) loadVariantsByIDs(
	ctx context.Context,
	ids map[string]struct{},
) (map[string]*types.ProductVariant, map[string]docpricing.TaxSettings, map[string]string, error) {
	if len(ids) == 0 {
		return nil, nil, nil, nil
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, nil, nil, err
	}

	maps, err := listCatalogRecordsByIDs(ctx, resolved.TenantID, resolved.CompanyID, ids, s.catalogLookup.ListVariantRecords)
	if err != nil {
		return nil, nil, nil, logging.LogAndReturn(ctx, "sales.batch_load.ProductVariant.failed", err)
	}
	cachePricingCatalogRows(ctx, "ProductVariant", maps)

	Items, err := conv.ToStructResult[[]types.ProductVariant](maps)
	if err != nil {
		return nil, nil, nil, err
	}

	out := make(map[string]*types.ProductVariant, len(Items))
	for i := range Items {
		out[Items[i].ID] = &Items[i]
	}
	// A variant's own tax settings replace the product's.
	profiles := make(map[string]docpricing.TaxSettings)
	unsellable := make(map[string]string)
	for _, row := range maps {
		id := conv.AsString(row["id"])
		if settings, set := docpricing.TaxSettingsFromRow(row); set {
			profiles[id] = settings
		}
		if why := catalogRowUnsellable(row); why != "" {
			unsellable[id] = why
		}
	}
	return out, profiles, unsellable, nil
}

// productsWithVariants returns which of the products have variants: their
// stock is held per variant, so they sell only as a variant.
func (s *DefaultService) productsWithVariants(
	ctx context.Context,
	tenantID, companyID string,
	ids map[string]struct{},
) (map[string]struct{}, error) {
	filters := map[string]any{}
	if tenantID != "" {
		filters["tenant_id"] = tenantID
	}
	if companyID != "" {
		filters["company_id"] = companyID
	}
	out, err := productsMatchingVariants(ctx, s.catalogLookup, ids, filters)
	if err != nil {
		return nil, logging.LogAndReturn(ctx, "sales.batch_load.ProductVariant.by_product_failed", err)
	}
	return out, nil
}

func productsMatchingVariants(
	ctx context.Context,
	catalog plugincaps.CatalogLookupPort,
	ids map[string]struct{},
	filters map[string]any,
) (map[string]struct{}, error) {
	out := make(map[string]struct{})
	filters = pagination.SkipTotal(filters)
	filters["__fields"] = []string{"product_id"}
	const batch = pagination.InternalScanBatch
	for pending := range slices.Chunk(sortedCatalogIDs(ids), catalogLookupBatchSize) {
		for len(pending) > 0 {
			filters["product_id"] = map[string]any{"$in": pending}
			page, _, err := catalog.ListVariantRecords(ctx, filters, batch, 0)
			if err != nil {
				return nil, err
			}
			for _, row := range page {
				out[conv.AsString(row["product_id"])] = struct{}{}
			}
			if len(page) < batch {
				break
			}
			// Exclude matched products so one with many variants cannot fill every page.
			before := len(pending)
			pending = slices.DeleteFunc(pending, func(id string) bool {
				_, found := out[id]
				return found
			})
			if len(pending) == before {
				return nil, apperr.Internal("variant lookup returned no matching product IDs", nil)
			}
		}
	}
	return out, nil
}

// resolveSaleWarehouseID is the warehouse the sale's stock comes from: the
// register's, which a sale or line warehouse_id may not change (a till sells
// from its own shelf, and its stock counts must agree); with no register
// warehouse, the payload's, else the company's default warehouse (the oldest
// active one, the same the POS product list reads). It refuses a sale whose
// lines name another warehouse than the register's.
func (s *DefaultService) resolveSaleWarehouseID(ctx context.Context, p saleParams) (string, error) {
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
			if w := strings.TrimSpace(p.WarehouseID); w != "" && w != reg.WarehouseID {
				return "", registerWarehouseMismatch()
			}
			for _, item := range p.Items {
				if w := strings.TrimSpace(item.WarehouseID); w != "" && w != reg.WarehouseID {
					return "", registerWarehouseMismatch()
				}
			}
			return reg.WarehouseID, nil
		}
	}
	if p.WarehouseID != "" {
		return p.WarehouseID, nil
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

func registerWarehouseMismatch() error {
	return apperr.Validation("this register sells from its own warehouse: a sale or line warehouse_id may not name another").
		WithDetails(map[string]any{"reason": "register_warehouse_mismatch"})
}
