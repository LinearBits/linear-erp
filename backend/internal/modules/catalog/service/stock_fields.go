package service

import (
	"context"
	"fmt"
	"maps"
	"math"
	"strconv"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/catalogrow"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/itemcode"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// Fields fixed once the product (or variant) has stock movements: its stock
// was booked to the inventory account at cost_price (the weighted average cost
// that receipts maintain from then on), with or without serials and batches,
// and sales relieve it with COGS only while it is inventory-tracked. A
// variant's stock rows, movements and document lines name its product too: a
// variant moved to another product would leave its stock under the old one.
var (
	productStockBoundFields = []string{"inventory_account", "cost_price", "track_inventory", "track_serial_numbers", "track_batches", "unit_of_measure"}
	variantStockBoundFields = []string{"product_id", "cost_price", "track_serial_numbers", "track_batches"}
)

// A product's (or variant's) prices and cost are amounts of money: never
// negative.
var (
	productPriceFields = []string{"price", "min_price", "cost_price", "msrp"}
	variantPriceFields = []string{"price", "cost_price"}
)

// rejectNegativePrices refuses a save that sets one of fields below zero.
func rejectNegativePrices(data map[string]any, fields []string) error {
	for _, f := range fields {
		if v, ok := conv.AsFloat64(data[f]); ok && v < 0 {
			return apperr.Validation(f + " cannot be negative")
		}
	}
	return nil
}

// rejectInvalidMinAge refuses an age check for an age no buyer has (0: none set).
func rejectInvalidMinAge(data map[string]any) error {
	if v, ok := conv.AsFloat64(data["min_age"]); ok && (v < 0 || v > 99 || v != math.Trunc(v)) {
		return apperr.Validation("min_age must be a whole number of years up to 99")
	}
	return nil
}

// rejectInvalidTaxRate refuses a tax rate no sale could be charged at.
func rejectInvalidTaxRate(data map[string]any) error {
	if v, ok := conv.AsFloat64(data["tax_rate"]); ok && !(v >= 0 && v <= 100) {
		return apperr.Validation("the tax rate must be from 0 to 100 percent")
	}
	return nil
}

// productOnCreate fixes the inventory account a new product is carried in
// (the one chosen, else the default for its product type).
func productOnCreate(_ context.Context, data map[string]any) error {
	if err := rejectProductInventoryWrite(data); err != nil {
		return err
	}
	if err := rejectNegativePrices(data, productPriceFields); err != nil {
		return err
	}
	if err := rejectNegativePrices(data, reorderFields); err != nil {
		return err
	}
	if err := keepBundleUnstocked(nil, data); err != nil {
		return err
	}
	if err := guardPacks(data); err != nil {
		return err
	}
	if err := guardProductTracking(nil, data); err != nil {
		return err
	}
	if err := rejectInvalidMinAge(data); err != nil {
		return err
	}
	if err := rejectInvalidTaxRate(data); err != nil {
		return err
	}
	if err := itemcode.Tidy(data, nil); err != nil {
		return err
	}
	if _, ok := data["is_active"]; !ok {
		data["is_active"] = true
	}
	raw := strings.TrimSpace(conv.AsString(data["inventory_account"]))
	if raw == "" {
		data["inventory_account"] = plugincaps.DefaultInventoryAccount(conv.AsString(data["product_type"]))
		return nil
	}
	acct, ok := plugincaps.NormalizeInventoryAccount(raw)
	if !ok {
		return invalidInventoryAccount(raw)
	}
	data["inventory_account"] = acct
	return nil
}

// productOnUpdate guards a product patch (entity API, bulk update, rollback).
func (s *DefaultService) productOnUpdate(ctx context.Context, id string, data map[string]any) error {
	if err := rejectProductInventoryWrite(data); err != nil {
		return err
	}
	if err := rejectNegativePrices(data, productPriceFields); err != nil {
		return err
	}
	if err := rejectNegativePrices(data, reorderFields); err != nil {
		return err
	}
	if err := guardPacks(data); err != nil {
		return err
	}
	if err := rejectInvalidMinAge(data); err != nil {
		return err
	}
	if err := rejectInvalidTaxRate(data); err != nil {
		return err
	}
	if err := s.tidyItemCode(ctx, id, data); err != nil {
		return err
	}
	if raw, present := data["inventory_account"]; present {
		acct, ok := plugincaps.NormalizeInventoryAccount(conv.AsString(raw))
		if !ok {
			return invalidInventoryAccount(conv.AsString(raw))
		}
		data["inventory_account"] = acct
	}
	var stored map[string]any
	if touchesTracking(data) {
		var err error
		if stored, err = s.repo.Get(ctx, "Product", id); err != nil {
			return err
		}
		if err := keepBundleUnstocked(stored, data); err != nil {
			return err
		}
	}
	if err := s.guardStockFields(ctx, "Product", id, data, productStockBoundFields); err != nil {
		return err
	}
	if err := s.guardStockTrackingType(ctx, id, data); err != nil {
		return err
	}
	if stored != nil {
		if err := guardProductTracking(stored, data); err != nil {
			return err
		}
		if err := s.guardProductChildrenTracking(ctx, id, stored, data); err != nil {
			return err
		}
		if err := s.guardPartUse(ctx, id, stored, data); err != nil {
			return err
		}
	}
	if err := s.guardNegativeStock(ctx, data); err != nil {
		return err
	}
	if err := s.requireUniqueSKU(ctx, "Product", id, data); err != nil {
		return err
	}
	if err := s.requireUniqueBarcodes(ctx, "Product", id, conv.AsString(data["company_id"]), data); err != nil {
		return err
	}
	return s.recordPriceChange(ctx, id, data)
}

// tidyItemCode checks a new classification code against the list the product
// already names, and the other way round.
func (s *DefaultService) tidyItemCode(ctx context.Context, id string, data map[string]any) error {
	_, code := data[itemcode.FieldCode]
	_, list := data[itemcode.FieldList]
	var stored map[string]any
	if code != list {
		var err error
		if stored, err = s.repo.Get(ctx, "Product", id); err != nil {
			return err
		}
	}
	return itemcode.Tidy(data, stored)
}

func (s *DefaultService) variantOnUpdate(ctx context.Context, id string, data map[string]any) error {
	if err := rejectVariantInventoryWrite(data); err != nil {
		return err
	}
	if err := rejectNegativePrices(data, variantPriceFields); err != nil {
		return err
	}
	if err := rejectInvalidTaxRate(data); err != nil {
		return err
	}
	if err := rejectNegativePrices(data, reorderFields); err != nil {
		return err
	}
	if err := guardPacks(data); err != nil {
		return err
	}
	if err := s.guardStockFields(ctx, "ProductVariant", id, data, variantStockBoundFields); err != nil {
		return err
	}
	_, movingProduct := data["product_id"]
	if tracked(data) || movingProduct {
		stored, err := s.repo.Get(ctx, "ProductVariant", id)
		if err != nil {
			return err
		}
		if err := s.guardVariantTracking(ctx, stored, data); err != nil {
			return err
		}
		if turnedOn(stored, data, "track_serial_numbers") {
			if err := s.refuseSerialPart(ctx, "component_variant_id", id); err != nil {
				return err
			}
		}
	}
	if err := s.refuseVariantMoveOverProductStock(ctx, id, data); err != nil {
		return err
	}
	if err := s.guardNegativeStock(ctx, data); err != nil {
		return err
	}
	if err := s.requireUniqueSKU(ctx, "ProductVariant", id, data); err != nil {
		return err
	}
	if err := s.requireUniqueBarcodes(ctx, "ProductVariant", id, conv.AsString(data["company_id"]), data); err != nil {
		return err
	}
	return s.recordVariantPriceChange(ctx, id, data)
}

// guardStockFields refuses a change to a stock-bound field once the record
// has stock movements. A rollback restores the rest of an old snapshot: it
// drops stock-bound fields that are now fixed.
func (s *DefaultService) guardStockFields(
	ctx context.Context,
	entity, id string,
	data map[string]any,
	stockBoundFields []string,
) error {
	rollback, _ := data["is_rollback"].(bool)
	touched := false
	for _, f := range stockBoundFields {
		if _, ok := data[f]; ok {
			touched = true
			break
		}
	}
	if !touched {
		return nil
	}
	stored, err := s.repo.Get(ctx, entity, id)
	if err != nil {
		return err
	}
	changed := changedFields(stored, data, stockBoundFields)
	if len(changed) == 0 {
		return nil
	}
	productID, variantID := id, ""
	if entity == "ProductVariant" {
		productID, variantID = conv.AsString(stored["product_id"]), id
	}
	moved, err := s.hasStockMovements(ctx, conv.AsString(stored["tenant_id"]), conv.AsString(stored["company_id"]), productID, variantID)
	if err != nil {
		return fmt.Errorf("check stock movements: %w", err)
	}
	if !moved {
		return nil
	}
	if rollback {
		for _, f := range changed {
			delete(data, f)
		}
		return nil
	}
	return apperr.Validation(labelledFields(changed) + " cannot change once the product has stock movements")
}

// guardStockTrackingType refuses a product_type change that starts or stops
// stock tracking (service, digital and non-inventory items move no stock and
// post no cost of goods) once the product has stock movements: the stock on
// the books would no longer be relieved by its sales. A rollback drops it.
func (s *DefaultService) guardStockTrackingType(ctx context.Context, id string, data map[string]any) error {
	raw, ok := data["product_type"]
	if !ok {
		return nil
	}
	stored, err := s.repo.Get(ctx, "Product", id)
	if err != nil || stored == nil {
		return err
	}
	next := maps.Clone(stored)
	next["product_type"] = raw
	if catalogrow.ProductTracksStock(stored) == catalogrow.ProductTracksStock(next) {
		return nil
	}
	moved, err := s.hasStockMovements(ctx, conv.AsString(stored["tenant_id"]), conv.AsString(stored["company_id"]), id, "")
	if err != nil {
		return fmt.Errorf("check stock movements: %w", err)
	}
	if !moved {
		return nil
	}
	if rollback, _ := data["is_rollback"].(bool); rollback {
		delete(data, "product_type")
		return nil
	}
	return apperr.Validation("product_type cannot switch between stocked and unstocked once the product has stock movements")
}

// changedFields lists the fields the patch changes; a stored NULL equals a
// zero value.
func changedFields(stored, patch map[string]any, fields []string) []string {
	var out []string
	for _, f := range entitypolicy.ChangedFields(stored, patch, fields) {
		if stored[f] == nil && isZeroValue(patch[f]) {
			continue
		}
		out = append(out, f)
	}
	return out
}

func isZeroValue(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case bool:
		return !x
	case string:
		s := strings.TrimSpace(x)
		f, err := strconv.ParseFloat(s, 64)
		return s == "" || err == nil && f == 0
	}
	return conv.ToFloat64(v) == 0
}

func (s *DefaultService) hasStockMovements(ctx context.Context, tenantID, companyID, productID, variantID string) (bool, error) {
	if variantID == "" {
		return plugincaps.ProductHasStockMovements(ctx, s.repo, tenantID, companyID, productID)
	}
	filters := map[string]any{"product_id": productID, "product_variant_id": variantID, "__skip_total": true}
	if tenantID != "" {
		filters["tenant_id"] = tenantID
	}
	if companyID != "" {
		filters["company_id"] = companyID
	}
	rows, err := s.repo.ListData(ctx, "StockMovement", filters, 1, 0)
	if err != nil {
		return false, err
	}
	return len(rows) > 0, nil
}

// rejectProductInventoryWrite keeps a product catalog save off the stock
// ledger. A product is active through is_active. On-hand quantity lives on
// stock levels.
func rejectProductInventoryWrite(data map[string]any) error {
	if data == nil {
		return nil
	}
	if _, ok := data["status"]; ok {
		return apperr.Validation("a product has no status; use is_active")
	}
	if _, ok := data["stock_quantity"]; ok {
		return apperr.Validation("on-hand stock is recorded by inventory, not by a product save")
	}
	if _, ok := data["warehouse_stock"]; ok {
		return apperr.Validation("on-hand stock is recorded by inventory, not by a product save")
	}
	return nil
}

// rejectVariantInventoryWrite keeps a variant catalog save off the stock
// ledger. A variant is active through is_active. On-hand quantity lives on
// stock levels.
func rejectVariantInventoryWrite(data map[string]any) error {
	if data == nil {
		return nil
	}
	if _, ok := data["status"]; ok {
		return apperr.Validation("a variant has no status; use is_active")
	}
	if _, ok := data["stock_quantity"]; ok {
		return apperr.Validation("on-hand stock is recorded by inventory, not by a variant save")
	}
	if _, ok := data["warehouse_stock"]; ok {
		return apperr.Validation("on-hand stock is recorded by inventory, not by a variant save")
	}
	return nil
}

func defaultVariantActive(data map[string]any) {
	if data == nil {
		return
	}
	if _, ok := data["is_active"]; !ok {
		data["is_active"] = true
	}
}

func invalidInventoryAccount(v string) error {
	return apperr.Validation(fmt.Sprintf("inventory_account %q must be one of %s (1200), %s (1210) or %s (1220)",
		v, plugincaps.InventoryAccount, plugincaps.RawMaterialsInventoryAccount, plugincaps.FinishedGoodsInventoryAccount))
}
