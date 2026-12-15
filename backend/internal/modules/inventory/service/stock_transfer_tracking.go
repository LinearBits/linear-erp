package service

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// recordStockTransferReceipt stores each line's received quantity: the one
// given for the line (0..shipped), else the shipped quantity.
func (s *DefaultService) recordStockTransferReceipt(ctx context.Context, lines []stockTransferLine, received []types.StockTransferReceiptLine) error {
	given := make(map[string]types.StockTransferReceiptLine, len(received))
	for _, r := range received {
		if r.ItemID == "" {
			return apperr.Validation("each received line needs its item_id")
		}
		if _, duplicate := given[r.ItemID]; duplicate {
			return apperr.Validation("line " + r.ItemID + " is given more than once")
		}
		given[r.ItemID] = r
	}
	known := make(map[string]bool, len(lines))
	for _, line := range lines {
		known[line.id] = true
	}
	for itemID := range given {
		if !known[itemID] {
			return apperr.Validation("line " + itemID + " is not on this stock transfer")
		}
	}
	for i := range lines {
		line := &lines[i]
		r, ok := given[line.id]
		qty := r.ReceivedQuantity
		if !ok {
			qty = line.shipped
		}
		if !plugincaps.StockQuantityFitsScale(qty) {
			return apperr.Validation("received quantity of line " + line.id + " must fit the supported range with at most four decimal places")
		}
		qty = money.Round(qty, money.MaxDecimals)
		if qty < 0 || qty > line.shipped {
			return apperr.Validation(fmt.Sprintf("received quantity of line %s must be between 0 and the %v shipped", line.id, line.shipped))
		}
		line.received = qty
		serials, err := receivedSerials(*line, r.SerialNumbers)
		if err != nil {
			return err
		}
		line.receivedSerials = serials
		if _, err := s.Repo().Update(ctx, "StockTransferItem", line.id, map[string]any{
			"received_quantity": qty,
			"updated_at":        time.Now(),
		}); err != nil {
			return fmt.Errorf("record received quantity: %w", err)
		}
	}
	return nil
}

// receivedSerials works out which shipped serials of a line arrived: all of
// them on a full receipt, else the ones named (one per received unit).
func receivedSerials(line stockTransferLine, named []string) ([]string, error) {
	if len(line.serials) == 0 {
		if len(named) > 0 {
			return nil, apperr.Validation("line " + line.id + " is not serial-tracked; remove the serial numbers")
		}
		return nil, nil
	}
	named, err := cleanSerials(named)
	if err != nil {
		return nil, err
	}
	if len(named) == 0 && line.received == line.shipped {
		return line.serials, nil
	}
	if float64(len(named)) != line.received {
		return nil, apperr.Validation(fmt.Sprintf("line %s is serial-tracked: name the %v serial number(s) that arrived (got %d)", line.id, line.received, len(named)))
	}
	shipped := make(map[string]bool, len(line.serials))
	for _, sn := range line.serials {
		shipped[sn] = true
	}
	for _, sn := range named {
		if !shipped[sn] {
			return nil, apperr.Validation("serial number " + sn + " was not shipped on line " + line.id)
		}
	}
	return named, nil
}

// receiveStockTransferLines puts the received quantities into the destination
// and writes off the shortfall, both at the cost the stock was shipped at.
func (s *DefaultService) receiveStockTransferLines(
	ctx context.Context,
	resolved tenant.ResolvedScope,
	transfer map[string]any,
	to string,
	lines []stockTransferLine,
) error {
	id := conv.AsString(transfer["id"])
	shipment, err := s.transferShippedMovements(ctx, id)
	if err != nil {
		return err
	}
	if err := validateTransferShipment(id, conv.AsString(transfer["from_warehouse_id"]), lines, shipment); err != nil {
		return err
	}
	var received, lost []types.StockUpdateItem
	for _, line := range lines {
		shipped := shipment[stockLineKey(line.productID, line.variantID)]
		if line.received > 0 {
			received = append(received, types.StockUpdateItem{ProductID: line.productID, VariantID: line.variantID, QuantityChange: line.received, UnitCost: shipped.unitCost, UnitCostProvided: shipped.hasCost, SerialNumbers: line.receivedSerials})
		}
		if short := money.Round(line.shipped-line.received, money.MaxDecimals); short > 0 {
			lost = append(lost, types.StockUpdateItem{ProductID: line.productID, VariantID: line.variantID, WarehouseID: to, QuantityChange: -short, UnitCost: shipped.unitCost})
		}
	}
	if err := s.moveStockTransferLeg(ctx, resolved, transfer, stockTransferReferenceType, to, "transfer_in", 1, received); err != nil {
		return err
	}
	if err := s.receiveTrackedLines(ctx, resolved, to, lines); err != nil {
		return err
	}
	if len(lost) == 0 {
		return nil
	}
	// The shortfall left the source on shipment and never arrived: its value
	// (at the shipped cost, else the current average) leaves inventory now.
	for i := range lost {
		if shipment[stockLineKey(lost[i].ProductID, lost[i].VariantID)].hasCost {
			continue
		}
		if lost[i].UnitCost, err = s.averageUnitCost(ctx, lost[i].ProductID, lost[i].VariantID); err != nil {
			return err
		}
	}
	number := conv.AsString(transfer["transfer_number"])
	if number == "" {
		number = id
	}
	return s.postStockAdjustmentJournal(ctx, resolved, "stock-transfer-loss:"+id, "stock_transfer", id,
		inventoryAdjustmentAccount, "Stock transfer "+number+" lost in transit", lost, nil)
}

type transferShipment struct {
	quantity    float64
	unitCost    float64
	hasCost     bool
	warehouseID string
}

func validateTransferShipment(transferID, from string, lines []stockTransferLine, shipped map[types.StockKey]transferShipment) error {
	expected := make(map[types.StockKey]float64, len(lines))
	for _, line := range lines {
		expected[stockLineKey(line.productID, line.variantID)] += line.shipped
	}
	if len(expected) != len(shipped) {
		return apperr.Conflict("stock transfer " + transferID + " shipment does not match its lines")
	}
	for key, quantity := range expected {
		movement, ok := shipped[key]
		if !ok || movement.warehouseID != from || math.Round(movement.quantity*10000) != math.Round(-quantity*10000) {
			return apperr.Conflict("stock transfer " + transferID + " shipment does not match its lines")
		}
	}
	return nil
}

// transferShippedMovements reads the outbound stock ledger for receipt and cancellation.
func (s *DefaultService) transferShippedMovements(ctx context.Context, transferID string) (map[types.StockKey]transferShipment, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	out := map[types.StockKey]transferShipment{}
	pageSize := int32(pagination.InternalScanBatch)
	for offset := int32(0); ; offset += pageSize {
		rows, err := s.Repo().ListData(ctx, "StockMovement", map[string]any{
			"tenant_id":      resolved.TenantID,
			"company_id":     resolved.CompanyID,
			"reference_type": stockTransferReferenceType,
			"reference_id":   transferID,
			"movement_type":  "transfer_out",
		}, pageSize, offset)
		if err != nil {
			return nil, fmt.Errorf("list transfer movements: %w", err)
		}
		for _, row := range rows {
			productID := conv.AsString(row["product_id"])
			if productID == "" {
				return nil, fmt.Errorf("transfer %s has a movement without a product", transferID)
			}
			variant := conv.AsString(row["product_variant_id"])
			if variant == "" {
				variant = conv.AsString(row["variant_id"])
			}
			key := stockLineKey(productID, variant)
			if _, seen := out[key]; seen {
				return nil, fmt.Errorf("transfer %s has duplicate shipped movements for %s", transferID, stockKeyIDs(key))
			}
			quantity, ok := conv.AsFloat64(row["quantity"])
			if !ok || math.IsNaN(quantity) || math.IsInf(quantity, 0) || quantity >= 0 {
				return nil, fmt.Errorf("transfer %s has a movement with an invalid quantity", transferID)
			}
			movement := transferShipment{quantity: quantity, warehouseID: conv.AsString(row["warehouse_id"])}
			if row["unit_cost"] == nil {
				out[key] = movement
				continue
			}
			cost, ok := conv.AsFloat64(row["unit_cost"])
			if !ok || math.IsNaN(cost) || math.IsInf(cost, 0) || cost < 0 {
				return nil, fmt.Errorf("transfer %s has a movement with an invalid unit cost", transferID)
			}
			movement.unitCost = cost
			movement.hasCost = true
			out[key] = movement
		}
		if int32(len(rows)) < pageSize {
			return out, nil
		}
	}
}

// trackedLine re-reads the line's tracking and checks it still names what it
// moves (the draft's lines are editable until the transfer ships).
func (s *DefaultService) trackedLine(ctx context.Context, line stockTransferLine, warehouseID string) (productTracking, trackedMove, error) {
	m := trackedMove{productID: line.productID, variantID: line.variantID, warehouseID: warehouseID,
		delta: -line.shipped, serials: line.serials}
	if line.batchID != "" {
		batch, err := s.Repo().Get(ctx, "Batch", line.batchID)
		if err != nil {
			return productTracking{}, m, fmt.Errorf("load batch of transfer line %s: %w", line.id, err)
		}
		m.batchNumber = conv.AsString(batch["batch_number"])
	}
	t, err := s.checkTrackedSelection(ctx, &m)
	return t, m, err
}

type transferBatchKey struct {
	productID   string
	batchNumber string
}

func cumulativeTransferBatchDemand(wanted map[transferBatchKey]float64, t productTracking, m *trackedMove) error {
	if !t.batch {
		return nil
	}
	key := transferBatchKey{productID: m.productID, batchNumber: m.batchNumber}
	total := wanted[key] + math.Abs(m.delta)
	if math.IsNaN(total) || math.IsInf(total, 0) {
		return apperr.Validation("combined batch quantity is too large")
	}
	wanted[key] = total
	m.delta = -total
	return nil
}

// shipTrackedLines puts the shipped serials in transit and checks each batch
// still holds its line's quantity.
func (s *DefaultService) shipTrackedLines(ctx context.Context, resolved tenant.ResolvedScope, from string, lines []stockTransferLine) error {
	now := time.Now()
	batchWanted := map[transferBatchKey]float64{}
	for _, line := range lines {
		t, m, err := s.trackedLine(ctx, line, from)
		if err != nil {
			return err
		}
		if err := cumulativeTransferBatchDemand(batchWanted, t, &m); err != nil {
			return err
		}
		if t.serial {
			if err := s.takeSerials(ctx, resolved, m, serialInTransit, now); err != nil {
				return err
			}
		}
		if t.batch {
			if _, err := s.checkTrackedAvailable(ctx, resolved, productTracking{batch: true}, m); err != nil {
				return err
			}
		}
	}
	return nil
}

// returnTrackedLines makes the serials of a cancelled in-transit transfer
// available in the source again. Batches are per company, so they are
// unchanged.
func (s *DefaultService) returnTrackedLines(ctx context.Context, resolved tenant.ResolvedScope, from string, lines []stockTransferLine) error {
	now := time.Now()
	for _, line := range lines {
		if len(line.serials) == 0 {
			continue
		}
		if err := s.moveInTransitSerials(ctx, resolved, line.productID, line.serials, serialAvailable, from, now); err != nil {
			return err
		}
	}
	return nil
}

// receiveTrackedLines settles the serials of a received transfer (the arrived
// ones become available in the destination, the rest are written off) and
// takes the lost units out of their batch.
func (s *DefaultService) receiveTrackedLines(ctx context.Context, resolved tenant.ResolvedScope, to string, lines []stockTransferLine) error {
	now := time.Now()
	for _, line := range lines {
		if len(line.serials) > 0 {
			arrived := map[string]bool{}
			for _, sn := range line.receivedSerials {
				arrived[sn] = true
			}
			var lost []string
			for _, sn := range line.serials {
				if !arrived[sn] {
					lost = append(lost, sn)
				}
			}
			if err := s.moveInTransitSerials(ctx, resolved, line.productID, line.receivedSerials, serialAvailable, to, now); err != nil {
				return err
			}
			if err := s.moveInTransitSerials(ctx, resolved, line.productID, lost, serialWrittenOff, to, now); err != nil {
				return err
			}
		}
		if short := line.shipped - line.received; line.batchID != "" && short > 0 {
			_, m, err := s.trackedLine(ctx, line, to)
			if err != nil {
				return err
			}
			m.delta = -short
			if err := s.moveBatch(ctx, resolved, m, now); err != nil {
				return err
			}
		}
	}
	return nil
}
