package service

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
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
	batchStatusActive     = "active"
	batchStatusDepleted   = "depleted"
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

// saleTracking are the product and variant rows of a sale's lines, by id.
type saleTracking map[string]map[string]any

// loadSaleTracking reads the rows saleLineTracking would read for each line.
func loadSaleTracking(ctx context.Context, repo plugincaps.CRUDPort, lines []types.ProcessSaleItem) (saleTracking, error) {
	rows := make(saleTracking, len(lines))
	var reads []plugincaps.EntityRead
	add := func(entity, id string) {
		if _, seen := rows[id]; !seen && id != "" {
			rows[id] = nil
			reads = append(reads, plugincaps.EntityRead{Entity: entity, ID: id})
		}
	}
	for _, line := range lines {
		add("Product", line.ProductID)
		add("ProductVariant", line.VariantID)
	}
	found, err := plugincaps.ReadEach(ctx, repo, reads)
	if err != nil {
		return nil, apperr.Wrap("load product tracking", err)
	}
	for i, read := range reads {
		rows[read.ID] = found[i].Row()
	}
	return rows, nil
}

func (rows saleTracking) of(line types.ProcessSaleItem) (lineTracking, error) {
	if rows[line.ProductID] == nil {
		return lineTracking{}, apperr.Wrap("load product tracking", apperr.NotFound("Product", line.ProductID))
	}
	if line.VariantID != "" && rows[line.VariantID] == nil {
		return lineTracking{}, apperr.Wrap("load variant tracking", apperr.NotFound("ProductVariant", line.VariantID))
	}
	return newLineTracking(rows[line.ProductID], rows[line.VariantID]), nil
}

// checkLineSerials returns the line's distinct, trimmed serials; a serial-tracked
// line needs a whole quantity and exactly that many serials.
func checkLineSerials(productID string, qty float64, serials []string) ([]string, error) {
	whole := math.Round(qty)
	if math.Abs(qty-whole) > serialBatchEpsilon || whole < 1 {
		return nil, apperr.Validation(fmt.Sprintf("product %s is serial-tracked: its quantity must be a whole number", productID))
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
			"product %s is serial-tracked: %d serial number(s) are required, %d were given", productID, int(whole), len(out),
		))
	}
	return out, nil
}

// checkLineBatches merges the line's batch picks by batch number; a
// batch-tracked line's picks must be positive and add up to its quantity.
func checkLineBatches(productID string, qty float64, picks []types.SaleBatchPick) ([]types.SaleBatchPick, error) {
	var out []types.SaleBatchPick
	index := make(map[string]int, len(picks))
	sum := 0.0
	for _, p := range picks {
		bn := strings.TrimSpace(p.BatchNumber)
		if bn == "" {
			return nil, apperr.Validation(fmt.Sprintf("product %s: every batch needs a batch_number", productID))
		}
		if !(p.Quantity > 0) || math.IsInf(p.Quantity, 0) {
			return nil, apperr.Validation(fmt.Sprintf("product %s: batch %s needs a positive quantity", productID, bn))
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
			"product %s is batch-tracked: batch quantities must add up to %v (got %v)", productID, qty, sum,
		))
	}
	return out, nil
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

type batchKey struct {
	productID, batchNumber string
}

// allocateSaleSerialsAndBatches marks the serials a sale sells as sold to it
// and takes the batch quantities it names, on rows locked in the sale
// transaction.
func (s *DefaultService) allocateSaleSerialsAndBatches(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	p saleParams,
	defaultWarehouse string,
) error {
	serials := make(map[string]saleSerialLine)
	var serialOrder []string
	takes := make(map[batchKey]float64)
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
			lineSerials, err := checkLineSerials(item.ProductID, item.Quantity, item.SerialNumbers)
			if err != nil {
				return err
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
			picks, err := checkLineBatches(item.ProductID, item.Quantity, item.Batches)
			if err != nil {
				return err
			}
			for _, pick := range picks {
				takes[batchKey{productID: item.ProductID, batchNumber: pick.BatchNumber}] += pick.Quantity
			}
		default:
			if err := refuseUntrackedPicks(item.ProductID, item.SerialNumbers, item.Batches); err != nil {
				return err
			}
		}
	}
	if err := s.sellSerials(ctx, repo, p, serials, serialOrder); err != nil {
		return err
	}
	for k := range takes {
		takes[k] = -takes[k]
	}
	return adjustBatchQuantities(ctx, repo, p.TenantID, p.CompanyID, takes, p.Now)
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

// adjustBatchQuantities applies each delta (negative takes units) to its
// batch row, locked FOR UPDATE. A take needs an active, unexpired batch with
// enough quantity and depletes it at zero; a give-back reactivates a depleted
// batch.
func adjustBatchQuantities(ctx context.Context, repo plugincaps.CRUDPort, tenantID, companyID string, deltas map[batchKey]float64, now time.Time) error {
	if len(deltas) == 0 {
		return nil
	}
	if now.IsZero() {
		now = time.Now()
	}
	keys := make([]batchKey, 0, len(deltas))
	productSet := map[string]struct{}{}
	numberSet := map[string]struct{}{}
	for k := range deltas {
		keys = append(keys, k)
		productSet[k.productID] = struct{}{}
		numberSet[k.batchNumber] = struct{}{}
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].productID != keys[j].productID {
			return keys[i].productID < keys[j].productID
		}
		return keys[i].batchNumber < keys[j].batchNumber
	})
	products := sortedKeys(productSet)
	numbers := sortedKeys(numberSet)
	rows, _, err := repo.ListForUpdate(ctx, "Batch", map[string]any{
		"tenant_id":    tenantID,
		"company_id":   companyID,
		"product_id":   map[string]any{"$in": products},
		"batch_number": map[string]any{"$in": numbers},
	}, int32(len(products)*len(numbers)+1), 0)
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "sales.batch.lock_failed", "sales.service", "lock_batches", err)
	}
	byKey := make(map[batchKey][]map[string]any, len(rows))
	for _, row := range rows {
		k := batchKey{productID: crud.Stringify(row["product_id"]), batchNumber: strings.TrimSpace(crud.Stringify(row["batch_number"]))}
		byKey[k] = append(byKey[k], row)
	}
	for _, k := range keys {
		delta := deltas[k]
		matches := byKey[k]
		switch len(matches) {
		case 0:
			return apperr.Validation(fmt.Sprintf("batch %s of product %s is not registered", k.batchNumber, k.productID))
		case 1:
		default:
			return apperr.Conflict(fmt.Sprintf("batch %s of product %s is registered more than once", k.batchNumber, k.productID))
		}
		row := matches[0]
		status := strings.ToLower(strings.TrimSpace(crud.Stringify(row["status"])))
		qty := conv.ToFloat64(row["quantity"])
		update := map[string]any{"updated_at": now}
		if delta < 0 {
			if status != batchStatusActive {
				return apperr.Validation(fmt.Sprintf("batch %s is not active (status %s)", k.batchNumber, status))
			}
			// expiry_date is a calendar day: the batch is expired from that
			// day on the company's calendar (not from its UTC midnight).
			if exp := conv.ToTime(row["expiry_date"]); !exp.IsZero() {
				y, m, d := exp.UTC().Date()
				if !time.Date(y, m, d, 0, 0, 0, 0, time.UTC).After(companyday.Today(ctx, repo, companyID, now)) {
					return apperr.Validation(fmt.Sprintf("batch %s expired on %s", k.batchNumber, exp.UTC().Format("2006-01-02")))
				}
			}
			if qty+delta < -serialBatchEpsilon {
				return apperr.Validation(fmt.Sprintf("batch %s has only %v unit(s) left, %v requested", k.batchNumber, qty, -delta))
			}
		}
		next := qty + delta
		if next < serialBatchEpsilon {
			next = 0
		}
		update["quantity"] = next
		switch {
		case delta < 0 && next == 0:
			update["status"] = batchStatusDepleted
		case delta > 0 && status == batchStatusDepleted:
			update["status"] = batchStatusActive
		}
		if _, err := repo.Update(ctx, "Batch", crud.Stringify(row["id"]), update); err != nil {
			return logging.LogInfraErrorAndReturn(ctx, "sales.batch.update_failed", "sales.service", "adjust_batches", err)
		}
	}
	return nil
}

func sortedKeys(set map[string]struct{}) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// soldLinePicks is the serial/batch record of one line of a sale's items JSON.
type soldLinePicks struct {
	ProductID        string                `json:"product_id"`
	VariantID        string                `json:"variant_id"`
	ProductVariantID string                `json:"product_variant_id"`
	SerialNumbers    []string              `json:"serial_numbers"`
	Batches          []types.SaleBatchPick `json:"batches"`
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

// restoreVoidSerialsAndBatches reverses what the voided sale took: its serials
// go back to available and its batch quantities back onto their batches. A
// sale with returns cannot be voided, so the sale's picks are all still out.
func (s *DefaultService) restoreVoidSerialsAndBatches(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	existing map[string]any,
	tenantID, companyID, saleID string,
	now time.Time,
) error {
	var serials []string
	gives := make(map[batchKey]float64)
	for _, line := range recordedLinePicks(existing["items"]) {
		for _, sn := range line.SerialNumbers {
			if sn = strings.TrimSpace(sn); sn != "" {
				serials = append(serials, sn)
			}
		}
		for _, b := range line.Batches {
			if bn := strings.TrimSpace(b.BatchNumber); bn != "" && b.Quantity > 0 {
				gives[batchKey{productID: strings.TrimSpace(line.ProductID), batchNumber: bn}] += b.Quantity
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
	return adjustBatchQuantities(ctx, repo, tenantID, companyID, gives, now)
}
