package service

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// trackedReturnLines drops lines whose product keeps no stock (services,
// untracked and gift-card products): nothing goes back on a shelf for them.
func (s *DefaultService) trackedReturnLines(ctx context.Context, lines []returnCostLine) ([]returnCostLine, error) {
	if len(lines) == 0 {
		return nil, nil
	}
	ids := make([]any, 0, len(lines))
	seen := map[string]bool{}
	for _, line := range lines {
		if line.ProductID == "" || seen[line.ProductID] {
			continue
		}
		seen[line.ProductID] = true
		ids = append(ids, line.ProductID)
	}
	// Archived products too: the goods were sold before the product was
	// archived, and a return still puts them back on its books.
	byID := make(map[string]map[string]any, len(ids))
	for part := range slices.Chunk(ids, pagination.InternalScanBatch) {
		rows, _, err := s.catalogLookup.ListProductRecords(ctx, map[string]any{
			"id": map[string]any{"$in": part}, "include_archived": true, "__skip_total": true,
		}, int32(len(part)), 0)
		if err != nil {
			return nil, apperr.Wrap("load returned products", err)
		}
		for _, product := range rows {
			byID[crud.Stringify(product["id"])] = product
		}
	}
	out := lines[:0]
	for _, line := range lines {
		if line.ProductID == "" {
			continue
		}
		product := byID[line.ProductID]
		if product == nil {
			return nil, apperr.Validation("product " + line.ProductID + " was not found")
		}
		if !conv.ToBool(product["track_inventory"]) {
			continue
		}
		switch strings.NewReplacer("-", "_", " ", "_").Replace(strings.ToLower(strings.TrimSpace(crud.Stringify(product["product_type"])))) {
		case "service", "non_inventory", "digital", "gift_card", "giftcard", "gift_certificate", plugincaps.ProductTypeBundle:
			continue
		}
		out = append(out, line)
	}
	return out, nil
}

// restockReturnLines puts resellable lines back into the sale's warehouse with
// the canonical return_restock movement, at the cost they left stock at. madeAt
// is when a return without a connection was made, zero for any other.
func (s *DefaultService) restockReturnLines(ctx context.Context, tenantID, companyID, returnID, returnNumber, warehouseID string, lines []returnCostLine, madeAt time.Time) error {
	if len(lines) == 0 {
		return nil
	}
	items := make([]plugincaps.StockItem, 0, len(lines))
	for _, line := range lines {
		into := line.WarehouseID
		if into == "" {
			into = warehouseID
		}
		if into == "" {
			return apperr.Validation("the sale has no warehouse to restock the returned items into; mark them as not restocked")
		}
		items = append(items, plugincaps.StockItem{
			ProductID:       line.ProductID,
			VariantID:       line.VariantID,
			WarehouseID:     into,
			Delta:           line.Quantity,
			MovementType:    "return_restock",
			ReferenceID:     returnID,
			ReferenceNumber: returnNumber,
			UnitCost:        line.UnitCost,
			// The cost the sale recorded, zero included, is what comes back.
			UnitCostProvided: line.CostKnown,
			SerialNumbers:    line.SerialNumbers,
			Batches:          line.Batches,
		})
	}
	_, err := s.inventoryWrite.AtomicStockUpdate(ctx, plugincaps.StockUpdateRequest{
		TenantID:   tenantID,
		CompanyID:  companyID,
		Items:      items,
		HappenedAt: madeAt,
	})
	return err
}

// saleLineWarehouses is the warehouse each sale line's goods left from, by
// product and variant: the line's own warehouse, else the one its stock
// movement took the goods from (the void puts goods back the same way). A
// line that names neither goes back to the sale's warehouse.
func saleLineWarehouses(saleRow map[string]any, movements []map[string]any) map[string]string {
	out := map[string]string{}
	for _, raw := range conv.ExtractItems(saleRow["items"]) {
		if m, ok := raw.(map[string]any); ok {
			key := saleStockLineKey(crud.Stringify(m["product_id"]), crud.Stringify(m["variant_id"]))
			if w := strings.TrimSpace(crud.Stringify(m["warehouse_id"])); w != "" && out[key] == "" {
				out[key] = w
			}
		}
	}
	for _, m := range movements {
		key := saleStockLineKey(crud.Stringify(m["product_id"]), crud.Stringify(m["product_variant_id"]))
		if w := strings.TrimSpace(crud.Stringify(m["warehouse_id"])); w != "" && out[key] == "" {
			out[key] = w
		}
	}
	return out
}

// returnWarehouse is where returned stock goes when its own sale line names
// none: the sale's warehouse (its row), else the register's (where a line
// without a warehouse is sold from), else one its stock movements or lines
// took goods from.
func (s *DefaultService) returnWarehouse(ctx context.Context, saleRow map[string]any, registerID string) (string, error) {
	if w := strings.TrimSpace(crud.Stringify(saleRow["warehouse_id"])); w != "" {
		return w, nil
	}
	if raw := asObject(saleRow["raw_payload"]); raw != nil {
		if w := strings.TrimSpace(crud.Stringify(raw["warehouse_id"])); w != "" {
			return w, nil
		}
	}
	for _, id := range []string{crud.Stringify(saleRow["register_id"]), registerID} {
		if strings.TrimSpace(id) == "" || s.posLookup == nil {
			continue
		}
		reg, err := s.posLookup.GetRegister(ctx, id)
		if err != nil && !apperr.IsClientStatus(err) {
			return "", err
		}
		if err == nil && reg != nil {
			if w := strings.TrimSpace(crud.Stringify(reg["warehouse_id"])); w != "" {
				return w, nil
			}
		}
	}
	// The warehouse the sale's stock movements took the goods from.
	movements, _, err := s.Repo().List(ctx, "StockMovement", saleStockMovementFilters(
		crud.Stringify(saleRow["tenant_id"]), crud.Stringify(saleRow["company_id"]), crud.Stringify(saleRow["id"]),
	), 20, 0)
	if err != nil {
		return "", err
	}
	for _, m := range movements {
		if w := strings.TrimSpace(crud.Stringify(m["warehouse_id"])); w != "" {
			return w, nil
		}
	}
	for _, raw := range conv.ExtractItems(saleRow["items"]) {
		if m, ok := raw.(map[string]any); ok {
			if w := strings.TrimSpace(crud.Stringify(m["warehouse_id"])); w != "" {
				return w, nil
			}
		}
	}
	return "", nil
}

// buildReturnLines is the Return's items JSON (priced by the validation) and
// the lines to put back in stock: each into the warehouse its sale line left
// from (lineWarehouses), else warehouseID. A bundle goes back as the parts it
// was sold as.
func buildReturnLines(
	reqItems []ProcessReturnItem,
	validated []plugincaps.ValidatedReturnItem,
	saleRow map[string]any,
	priorReturns []map[string]any,
	lineWarehouses map[string]string,
	warehouseID string,
) ([]any, []returnCostLine) {
	bundles := newBundleReturns(saleRow, priorReturns)
	names := map[string]string{}
	for _, raw := range conv.ExtractItems(saleRow["items"]) {
		if m, ok := raw.(map[string]any); ok {
			names[crud.Stringify(m["product_id"])] = crud.Stringify(conv.FirstNonNil(m["product_name"], m["name"], m["item_name"]))
		}
	}
	items := make([]any, 0, len(validated))
	var restock []returnCostLine
	for _, v := range validated {
		var in ProcessReturnItem
		if v.RequestIndex >= 0 && v.RequestIndex < len(reqItems) {
			in = reqItems[v.RequestIndex]
		}
		name := strings.TrimSpace(in.ProductName)
		if name == "" {
			name = names[v.ProductID]
		}
		into := lineWarehouses[saleStockLineKey(v.ProductID, v.VariantID)]
		if into == "" {
			into = warehouseID
		}
		resellable := in.restock()
		restockStatus := "restocked"
		if !resellable {
			restockStatus = "not_restocked"
		}
		line := map[string]any{
			"product_id":            v.ProductID,
			"product_name":          name,
			"quantity_returned":     v.Quantity,
			"refund_price_per_unit": v.UnitPrice,
			"line_refund":           v.LineRefund,
			"restocking_fee":        v.RestockingFee,
			"subtotal":              v.Subtotal,
			"tax":                   v.Tax,
			"net_refund":            v.NetRefund,
			"reason":                in.Reason,
			"reason_notes":          in.ReasonNotes,
			"condition":             in.Condition,
			"restock_status":        restockStatus,
			"warehouse_id":          into,
		}
		if v.VariantID != "" {
			line["variant_id"] = v.VariantID
		}
		if len(v.SaleLines) > 0 {
			takes := make([]any, 0, len(v.SaleLines))
			for _, t := range v.SaleLines {
				takes = append(takes, map[string]any{"index": t.Index, "quantity": t.Quantity})
			}
			line["sale_lines"] = takes
		}
		if len(in.SerialNumbers) > 0 {
			line["serial_numbers"] = in.SerialNumbers
		}
		if len(in.Batches) > 0 {
			line["batches"] = in.Batches
		}
		parts := bundles.take(v.ProductID, v.VariantID, v.Quantity)
		if len(parts) > 0 {
			line["components"] = parts
		}
		items = append(items, line)
		if resellable && len(parts) > 0 {
			restock = append(restock, restockLines(parts, v.Quantity, into)...)
		} else if resellable {
			restock = append(restock, returnCostLine{
				ProductID: v.ProductID, VariantID: v.VariantID, Quantity: v.Quantity, SerialNumbers: in.SerialNumbers,
				Batches: stockBatches(in.Batches), WarehouseID: into,
			})
		}
	}
	return items, mergeRestock(restock)
}
