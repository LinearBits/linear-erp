package service

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A stock transfer is edited while it is a draft and then moves only through
// its lifecycle functions, each in one transaction under the transfer's row lock:
//
//   - shipStockTransfer: draft → in_transit, the lines leave the source warehouse;
//   - receiveStockTransfer: in_transit → received, the received quantities
//     enter the destination; a shortfall (lost in transit) is written off to
//     the inventory adjustment account;
//   - cancelStockTransfer: draft → cancelled, or in_transit → cancelled with
//     the shipped quantities returned to the source.
//
// The stock legs are ordinary AtomicStockUpdate batches keyed on the transfer
// id, so a retried action cannot move the stock twice.

const (
	stockTransferReferenceType       = "stock_transfer"
	stockTransferCancelReferenceType = "stock_transfer_cancel"

	stockTransferDraft     = "draft"
	stockTransferInTransit = "in_transit"
	stockTransferReceived  = "received"
	stockTransferCancelled = "cancelled"
)

func stockTransferEditable(status string) bool {
	return status == stockTransferDraft
}

func stockTransferStatus(row map[string]any) string {
	status := strings.ToLower(strings.TrimSpace(conv.AsString(row["status"])))
	if status == "" {
		return stockTransferDraft
	}
	return status
}

func stockLineKey(productID, variantID string) types.StockKey {
	return types.StockKey{ProductID: productID, VariantID: variantID}
}

// stockKeyLabel names a product, or product/variant, in a message.
// stockKeyLabel names a stock line for a message: the product (and variant)
// name, or the ids when a name cannot be read.
func (s *DefaultService) stockKeyLabel(ctx context.Context, key types.StockKey) string {
	name := key.ProductID
	if s.catalogSnap == nil {
		return stockKeyIDs(key)
	}
	if p, err := s.catalogSnap.GetProductSnapshot(ctx, key.ProductID); err == nil && p != nil && p.Name != "" {
		name = p.Name
	}
	if key.VariantID == "" {
		return name
	}
	variant := key.VariantID
	if v, err := s.catalogSnap.GetVariantSnapshot(ctx, key.VariantID); err == nil && v != nil && v.Name != "" {
		variant = v.Name
	}
	return name + " / " + variant
}

func stockKeyIDs(key types.StockKey) string {
	if key.VariantID == "" {
		return key.ProductID
	}
	return key.ProductID + "/" + key.VariantID
}

func shippedQuantities(lines []stockTransferLine) []types.StockUpdateItem {
	out := make([]types.StockUpdateItem, 0, len(lines))
	for _, line := range lines {
		out = append(out, types.StockUpdateItem{ProductID: line.productID, VariantID: line.variantID, QuantityChange: line.shipped, SerialNumbers: line.serials, Batches: line.batches(line.shipped)})
	}
	return out
}

func (s *DefaultService) releaseDraftTransferHolds(ctx context.Context, transferID string) error {
	row, err := s.Repo().Get(ctx, "StockTransfer", transferID)
	if err != nil || row == nil {
		return err
	}
	if stockTransferStatus(row) != stockTransferDraft {
		return nil
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return err
	}
	lines, err := loadStockTransferLines(ctx, s.Repo(), resolved, transferID)
	if err != nil {
		return err
	}
	return s.releaseTransferReservations(ctx, resolved, transferID, conv.AsString(row["from_warehouse_id"]), lines)
}

func (s *DefaultService) releaseTransferReservations(ctx context.Context, resolved tenant.ResolvedScope, transferID, warehouseID string, lines []stockTransferLine) error {
	keys := make([]types.StockKey, len(lines))
	for i, line := range lines {
		keys[i] = types.StockKey{ProductID: line.productID, VariantID: line.variantID, WarehouseID: warehouseID}
	}
	if err := s.lockGoods(ctx, resolved, nil, keys); err != nil {
		return err
	}
	for _, line := range lines {
		if line.shipped <= 0 {
			continue
		}
		if err := s.releaseReservation(ctx, types.ReserveStockRequest{
			ProductID: line.productID, VariantID: line.variantID, WarehouseID: warehouseID,
			Quantity: line.shipped, ReservationID: transferID, NoExpiry: true,
		}); err != nil {
			return err
		}
	}
	return nil
}

// moveStockTransferLeg moves the lines in or out of one warehouse (sign +1 in,
// -1 out). AtomicStockUpdate merges lines of the same product.
func (s *DefaultService) moveStockTransferLeg(
	ctx context.Context,
	resolved tenant.ResolvedScope,
	transfer map[string]any,
	referenceType, warehouseID, movementType string,
	sign float64,
	lines []types.StockUpdateItem,
) error {
	transferID := conv.AsString(transfer["id"])
	items := make([]types.StockUpdateItem, 0, len(lines))
	for _, line := range lines {
		if line.QuantityChange <= 0 {
			continue
		}
		line.WarehouseID = warehouseID
		line.QuantityChange *= sign
		if sign < 0 {
			line.ReservationRef = transferID
		}
		items = append(items, line)
	}
	if len(items) == 0 {
		if movementType == "transfer_out" {
			return apperr.Validation("stock transfer has no items to move")
		}
		return nil
	}
	_, err := s.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
		TenantID:        resolved.TenantID,
		CompanyID:       resolved.CompanyID,
		Items:           items,
		MovementType:    movementType,
		ReferenceType:   referenceType,
		ReferenceID:     transferID,
		ReferenceNumber: conv.AsString(transfer["transfer_number"]),
		Reason:          "Stock transfer",
	})
	return err
}

// stockTransferBeforeCreateHook sends creates to createStockTransfer, which
// records the transfer with its lines and checks the source has the stock.
func stockTransferBeforeCreateHook(context.Context, map[string]any) error {
	return apperr.Validation("create a stock transfer with createStockTransfer")
}

// stockTransferBeforeUpdateHook keeps the reserved source and destination
// warehouses fixed; status changes that move stock belong to the actions.
func stockTransferBeforeUpdateHook(repo plugincaps.CRUDPort) func(context.Context, string, map[string]any) error {
	return func(ctx context.Context, id string, data map[string]any) error {
		resolved, err := tenant.ResolveScope(ctx, "", "")
		if err != nil {
			return err
		}
		locked, _, err := repo.ListForUpdate(ctx, "StockTransfer", scopedEntityFilter(resolved, id), 1, 0)
		if err != nil {
			return fmt.Errorf("lock stock transfer: %w", err)
		}
		if len(locked) == 0 {
			return nil
		}
		current := stockTransferStatus(locked[0])
		if raw, ok := data["status"]; ok {
			next := strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
			if next != "" && next != current {
				return apperr.Validation("ship, receive or cancel a stock transfer with its actions")
			}
			data["status"] = current
		}
		for _, f := range []string{"from_warehouse_id", "to_warehouse_id"} {
			if v, ok := data[f]; ok && conv.AsString(v) != conv.AsString(locked[0][f]) {
				return apperr.Validation("the warehouses of a " + current + " stock transfer cannot be changed")
			}
		}
		// The number, date and what the actions recorded identify the
		// transfer in its movements and reports: a generic edit (its notes)
		// leaves them as they are.
		for _, f := range stockTransferFixedFields {
			delete(data, f)
		}
		return nil
	}
}

var stockTransferFixedFields = []string{"transfer_number", "transferred_at", "raw_payload", "created_by_id"}

// stockTransferBeforeDeleteHook only deletes transfers that never moved stock.
func stockTransferBeforeDeleteHook(repo plugincaps.CRUDPort) func(context.Context, string) error {
	return func(ctx context.Context, id string) error {
		resolved, err := tenant.ResolveScope(ctx, "", "")
		if err != nil {
			return err
		}
		locked, _, err := repo.ListForUpdate(ctx, "StockTransfer", scopedEntityFilter(resolved, id), 1, 0)
		if err != nil {
			return fmt.Errorf("lock stock transfer: %w", err)
		}
		if len(locked) == 0 {
			return apperr.NotFound("stock_transfer", id)
		}
		row := locked[0]
		if status := stockTransferStatus(row); status == stockTransferInTransit || status == stockTransferReceived {
			return apperr.Validation("a " + status + " stock transfer cannot be deleted")
		}
		movements, err := repo.ListData(ctx, "StockMovement", map[string]any{
			"tenant_id": resolved.TenantID, "company_id": resolved.CompanyID,
			"reference_type": stockTransferReferenceType, "reference_id": id,
		}, 1, 0)
		if err != nil {
			return fmt.Errorf("check stock transfer movements: %w", err)
		}
		if len(movements) > 0 {
			return apperr.Validation("a stock transfer with stock movements cannot be deleted")
		}
		return nil
	}
}

type stockTransferLine struct {
	id              string
	productID       string
	variantID       string
	shipped         float64
	received        float64
	serials         []string
	batchID         string
	batchNumber     string
	receivedSerials []string
}

// batches is the line's batch as the stock movement of quantity carries it.
func (l stockTransferLine) batches(quantity float64) []plugincaps.StockBatch {
	if l.batchNumber == "" {
		return nil
	}
	return []plugincaps.StockBatch{{BatchNumber: l.batchNumber, Quantity: quantity}}
}

// loadStockTransferLines reads every stock_transfer_items row of a transfer
// (paged, so a long transfer is never cut off).
func loadStockTransferLines(ctx context.Context, repo plugincaps.CRUDPort, resolved tenant.ResolvedScope, transferID string) ([]stockTransferLine, error) {
	pageSize := int32(pagination.InternalScanBatch)
	var lines []stockTransferLine
	filters := scopedParentFilter(resolved, "stock_transfer_id", transferID)
	for offset := int32(0); ; offset += pageSize {
		rows, err := repo.ListData(ctx, "StockTransferItem", filters, pageSize, offset)
		if err != nil {
			return nil, fmt.Errorf("list stock transfer items: %w", err)
		}
		for _, row := range rows {
			id := strings.TrimSpace(conv.AsString(row["id"]))
			productID := strings.TrimSpace(conv.AsString(row["product_id"]))
			shipped, ok := conv.AsFloat64(row["quantity"])
			if id == "" || productID == "" || !ok || shipped <= 0 {
				return nil, apperr.Validation("stock transfer has an invalid line")
			}
			received := 0.0
			if raw := row["received_quantity"]; raw != nil {
				var valid bool
				if received, valid = conv.AsFloat64(raw); !valid || received < 0 || received > shipped {
					return nil, apperr.Validation("stock transfer has an invalid received quantity")
				}
			}
			lines = append(lines, stockTransferLine{
				id: id, productID: productID, variantID: conv.AsString(row["product_variant_id"]),
				shipped: shipped, received: received, serials: trackingSerialsField(row["serial_numbers"]),
				batchID: conv.AsString(row["batch_id"]),
			})
		}
		if int32(len(rows)) < pageSize {
			break
		}
	}
	if len(lines) == 0 {
		return nil, apperr.Validation("stock transfer has no lines")
	}
	return lines, nameTransferBatches(ctx, repo, resolved, lines)
}

// nameTransferBatches sets the number of the batch each line moves.
func nameTransferBatches(ctx context.Context, repo plugincaps.CRUDPort, resolved tenant.ResolvedScope, lines []stockTransferLine) error {
	numbers := map[string]string{}
	for _, line := range lines {
		if line.batchID != "" {
			numbers[line.batchID] = ""
		}
	}
	for ids := range slices.Chunk(slices.Sorted(maps.Keys(numbers)), pagination.InternalScanBatch) {
		rows, err := repo.ListData(ctx, "Batch", map[string]any{
			"tenant_id": resolved.TenantID, "company_id": resolved.CompanyID, "id": map[string]any{"$in": ids},
		}, int32(len(ids)), 0)
		if err != nil {
			return fmt.Errorf("load batches of stock transfer: %w", err)
		}
		for _, row := range rows {
			numbers[conv.AsString(row["id"])] = conv.AsString(row["batch_number"])
		}
	}
	for i := range lines {
		if lines[i].batchID == "" {
			continue
		}
		if lines[i].batchNumber = numbers[lines[i].batchID]; lines[i].batchNumber == "" {
			return fmt.Errorf("batch of transfer line %s was not found", lines[i].id)
		}
	}
	return nil
}
