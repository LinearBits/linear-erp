package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

const (
	serialStatusAvailable = "available"
	serialStatusSold      = "sold"
	serialStatusReturned  = "returned"
	serialBatchEpsilon    = 1e-6
)

// lineTracking is how a sale line's units are identified: by serial number or
// by batch. A serial-tracked item is never also handled as batch-tracked.
type lineTracking struct {
	serial bool
	batch  bool
}

// saleLineTracking reads track_serial_numbers / track_batches of the product
// and, for a variant line, of the variant (either one tracking is enough).
func (s *DefaultService) saleLineTracking(ctx context.Context, cache map[string]lineTracking, productID, variantID string) (lineTracking, error) {
	key := saleStockLineKey(productID, variantID)
	if t, ok := cache[key]; ok {
		return t, nil
	}
	product, err := s.catalogLookup.GetProductRecord(ctx, productID)
	if err != nil {
		return lineTracking{}, apperr.Wrap("load product tracking", err)
	}
	var variant map[string]any
	if variantID != "" {
		if variant, err = s.catalogLookup.GetVariantRecord(ctx, variantID); err != nil {
			return lineTracking{}, apperr.Wrap("load variant tracking", err)
		}
	}
	t := newLineTracking(product, variant)
	cache[key] = t
	return t, nil
}

// newLineTracking is a line's tracking from its product and variant rows.
func newLineTracking(product, variant map[string]any) lineTracking {
	serial := conv.ToBool(product["track_serial_numbers"]) || conv.ToBool(variant["track_serial_numbers"])
	batch := conv.ToBool(product["track_batches"]) || conv.ToBool(variant["track_batches"])
	return lineTracking{serial: serial, batch: batch && !serial}
}

// saleTracking are the product and variant rows of a sale's lines.
type saleTracking map[plugincaps.EntityRef]map[string]any

func saleLineRefs(line types.ProcessSaleItem) (product, variant plugincaps.EntityRef) {
	return plugincaps.EntityRef{Entity: "Product", ID: line.ProductID}, plugincaps.EntityRef{Entity: "ProductVariant", ID: line.VariantID}
}

// loadSaleTracking reads the rows saleLineTracking would read for each line.
func loadSaleTracking(ctx context.Context, repo plugincaps.CRUDPort, lines []types.ProcessSaleItem) (saleTracking, error) {
	refs := make([]plugincaps.EntityRef, 0, 2*len(lines))
	for _, line := range lines {
		product, variant := saleLineRefs(line)
		refs = append(refs, product, variant)
	}
	rows, err := plugincaps.GetEach(ctx, repo, refs)
	if err != nil {
		return nil, apperr.Wrap("load product tracking", err)
	}
	return rows, nil
}

func (rows saleTracking) of(line types.ProcessSaleItem) (lineTracking, error) {
	product, variant := saleLineRefs(line)
	if rows[product] == nil {
		return lineTracking{}, apperr.Wrap("load product tracking", apperr.NotFound("Product", line.ProductID))
	}
	if line.VariantID != "" && rows[variant] == nil {
		return lineTracking{}, apperr.Wrap("load variant tracking", apperr.NotFound("ProductVariant", line.VariantID))
	}
	return newLineTracking(rows[product], rows[variant]), nil
}

// checkLineSerials returns the line's distinct, trimmed serials; a serial-tracked
// line needs a whole quantity and exactly that many serials.
func checkLineSerials(product string, qty float64, serials []string) ([]string, error) {
	whole := math.Round(qty)
	if math.Abs(qty-whole) > serialBatchEpsilon || whole < 1 {
		return nil, apperr.Validation(fmt.Sprintf("%s is sold by serial number: its quantity must be a whole number", product))
	}
	out := make([]string, 0, len(serials))
	seen := make(map[string]struct{}, len(serials))
	for _, raw := range serials {
		sn := strings.TrimSpace(raw)
		if sn == "" {
			continue
		}
		if _, dup := seen[sn]; dup {
			return nil, apperr.Validation(fmt.Sprintf("serial number %s is listed twice", sn))
		}
		seen[sn] = struct{}{}
		out = append(out, sn)
	}
	if len(out) != int(whole) {
		return nil, apperr.Validation(fmt.Sprintf(
			"%s is sold by serial number: %d serial number(s) are required, %d were given", product, int(whole), len(out),
		))
	}
	return out, nil
}

// checkLineBatches merges the line's batch picks by batch number; a
// batch-tracked line's picks must be positive and add up to its quantity.
func checkLineBatches(product string, qty float64, picks []types.SaleBatchPick) ([]types.SaleBatchPick, error) {
	var out []types.SaleBatchPick
	index := make(map[string]int, len(picks))
	sum := 0.0
	for _, p := range picks {
		bn := strings.TrimSpace(p.BatchNumber)
		if bn == "" {
			return nil, apperr.Validation(fmt.Sprintf("%s: every batch needs a batch_number", product))
		}
		if !(p.Quantity > 0) || math.IsInf(p.Quantity, 0) {
			return nil, apperr.Validation(fmt.Sprintf("%s: batch %s needs a positive quantity", product, bn))
		}
		sum += p.Quantity
		if i, ok := index[bn]; ok {
			out[i].Quantity += p.Quantity
			continue
		}
		index[bn] = len(out)
		out = append(out, types.SaleBatchPick{BatchNumber: bn, Quantity: p.Quantity})
	}
	if len(out) == 0 || math.Abs(sum-qty) > serialBatchEpsilon {
		return nil, apperr.Validation(fmt.Sprintf(
			"%s is sold by batch: batch quantities must add up to %v (got %v)", product, qty, sum,
		))
	}
	return out, nil
}

// trackingNeeded marks the refusal of a line that named none of its units, so
// a till that did not know the product is tracked can ask for them.
func trackingNeeded(err error, productID, tracks string, none bool) error {
	var appErr *apperr.AppError
	if none && errors.As(err, &appErr) {
		return appErr.WithDetails(map[string]any{"reason": "tracking_required", "product_ids": []string{productID}, "tracks": tracks})
	}
	return err
}

func refuseUntrackedPicks(productID string, serials []string, batches []types.SaleBatchPick) error {
	if len(serials) > 0 || len(batches) > 0 {
		return apperr.Validation(fmt.Sprintf("product %s does not track serial numbers or batches", productID))
	}
	return nil
}

type saleSerialLine struct {
	productID, variantID, warehouseID string
}

// stockBatches are the picks as the sale's stock lines carry them; inventory
// takes them out of their batches with the stock.
func stockBatches(picks []types.SaleBatchPick) []plugincaps.StockBatch {
	var out []plugincaps.StockBatch
	for _, pick := range picks {
		out = append(out, plugincaps.StockBatch{BatchNumber: pick.BatchNumber, Quantity: pick.Quantity})
	}
	return out
}

// allocateSaleSerialsAndBatches checks what each tracked line names and marks
// the serials a sale sells as sold to it, on rows locked in the sale
// transaction.
func (s *DefaultService) allocateSaleSerialsAndBatches(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	p saleParams,
	defaultWarehouse string,
) error {
	serials := make(map[string]saleSerialLine)
	var serialOrder []string
	var lines []types.ProcessSaleItem
	for _, item := range p.Items {
		if item.IsGiftCard || item.ProductID == "" || item.Quantity <= 0 {
			continue
		}
		if _, known := p.ProductByID[item.ProductID]; !known {
			continue // processSaleItems reports the unknown product
		}
		lines = append(lines, item)
	}
	tracking, err := loadSaleTracking(ctx, repo, lines)
	if err != nil {
		return err
	}
	for _, item := range lines {
		tr, err := tracking.of(item)
		if err != nil {
			return err
		}
		switch {
		case tr.serial:
			if len(item.Batches) > 0 {
				return apperr.Validation(fmt.Sprintf("product %s is serial-tracked: send serial_numbers, not batches", item.ProductID))
			}
			lineSerials, err := checkLineSerials(p.ProductByID[item.ProductID].Name, item.Quantity, item.SerialNumbers)
			if err != nil {
				return trackingNeeded(err, item.ProductID, "serial", len(item.SerialNumbers) == 0)
			}
			wid := strings.TrimSpace(item.WarehouseID)
			if wid == "" {
				wid = defaultWarehouse
			}
			for _, sn := range lineSerials {
				if _, dup := serials[sn]; dup {
					return apperr.Validation(fmt.Sprintf("serial number %s is on more than one sale line", sn))
				}
				serials[sn] = saleSerialLine{productID: item.ProductID, variantID: item.VariantID, warehouseID: wid}
				serialOrder = append(serialOrder, sn)
			}
		case tr.batch:
			if len(item.SerialNumbers) > 0 {
				return apperr.Validation(fmt.Sprintf("product %s is batch-tracked: send batches, not serial_numbers", item.ProductID))
			}
			if _, err := checkLineBatches(p.ProductByID[item.ProductID].Name, item.Quantity, item.Batches); err != nil {
				return trackingNeeded(err, item.ProductID, "batch", len(item.Batches) == 0)
			}
		default:
			if err := refuseUntrackedPicks(item.ProductID, item.SerialNumbers, item.Batches); err != nil {
				return err
			}
		}
	}
	return s.sellSerials(ctx, repo, p, serials, serialOrder)
}

func (s *DefaultService) sellSerials(ctx context.Context, repo plugincaps.CRUDPort, p saleParams, lines map[string]saleSerialLine, order []string) error {
	if len(order) == 0 {
		return nil
	}
	rows, err := lockSerialRows(ctx, repo, p.TenantID, p.CompanyID, order)
	if err != nil {
		return err
	}
	now := p.Now
	if now.IsZero() {
		now = time.Now()
	}
	for _, sn := range order {
		line := lines[sn]
		row := rows[sn]
		if row == nil {
			return apperr.Validation(fmt.Sprintf("serial number %s is not registered", sn))
		}
		if crud.Stringify(row["product_id"]) != line.productID {
			return apperr.Validation(fmt.Sprintf("serial number %s belongs to another product", sn))
		}
		if v := crud.Stringify(row["product_variant_id"]); v != "" && v != line.variantID {
			return apperr.Validation(fmt.Sprintf("serial number %s belongs to another variant", sn))
		}
		status := serialStatus(row)
		if status != serialStatusAvailable {
			return apperr.Validation(fmt.Sprintf("serial number %s is not available (status %s)", sn, status))
		}
		if wh := crud.Stringify(row["warehouse_id"]); wh != "" && line.warehouseID != "" && wh != line.warehouseID {
			return apperr.Validation(fmt.Sprintf("serial number %s is stocked in another warehouse", sn))
		}
		if _, err := repo.Update(ctx, "SerialNumber", crud.Stringify(row["id"]), map[string]any{
			"status":     serialStatusSold,
			"sale_id":    p.SaleID,
			"updated_at": now,
		}); err != nil {
			return logging.LogInfraErrorAndReturn(ctx, "sales.serial.sell_failed", "sales.service", "sell_serials", err)
		}
	}
	return nil
}

func serialStatus(row map[string]any) string {
	return strings.ToLower(strings.TrimSpace(crud.Stringify(row["status"])))
}

// lockSerialRows locks the company's serial_numbers rows for the given serials
// (unique per tenant+company) and maps them by serial.
func lockSerialRows(ctx context.Context, repo plugincaps.CRUDPort, tenantID, companyID string, serials []string) (map[string]map[string]any, error) {
	sorted := append([]string(nil), serials...)
	sort.Strings(sorted)
	rows, _, err := repo.ListForUpdate(ctx, "SerialNumber", map[string]any{
		"tenant_id":  tenantID,
		"company_id": companyID,
		"serial":     map[string]any{"$in": sorted},
	}, int32(len(sorted)), 0)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "sales.serial.lock_failed", "sales.service", "lock_serials", err)
	}
	out := make(map[string]map[string]any, len(rows))
	for _, row := range rows {
		out[strings.TrimSpace(crud.Stringify(row["serial"]))] = row
	}
	return out, nil
}

// soldLinePicks is the serial/batch record of one line of a sale's items JSON.
type soldLinePicks struct {
	ProductID        string                `json:"product_id"`
	VariantID        string                `json:"variant_id"`
	ProductVariantID string                `json:"product_variant_id"`
	WarehouseID      string                `json:"warehouse_id"`
	SerialNumbers    []string              `json:"serial_numbers"`
	Batches          []types.SaleBatchPick `json:"batches"`
	// SaleLines are the sale lines a return line took its units from.
	SaleLines []plugincaps.ReturnSaleLineTake `json:"sale_lines"`
}

func (l soldLinePicks) key() string {
	v := strings.TrimSpace(l.VariantID)
	if v == "" {
		v = strings.TrimSpace(l.ProductVariantID)
	}
	return saleStockLineKey(strings.TrimSpace(l.ProductID), v)
}

// recordedLinePicks parses the serial/batch picks of a sale's or return's
// items JSON.
func recordedLinePicks(items any) []soldLinePicks {
	var out []soldLinePicks
	for _, raw := range conv.ExtractItems(items) {
		var line soldLinePicks
		if err := conv.ToStruct(raw, &line); err != nil {
			logging.InfraEvent(
				logging.RootContext("sales.service", "recorded_line_picks"),
				slog.LevelWarn,
				"sales.serials.line_pick_decode_failed",
				logging.ErrorAttr(err),
			)
			continue
		}
		out = append(out, line)
	}
	return out
}

// restoreVoidSerials makes the voided sale's serials available again. A sale
// with returns cannot be voided, so the sale's serials are all still out.
func (s *DefaultService) restoreVoidSerials(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	existing map[string]any,
	tenantID, companyID, saleID string,
	now time.Time,
) error {
	var serials []string
	for _, line := range recordedLinePicks(existing["items"]) {
		for _, sn := range line.SerialNumbers {
			if sn = strings.TrimSpace(sn); sn != "" {
				serials = append(serials, sn)
			}
		}
	}
	if len(serials) > 0 {
		rows, err := lockSerialRows(ctx, repo, tenantID, companyID, serials)
		if err != nil {
			return err
		}
		for _, sn := range serials {
			row := rows[sn]
			if row == nil || serialStatus(row) != serialStatusSold || crud.Stringify(row["sale_id"]) != saleID {
				// The void puts the sale's whole quantity and cost back. A
				// serial that has moved on since (written off, sold again,
				// removed) cannot come back with it: skipping it left one
				// more on hand than there are serials to sell.
				logging.DomainEvent(ctx, "sales.void.serial_not_sold_to_sale", slog.String("sale_id", saleID), slog.String("serial", sn))
				return apperr.Conflict(fmt.Sprintf(
					"serial %s is no longer recorded as sold on this sale, so the sale cannot be voided; process a return for the items that came back", sn,
				)).WithDetails(map[string]any{"reason": "serial_not_sold_to_sale", "serial": sn})
			}
			if _, err := repo.Update(ctx, "SerialNumber", crud.Stringify(row["id"]), map[string]any{
				"status":     serialStatusAvailable,
				"sale_id":    nil,
				"updated_at": now,
			}); err != nil {
				return logging.LogInfraErrorAndReturn(ctx, "sales.void.serial_restore_failed", "sales.service", "void_restore", err)
			}
		}
	}
	return nil
}

// voidedBatches says which batches each of the sale's stock movements took,
// so its reversal puts them back: a line's batches belong to the movement out
// of the line's own warehouse, and those of a line that names none to
// whichever movement of the product is not filled yet.
func voidedBatches(items any, movements []map[string]any) map[string][]plugincaps.StockBatch {
	type pick struct {
		warehouse, number string
		left              float64
	}
	picks := map[string][]*pick{}
	for _, line := range append(recordedLinePicks(items), recordedPartPicks(items)...) {
		for _, b := range line.Batches {
			if bn := strings.TrimSpace(b.BatchNumber); bn != "" && b.Quantity > 0 {
				picks[line.key()] = append(picks[line.key()], &pick{strings.TrimSpace(line.WarehouseID), bn, b.Quantity})
			}
		}
	}
	out := map[string][]plugincaps.StockBatch{}
	for _, own := range []bool{true, false} {
		for _, m := range movements {
			id := crud.Stringify(m["id"])
			need := -conv.ToFloat64(m["quantity"])
			for _, b := range out[id] {
				need -= b.Quantity
			}
			for _, p := range picks[saleStockLineKey(crud.Stringify(m["product_id"]), crud.Stringify(m["product_variant_id"]))] {
				take := math.Min(need, p.left)
				if take <= serialBatchEpsilon || (own && p.warehouse != crud.Stringify(m["warehouse_id"])) || (!own && p.warehouse != "") {
					continue
				}
				out[id] = append(out[id], plugincaps.StockBatch{BatchNumber: p.number, Quantity: take})
				need, p.left = need-take, p.left-take
			}
		}
	}
	return out
}
