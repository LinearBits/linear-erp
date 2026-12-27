package service

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// CreateStockTransfer records a draft transfer and its lines in one
// transaction, after checking the source warehouse has the stock available.
// With ReceiveNow the transfer is shipped and received in the same
// transaction (a quick transfer).
func (s *DefaultService) CreateStockTransfer(ctx context.Context, req types.CreateStockTransferRequest) (*types.StockTransferActionResponse, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	from, to := strings.TrimSpace(req.FromWarehouseID), strings.TrimSpace(req.ToWarehouseID)
	switch {
	case from == "" || to == "":
		return nil, apperr.Validation("from_warehouse_id and to_warehouse_id are required")
	case from == to:
		return nil, apperr.Validation("stock transfer source and destination warehouses must differ")
	case len(req.Items) == 0:
		return nil, apperr.Validation("add at least one line to the transfer")
	}
	wanted := map[types.StockKey]float64{}
	var order []types.StockKey
	for i, line := range req.Items {
		if line.ProductID == "" || math.IsNaN(line.Quantity) || math.IsInf(line.Quantity, 0) || line.Quantity <= 0 ||
			!plugincaps.StockQuantityFitsScale(line.Quantity) {
			return nil, apperr.Validation(fmt.Sprintf("line %d needs a product and a positive quantity with at most 4 decimals", i+1))
		}
		key := types.StockKey{ProductID: line.ProductID, VariantID: line.VariantID, WarehouseID: from}
		if _, seen := wanted[key]; !seen {
			order = append(order, key)
		}
		// Each quantity has at most 4 decimals, so the sum does too: rounding it
		// keeps 0.1 + 0.2 from asking for more than the 0.3 on hand.
		wanted[key] = money.Round(wanted[key]+line.Quantity, 4)
		if math.IsInf(wanted[key], 0) {
			return nil, apperr.Validation(fmt.Sprintf("line %d makes the combined transfer quantity too large", i+1))
		}
	}
	id, err := clientDocumentID(req.ID)
	if err != nil {
		return nil, err
	}
	if status, found, err := s.recordedStatus(ctx, resolved, "StockTransfer", id); err != nil {
		return nil, err
	} else if found {
		return &types.StockTransferActionResponse{TransferID: id, Status: status}, nil
	}
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		for _, w := range []string{from, to} {
			if err := s.assertWarehouseOwnership(txCtx, resolved.TenantID, resolved.CompanyID, w); err != nil {
				return err
			}
		}
		number, err := s.docNumber(txCtx, resolved.TenantID, resolved.CompanyID, "stock_transfer", "TR")
		if err != nil {
			return err
		}
		// A tracked line names its serials (available in the source) or batch.
		batchIDs := make([]string, len(req.Items))
		batchWanted := map[transferBatchKey]float64{}
		var serials []string
		for _, line := range req.Items {
			for _, sn := range line.SerialNumbers {
				serials = append(serials, strings.TrimSpace(sn))
			}
		}
		if _, err := s.lockSerials(txCtx, resolved, serials); err != nil {
			return err
		}
		for i := range req.Items {
			line := &req.Items[i]
			m := trackedMove{productID: line.ProductID, variantID: line.VariantID, warehouseID: from,
				delta: -line.Quantity, serials: line.SerialNumbers, batchNumber: line.BatchNumber}
			t, err := s.checkTrackedSelection(txCtx, &m)
			if err != nil {
				return err
			}
			line.SerialNumbers = m.serials
			if err := cumulativeTransferBatchDemand(batchWanted, t, &m); err != nil {
				return err
			}
			if batchIDs[i], err = s.checkTrackedAvailable(txCtx, resolved, t, m); err != nil {
				return err
			}
		}
		// The stock before the lines: a line's foreign key shares its product's
		// row, which whoever holds the stock may be waiting to change.
		moving := slices.Clone(order)
		if req.ReceiveNow {
			for _, key := range order {
				key.WarehouseID = to
				moving = append(moving, key)
			}
		}
		if err := s.lockGoods(txCtx, resolved, nil, moving); err != nil {
			return err
		}
		var short []string
		for _, key := range order {
			level, err := s.GetStockLevel(txCtx, key)
			if err != nil {
				return err
			}
			if level.QuantityAvailable < wanted[key] {
				short = append(short, fmt.Sprintf("%s: %v available, %v requested", s.stockKeyLabel(txCtx, key), level.QuantityAvailable, wanted[key]))
			}
		}
		if len(short) > 0 {
			return apperr.InsufficientStock("not enough stock in the source warehouse (" + strings.Join(short, "; ") + ")")
		}
		now := time.Now()
		header := map[string]any{
			"id":                id,
			"tenant_id":         resolved.TenantID,
			"company_id":        resolved.CompanyID,
			"from_warehouse_id": from,
			"to_warehouse_id":   to,
			"transfer_number":   number,
			"status":            stockTransferDraft,
			"notes":             req.Notes,
			"raw_payload":       map[string]any{"reason": req.Reason, "transfer_date": req.TransferDate},
			"created_at":        now,
			"updated_at":        now,
		}
		transfer, err := s.Repo().Create(txCtx, "StockTransfer", header)
		if err != nil {
			return fmt.Errorf("create stock transfer: %w", err)
		}
		for i, line := range req.Items {
			row := map[string]any{
				"id":                uuid.New().String(),
				"tenant_id":         resolved.TenantID,
				"company_id":        resolved.CompanyID,
				"stock_transfer_id": id,
				"product_id":        line.ProductID,
				"quantity":          line.Quantity,
				"raw_payload":       map[string]any{"product_name": line.ProductName},
				"created_at":        now,
				"updated_at":        now,
			}
			if line.VariantID != "" {
				row["product_variant_id"] = line.VariantID
			}
			if len(line.SerialNumbers) > 0 {
				row["serial_numbers"] = line.SerialNumbers
			}
			if batchIDs[i] != "" {
				row["batch_id"] = batchIDs[i]
			}
			if _, err := s.Repo().Create(txCtx, "StockTransferItem", row); err != nil {
				return fmt.Errorf("create stock transfer line: %w", err)
			}
		}
		// One hold per product, variant and source warehouse. setReservationHold
		// replaces the quantity for that reference, so a second line of the
		// same product must not be reserved on its own. The hold lasts until
		// the draft ships, is cancelled or is deleted, not a POS cart's minutes.
		for _, key := range order {
			if _, err := s.setReservationHold(txCtx, resolved, types.ReserveStockRequest{
				ProductID: key.ProductID, VariantID: key.VariantID, WarehouseID: from,
				Quantity: wanted[key], ReservationID: id, Reason: "stock transfer", NoExpiry: true,
			}, now); err != nil {
				return err
			}
		}
		if err := crud.PublishCreated(txCtx, "StockTransfer", id, transfer); err != nil {
			return err
		}
		if !req.ReceiveNow {
			return nil
		}
		if _, err := s.transitionStockTransfer(txCtx, types.StockTransferActionRequest{TransferID: id}, stockTransferInTransit); err != nil {
			return err
		}
		_, err = s.transitionStockTransfer(txCtx, types.StockTransferActionRequest{TransferID: id}, stockTransferReceived)
		return err
	})
	if err != nil {
		return nil, err
	}
	status := stockTransferDraft
	if req.ReceiveNow {
		status = stockTransferReceived
	}
	return &types.StockTransferActionResponse{TransferID: id, Status: status}, nil
}

// ShipStockTransfer takes a draft transfer's lines out of the source warehouse
// and puts it in transit.
func (s *DefaultService) ShipStockTransfer(ctx context.Context, req types.StockTransferActionRequest) (*types.StockTransferActionResponse, error) {
	return s.transitionStockTransfer(ctx, req, stockTransferInTransit)
}

// ReceiveStockTransfer puts an in-transit transfer's received quantities into
// the destination warehouse.
func (s *DefaultService) ReceiveStockTransfer(ctx context.Context, req types.StockTransferActionRequest) (*types.StockTransferActionResponse, error) {
	return s.transitionStockTransfer(ctx, req, stockTransferReceived)
}

// CancelStockTransfer cancels a transfer; one in transit returns its shipped
// quantities to the source warehouse.
func (s *DefaultService) CancelStockTransfer(ctx context.Context, req types.StockTransferActionRequest) (*types.StockTransferActionResponse, error) {
	return s.transitionStockTransfer(ctx, req, stockTransferCancelled)
}

func (s *DefaultService) transitionStockTransfer(
	ctx context.Context,
	req types.StockTransferActionRequest,
	target string,
) (*types.StockTransferActionResponse, error) {
	id := strings.TrimSpace(req.TransferID)
	if id == "" {
		return nil, apperr.Validation("transfer_id is required")
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	if target != stockTransferReceived && len(req.Items) > 0 {
		return nil, apperr.Validation("received quantities are only given when receiving a transfer")
	}
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		locked, _, err := s.Repo().ListForUpdate(txCtx, "StockTransfer", map[string]any{
			"id": id, "tenant_id": resolved.TenantID, "company_id": resolved.CompanyID,
		}, 1, 0)
		if err != nil {
			return fmt.Errorf("lock stock transfer: %w", err)
		}
		if len(locked) == 0 {
			return apperr.NotFound("stock_transfer", id)
		}
		transfer := locked[0]
		current := stockTransferStatus(transfer)
		if err := checkStockTransferTransition(current, target); err != nil {
			return err
		}
		from := conv.AsString(transfer["from_warehouse_id"])
		to := conv.AsString(transfer["to_warehouse_id"])
		if from == "" || to == "" {
			return apperr.Validation("stock transfer requires both from_warehouse_id and to_warehouse_id")
		}
		if from == to {
			return apperr.Validation("stock transfer source and destination warehouses must differ")
		}
		lines, err := loadStockTransferLines(txCtx, s.Repo(), resolved, id)
		if err != nil {
			return err
		}
		if current != stockTransferInTransit && target == stockTransferCancelled {
			if err := s.releaseTransferReservations(txCtx, resolved, id, from, lines); err != nil {
				return err
			}
			return s.setStockTransferStatus(txCtx, transfer, target)
		}
		var serials []string
		for _, line := range lines {
			serials = append(serials, line.serials...)
		}
		if _, err := s.lockSerials(txCtx, resolved, serials); err != nil {
			return err
		}
		switch target {
		case stockTransferInTransit:
			if err := s.assertWarehouseOwnership(txCtx, resolved.TenantID, resolved.CompanyID, to); err != nil {
				return err
			}
			if err = s.shipTrackedLines(txCtx, resolved, from, lines); err != nil {
				return err
			}
			err = s.moveStockTransferLeg(txCtx, resolved, transfer, stockTransferReferenceType, from, "transfer_out", -1, shippedQuantities(lines))
		case stockTransferReceived:
			if err = s.recordStockTransferReceipt(txCtx, lines, req.Items); err != nil {
				return err
			}
			err = s.receiveStockTransferLines(txCtx, resolved, transfer, to, lines)
		case stockTransferCancelled:
			shipment, shipmentErr := s.transferShippedMovements(txCtx, id)
			if shipmentErr != nil {
				return shipmentErr
			}
			if err := validateTransferShipment(id, from, lines, shipment); err != nil {
				return err
			}
			rollback := shippedQuantities(lines)
			for i := range rollback {
				shipped := shipment[stockLineKey(rollback[i].ProductID, rollback[i].VariantID)]
				rollback[i].UnitCost = shipped.unitCost
				rollback[i].UnitCostProvided = shipped.hasCost
			}
			if err = s.returnTrackedLines(txCtx, resolved, from, lines); err != nil {
				return err
			}
			err = s.moveStockTransferLeg(txCtx, resolved, transfer, stockTransferCancelReferenceType, from, "transfer_rollback", 1, rollback)
		}
		if err != nil {
			return err
		}
		return s.setStockTransferStatus(txCtx, transfer, target)
	})
	if err != nil {
		return nil, err
	}
	s.invalidateHubStatsCache(ctx, resolved.TenantID, resolved.CompanyID)
	return &types.StockTransferActionResponse{TransferID: id, Status: target}, nil
}

func checkStockTransferTransition(current, target string) error {
	switch target {
	case stockTransferInTransit:
		if !stockTransferEditable(current) {
			return apperr.Validation("only a draft stock transfer can be shipped; this one is " + current)
		}
	case stockTransferReceived:
		if current != stockTransferInTransit {
			return apperr.Validation("a stock transfer must be in transit before it is received; this one is " + current)
		}
	case stockTransferCancelled:
		if !stockTransferEditable(current) && current != stockTransferInTransit {
			return apperr.Validation("a " + current + " stock transfer cannot be cancelled")
		}
	}
	return nil
}

// setStockTransferStatus moves the locked transfer to status and publishes the
// move (the StockTransfer service's status events) in the same transaction.
func (s *DefaultService) setStockTransferStatus(ctx context.Context, transfer map[string]any, status string) error {
	id := conv.AsString(transfer["id"])
	now := time.Now()
	patch := map[string]any{"status": status, "updated_at": now}
	if status == stockTransferInTransit {
		patch["transferred_at"] = now
	}
	written, err := s.Repo().Update(ctx, "StockTransfer", id, patch)
	if err != nil {
		return fmt.Errorf("update stock transfer status: %w", err)
	}
	if written == nil {
		written = patch
	}
	return crud.PublishStatusChange(ctx, "StockTransfer", id, transfer, written)
}
