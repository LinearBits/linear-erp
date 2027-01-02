package service

import (
	"context"
	"fmt"
	"maps"
	"math"
	"net/url"
	"sort"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/catalog/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const maxProductImportRows = 1000

// ImportProducts bulk-creates or upserts catalog products from CSV/XLSX/API
// rows, auto-creating missing categories and optionally seeding initial stock
// per warehouse/location. DryRun validates every row and returns the exact
// disposition without modifying any data.
func (s *DefaultService) ImportProducts(
	ctx context.Context,
	req types.ImportProductsRequest,
) (*types.ProductImportResult, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ImportProducts")
	defer span.End()
	ctx = rulehooks.WithVia(ctx, rulehooks.ViaImport)

	if len(req.Products) == 0 {
		return nil, apperr.Validation("products must contain at least one row")
	}
	if len(req.Products) > maxProductImportRows {
		return nil, apperr.Validation(fmt.Sprintf("at most %d products can be imported at once", maxProductImportRows))
	}

	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = "upsert"
	}
	if mode != "upsert" && mode != "create_only" {
		return nil, apperr.Validation("mode must be upsert or create_only")
	}

	resolved, err := tenant.ResolveScope(ctx, "", strings.TrimSpace(req.CompanyID))
	if err != nil {
		return nil, err
	}
	if resolved.CompanyID == "" {
		return nil, apperr.Validation("company_id is required to import products")
	}
	if err := s.requireCompanyAccess(ctx, resolved.CompanyID); err != nil {
		return nil, err
	}
	if err := s.authz.CheckPermission(ctx, "product", plugincaps.ActionCreate); err != nil {
		return nil, err
	}

	skuIdx, err := s.loadCompanyProductSKUIndex(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	existingBySKU, storedNames := skuIdx.bySKU, skuIdx.namesByID
	categoryByName, err := s.loadCompanyCategoryIndex(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, err
	}

	suppliers, err := s.loadSupplierIndex(ctx, resolved.TenantID, resolved.CompanyID, req.Products)
	if err != nil {
		return nil, err
	}

	customFields, err := s.importCustomFields(ctx)
	if err != nil {
		return nil, err
	}

	needsStock := strings.TrimSpace(req.DefaultWarehouseID) != ""
	for _, item := range req.Products {
		if (item.InitialStock != nil && *item.InitialStock > 0) || len(item.StockByLocation) > 0 ||
			strings.TrimSpace(item.WarehouseID) != "" || strings.TrimSpace(item.WarehouseName) != "" {
			needsStock = true
			break
		}
	}
	warehouseByID, warehouseByName := map[string]string{}, map[string]string{}
	if needsStock {
		warehouseByID, warehouseByName, err = s.loadCompanyWarehouseIndex(ctx, resolved.TenantID, resolved.CompanyID)
		if err != nil {
			return nil, err
		}
	}

	defaultWh := resolveWarehouseRef(strings.TrimSpace(req.DefaultWarehouseID), warehouseByID, warehouseByName)
	if strings.TrimSpace(req.DefaultWarehouseID) != "" && defaultWh == "" {
		return nil, apperr.Validation("default_warehouse_id was not found in this company")
	}
	if defaultWh == "" && len(warehouseByID) == 1 {
		// A shop with one location has one place its stock can go.
		for id := range warehouseByID {
			defaultWh = resolveWarehouseRef(id, warehouseByID, warehouseByName)
		}
	}

	result := &types.ProductImportResult{
		DryRun: req.DryRun,
		Total:  len(req.Products),
		Rows:   make([]types.ProductImportRowOutcome, 0, len(req.Products)),
	}
	seenSKUs := make(map[string]int, len(req.Products))
	seenBarcodes := make(map[string]int, len(req.Products))
	seenNames := map[string]int{}            // a preview saves nothing a later row could clash with
	plannedCategories := map[string]string{} // lower -> display name
	createdCategories := []string{}
	canEditChecked := false

	for idx, raw := range req.Products {
		rowNum := idx + 1
		outcome := types.ProductImportRowOutcome{
			Row:  rowNum,
			SKU:  strings.TrimSpace(raw.SKU),
			Name: strings.TrimSpace(raw.Name),
		}

		if errMsg := validateProductImportItem(raw); errMsg != "" {
			outcome.Action = "error"
			outcome.Error = errMsg
			result.Failed++
			result.Rows = append(result.Rows, outcome)
			continue
		}

		skuKey := strings.ToLower(outcome.SKU)
		if skuKey != "" {
			if firstRow, dup := seenSKUs[skuKey]; dup {
				outcome.Action = "error"
				outcome.Error = fmt.Sprintf("duplicate SKU %q in upload (already on row %d)", outcome.SKU, firstRow)
				result.Failed++
				result.Rows = append(result.Rows, outcome)
				continue
			}
			if skuIdx.archivedSKUs[skuKey] {
				outcome.Action = "error"
				outcome.Error = fmt.Sprintf("SKU %q belongs to an archived product; restore it first", outcome.SKU)
				result.Failed++
				result.Rows = append(result.Rows, outcome)
				continue
			}
			seenSKUs[skuKey] = rowNum
		}

		existingID := ""
		if skuKey != "" {
			existingID = existingBySKU[skuKey]
		}
		if existingID != "" && mode == "create_only" {
			outcome.Action = "skip"
			outcome.ProductID = existingID
			result.Skipped++
			result.Rows = append(result.Rows, outcome)
			continue
		}
		if errMsg := checkImportBuying(&raw, suppliers, skuIdx.storedByID[existingID]); errMsg != "" {
			outcome.Action = "error"
			outcome.Error = errMsg
			result.Failed++
			result.Rows = append(result.Rows, outcome)
			continue
		}
		if existingID != "" && !canEditChecked {
			if err := s.authz.CheckPermission(ctx, "product", plugincaps.ActionEdit); err != nil {
				outcome.Action = "error"
				outcome.Error = "you do not have permission to update existing products"
				result.Failed++
				result.Rows = append(result.Rows, outcome)
				continue
			}
			canEditChecked = true
		}

		errMsg := s.checkImportFields(ctx, raw, existingID == "", storedNames[existingID])
		if errMsg == "" {
			errMsg = s.checkImportCustomFields(ctx, &raw, customFields, existingID == "")
		}
		if errMsg != "" {
			outcome.Action = "error"
			outcome.Error = errMsg
			result.Failed++
			result.Rows = append(result.Rows, outcome)
			continue
		}

		stockPlan, stockErr := planImportStock(raw, defaultWh, warehouseByID, warehouseByName)
		if stockErr != "" {
			outcome.Action = "error"
			outcome.Error = stockErr
			result.Failed++
			result.Rows = append(result.Rows, outcome)
			continue
		}

		categoryID := strings.TrimSpace(raw.CategoryID)
		categoryName := strings.TrimSpace(raw.CategoryName)
		newCategoryNeeded := false
		if categoryID == "" && categoryName != "" {
			catKey := strings.ToLower(categoryName)
			if existingCatID, ok := categoryByName[catKey]; ok {
				categoryID = existingCatID
			} else if req.DryRun {
				if _, seen := plannedCategories[catKey]; !seen {
					plannedCategories[catKey] = categoryName
					createdCategories = append(createdCategories, categoryName)
				}
				outcome.CategoryCreated = categoryName
			} else {
				newCategoryNeeded = true
			}
		}

		payloadItem := raw
		if existingID != "" {
			var kept []string
			if raw.CostPrice != nil {
				moved, err := s.hasStockMovements(ctx, resolved.TenantID, resolved.CompanyID, existingID, "")
				if err != nil {
					return nil, fmt.Errorf("check stock history before import: %w", err)
				}
				if moved {
					payloadItem.CostPrice = nil
					kept = append(kept, "cost")
				}
			}
			planned := len(stockPlan)
			stockPlan, err = s.unopenedStockLines(ctx, resolved, existingID, stockPlan)
			if err != nil {
				return nil, err
			}
			if len(stockPlan) < planned {
				kept = append(kept, "stock")
			}
			if len(kept) > 0 {
				outcome.Note = "Not changed: " + strings.Join(kept, " and ") + ". This product already has stock history; receive goods or use a stock count."
			}
		}

		if req.DryRun {
			nameKey := strings.ToLower(outcome.Name)
			dryErr := s.rejectDuplicateFields(ctx, "Product", existingID,
				map[string]any{"company_id": resolved.CompanyID, "name": outcome.Name}, productUniqueFields)
			if dryErr != nil && !apperr.IsClientStatus(dryErr) {
				return nil, dryErr
			}
			if firstRow, dup := seenNames[nameKey]; dryErr == nil && dup {
				dryErr = apperr.Conflict(fmt.Sprintf("a product with this name is already on row %d", firstRow))
			}
			if dryErr == nil && outcome.SKU != "" {
				dryErr = s.requireUniqueSKU(ctx, "Product", existingID, map[string]any{"company_id": resolved.CompanyID, "sku": outcome.SKU})
				if dryErr != nil && !apperr.IsClientStatus(dryErr) {
					return nil, dryErr
				}
			}
			if dryErr == nil {
				if bc := strings.TrimSpace(raw.Barcode); bc != "" {
					if firstRow, dup := seenBarcodes[bc]; dup {
						dryErr = apperr.Conflict(fmt.Sprintf("barcode %s is already on row %d", bc, firstRow))
					} else {
						dryErr = s.requireUniqueBarcodes(ctx, "Product", existingID, resolved.CompanyID, map[string]any{"barcode": bc})
						if dryErr != nil && !apperr.IsClientStatus(dryErr) {
							return nil, dryErr
						}
					}
				}
			}
			if dryErr != nil {
				outcome.Action = "error"
				outcome.Error = apperr.ClientMessage(dryErr)
				result.Failed++
				result.Rows = append(result.Rows, outcome)
				continue
			}
			seenNames[nameKey] = rowNum
			if bc := strings.TrimSpace(raw.Barcode); bc != "" {
				seenBarcodes[bc] = rowNum
			}
			if existingID != "" {
				outcome.Action = "update"
				outcome.ProductID = existingID
				result.Updated++
			} else {
				outcome.Action = "create"
				result.Created++
			}
			for _, st := range stockPlan {
				outcome.StockSeeded += st.qty
				result.StockLinesPosted++
			}
			result.Rows = append(result.Rows, outcome)
			continue
		}

		var productID string
		var catErrMsg string
		txErr := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
			catID := categoryID
			if newCategoryNeeded {
				createdCat, catErr := s.categories.Create(txCtx, map[string]any{
					"company_id": resolved.CompanyID,
					"name":       categoryName,
					"is_active":  true,
				})
				if catErr != nil {
					catErrMsg = fmt.Sprintf("could not create category %q: %s", categoryName, apperr.ClientMessage(catErr))
					return catErr
				}
				catID = conv.AsString(createdCat["id"])
			}
			payload := buildProductImportPayload(payloadItem, resolved.CompanyID, catID, existingID == "")
			if existingID != "" {
				if _, err := s.products.Update(txCtx, existingID, payload); err != nil {
					return err
				}
				productID = existingID
			} else {
				created, err := s.products.Create(txCtx, payload)
				if err != nil {
					return err
				}
				productID = conv.AsString(created["id"])
			}
			categoryID = catID
			return nil
		})
		if txErr != nil {
			outcome.Action = "error"
			if catErrMsg != "" {
				outcome.Error = catErrMsg
			} else {
				outcome.Error = apperr.ClientMessage(txErr)
			}
			result.Failed++
			result.Rows = append(result.Rows, outcome)
			continue
		}
		if newCategoryNeeded && categoryID != "" {
			categoryByName[strings.ToLower(categoryName)] = categoryID
			createdCategories = append(createdCategories, categoryName)
			outcome.CategoryCreated = categoryName
		}
		if existingID != "" {
			outcome.Action = "update"
			outcome.ProductID = productID
		} else {
			if skuKey != "" && productID != "" {
				existingBySKU[skuKey] = productID
			}
			outcome.Action = "create"
			outcome.ProductID = productID
		}

		var postStockErr error
		if productID != "" {
			var posted int
			posted, postStockErr = s.postImportedOpeningStock(ctx, resolved, productID, raw.CostPrice, stockPlan, &outcome)
			result.StockLinesPosted += posted
		}
		if postStockErr != nil {
			outcome.Action = "error"
			result.Failed++
			outcome.Error = fmt.Sprintf("product saved, but opening stock failed: %s", apperr.ClientMessage(postStockErr))
		} else if existingID != "" {
			result.Updated++
		} else {
			result.Created++
		}

		result.Rows = append(result.Rows, outcome)
	}

	if len(createdCategories) > 0 {
		result.CategoriesCreated = createdCategories
	}
	return result, nil
}

// unopenedStockLines keeps the lines of a product's plan whose warehouse has
// no stock movement, and no adjustment waiting for approval, yet. Importing the same file again must not add its
// opening stock a second time.
func (s *DefaultService) unopenedStockLines(ctx context.Context, scope tenant.ResolvedScope, productID string, plan []plannedStockLine) ([]plannedStockLine, error) {
	out := make([]plannedStockLine, 0, len(plan))
	for _, line := range plan {
		filter := func(extra map[string]any) map[string]any {
			f := map[string]any{
				"tenant_id": scope.TenantID, "company_id": scope.CompanyID,
				"product_id": productID, "warehouse_id": line.warehouseID,
				"__fields": []string{"id"},
			}
			maps.Copy(f, extra)
			return f
		}
		known, err := s.repo.ListData(ctx, "StockMovement", filter(nil), 1, 0)
		if err == nil && len(known) == 0 {
			known, err = s.repo.ListData(ctx, "StockAdjustment", filter(map[string]any{"status": "pending_approval"}), 1, 0)
		}
		if err != nil {
			return nil, fmt.Errorf("check stock history before import: %w", err)
		}
		if len(known) == 0 {
			out = append(out, line)
		}
	}
	return out, nil
}

// postImportedOpeningStock posts a row's opening stock, one adjustment per
// warehouse, and returns how many were posted before any error.
func (s *DefaultService) postImportedOpeningStock(
	ctx context.Context, scope tenant.ResolvedScope, productID string, unitCost *float64,
	plan []plannedStockLine, outcome *types.ProductImportRowOutcome,
) (int, error) {
	posted := 0
	for _, line := range plan {
		res, err := s.openingStock.PostOpeningStock(ctx, plugincaps.OpeningStockRequest{
			TenantID: scope.TenantID, CompanyID: scope.CompanyID,
			ProductID: productID, WarehouseID: line.warehouseID,
			Quantity: line.qty, UnitCost: unitCost, Reason: "Product import",
		})
		if err != nil {
			return posted, err
		}
		if res.PendingApproval {
			outcome.Note = "Opening stock is waiting for approval."
			continue
		}
		outcome.StockSeeded += line.qty
		posted++
	}
	return posted, nil
}

type plannedStockLine struct {
	warehouseID string
	qty         float64
}

func validateProductImportItem(item types.ProductImportItem) string {
	if strings.TrimSpace(item.Name) == "" {
		return "name is required"
	}
	if item.Price != nil && (math.IsNaN(*item.Price) || math.IsInf(*item.Price, 0) || *item.Price < 0) {
		return "price must be a non-negative number"
	}
	if item.CostPrice != nil && (math.IsNaN(*item.CostPrice) || math.IsInf(*item.CostPrice, 0) || *item.CostPrice < 0) {
		return "cost_price must be a non-negative number"
	}
	if item.ReorderLevel != nil && (math.IsNaN(*item.ReorderLevel) || math.IsInf(*item.ReorderLevel, 0) || *item.ReorderLevel < 0) {
		return "reorder_level must be a non-negative number"
	}
	if item.InitialStock != nil && (math.IsNaN(*item.InitialStock) || math.IsInf(*item.InitialStock, 0) || *item.InitialStock < 0) {
		return "initial_stock must be a non-negative number"
	}
	if item.TaxRate != nil && !(*item.TaxRate >= 0 && *item.TaxRate <= 100) {
		return "tax_rate must be from 0 to 100"
	}
	if rawURL := strings.TrimSpace(item.ImageURL); rawURL != "" && !strings.HasPrefix(rawURL, "/") {
		parsed, err := url.Parse(rawURL)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return "image_url must be an http, https, or relative / URL"
		}
	}
	return ""
}

func planImportStock(
	item types.ProductImportItem,
	defaultWarehouseID string,
	warehouseByID map[string]string,
	warehouseByName map[string]string,
) ([]plannedStockLine, string) {
	track := true
	if item.TrackInventory != nil {
		track = *item.TrackInventory
	}
	if stocklessProductTypes[strings.ToLower(strings.TrimSpace(item.ProductType))] {
		track = false
	}

	byWh := map[string]float64{}
	if len(item.StockByLocation) > 0 {
		for locKey, qty := range item.StockByLocation {
			if math.IsNaN(qty) || math.IsInf(qty, 0) || qty < 0 {
				return nil, fmt.Sprintf("stock for location %q must be a non-negative number", locKey)
			}
			if qty == 0 {
				continue
			}
			if !track {
				continue
			}
			whID := resolveWarehouseRef(strings.TrimSpace(locKey), warehouseByID, warehouseByName)
			if whID == "" {
				return nil, fmt.Sprintf("location %q was not found", locKey)
			}
			byWh[whID] += qty
		}
	}

	if item.InitialStock != nil && *item.InitialStock > 0 && track {
		ref := strings.TrimSpace(item.WarehouseID)
		if ref == "" {
			ref = strings.TrimSpace(item.WarehouseName)
		}
		whID := defaultWarehouseID
		if ref != "" {
			whID = resolveWarehouseRef(ref, warehouseByID, warehouseByName)
			if whID == "" {
				return nil, fmt.Sprintf("warehouse %q was not found", ref)
			}
		}
		if whID == "" {
			return nil, "warehouse_id or default_warehouse_id is required when initial_stock is set"
		}
		byWh[whID] += *item.InitialStock
	}

	if len(byWh) == 0 {
		return nil, ""
	}
	keys := make([]string, 0, len(byWh))
	for k := range byWh {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	lines := make([]plannedStockLine, 0, len(keys))
	for _, k := range keys {
		lines = append(lines, plannedStockLine{warehouseID: k, qty: byWh[k]})
	}
	return lines, ""
}

// Lookup index helpers for product import live in service_product_import_index.go.
