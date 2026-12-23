package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/stringutil"
)

// stockMovementTypes are the movements the stock path records, each moved by
// the document flow that journals its value (sales, returns, voids, goods
// receipts, adjustments and counts, transfers, items made from their parts).
// true marks the inbound types whose unit cost blends into the
// weighted-average cost: a receipt at its cost, a made item at the cost of its
// parts, and stock coming back (a return, a void reversal, a transfer
// arriving or cancelled in transit, the parts of an undone item) at the cost
// it left at, which is what their journals move.
// Without a cost the movement re-enters at the current average.
var stockMovementTypes = map[string]bool{
	"sale":              false,
	"adjustment":        false,
	"transfer_out":      false,
	"supplier_return":   false,
	"goods_receipt":     true,
	"return_restock":    true,
	"void_reversal":     true,
	"transfer_in":       true,
	"transfer_rollback": true,
	assemblyUse:         false,
	assemblyMake:        true,
	assemblyUnmake:      false,
	assemblyReturn:      true,
}

func movementBlendsCost(movementType string) bool {
	return stockMovementTypes[movementType]
}

func inboundUsesProvidedCost(cmd stockMutationCommand) bool {
	// A free goods receipt still dilutes the weighted average.
	return cmd.Delta > 0 && (movementBlendsCost(cmd.MovementType) || cmd.OpeningStock) &&
		(cmd.UnitCostProvided || cmd.UnitCost > 0 || cmd.MovementType == "goods_receipt")
}

func newStockMovement(tenantID, companyID string, cmd stockMutationCommand, movedAt time.Time) types.StockMovement {
	m := types.StockMovement{
		BaseModel: types.BaseModel{
			ID:        uuid.New().String(),
			TenantID:  tenantID,
			CompanyID: companyID,
			CreatedAt: movedAt,
			UpdatedAt: movedAt,
		},
		ProductID:       cmd.ProductID,
		VariantID:       cmd.VariantID,
		WarehouseID:     cmd.WarehouseID,
		MovementType:    cmd.MovementType,
		Quantity:        cmd.Delta,
		Reason:          cmd.Reason,
		MovedAt:         movedAt,
		ReferenceType:   cmd.ReferenceType,
		ReferenceID:     cmd.ReferenceID,
		ReferenceNumber: cmd.ReferenceNumber,
		SerialNumber:    strings.Join(cmd.SerialNumbers, ", "),
	}
	if inboundUsesProvidedCost(cmd) {
		m.UnitCost = cmd.UnitCost
		m.TotalValue = cmd.UnitCost * cmd.Delta
	}
	// An issue costed by its caller (web invoice, adjustment) records the
	// cost it left at, so its journal and a later reversal use that cost.
	if cmd.Delta < 0 && cmd.UnitCost > 0 {
		m.UnitCost = cmd.UnitCost
		m.TotalValue = cmd.UnitCost * cmd.Delta
	}
	return m
}

// stockMovementWrite inserts a movement without empty optional FK columns (an
// empty string violates their foreign keys).
func stockMovementWrite(movement types.StockMovement) plugincaps.EntityWrite {
	payload := map[string]any{
		"id":            movement.ID,
		"tenant_id":     movement.TenantID,
		"company_id":    movement.CompanyID,
		"product_id":    movement.ProductID,
		"warehouse_id":  movement.WarehouseID,
		"movement_type": movement.MovementType,
		"quantity":      movement.Quantity,
		"moved_at":      movement.MovedAt,
	}
	if !movement.HappenedAt.IsZero() {
		payload["raw_payload"] = map[string]any{"happened_at": movement.HappenedAt.UTC().Format(time.RFC3339Nano)}
	}
	if movement.VariantID != "" {
		payload["product_variant_id"] = movement.VariantID
	}
	if movement.Reason != "" {
		payload["reason"] = movement.Reason
	}
	if movement.ReferenceType != "" {
		payload["reference_type"] = movement.ReferenceType
	}
	if movement.ReferenceID != "" {
		payload["reference_id"] = movement.ReferenceID
	}
	// The movement list is searched by these three; it cannot join for them.
	if movement.ReferenceNumber != "" {
		payload["reference_number"] = movement.ReferenceNumber
	}
	if movement.ProductName != "" {
		payload["product_name"] = movement.ProductName
	}
	if movement.WarehouseName != "" {
		payload["warehouse_name"] = movement.WarehouseName
	}
	if movement.SerialNumber != "" {
		payload["serial_number"] = movement.SerialNumber
	}
	if movement.BatchID != "" {
		payload["batch_id"] = movement.BatchID
	}
	zeroCostRecorded := (movement.MovementType == "goods_receipt" && movement.Quantity > 0) || movement.MovementType == "adjustment"
	zeroCostRecorded = zeroCostRecorded || assemblyMovements[movement.MovementType]
	transferMovement := movement.MovementType == "transfer_out" || movement.MovementType == "transfer_in" || movement.MovementType == "transfer_rollback"
	if movement.UnitCost != 0 || zeroCostRecorded || transferMovement {
		payload["unit_cost"] = movement.UnitCost
	}
	if movement.TotalValue != 0 || zeroCostRecorded || transferMovement {
		payload["total_value"] = movement.TotalValue
	}
	return plugincaps.EntityWrite{Entity: "StockMovement", Payload: payload}
}

// stockMovementWriteError is what a batch reports for a movement it could not
// insert. A replay never gets here (AtomicStockUpdate skips lines whose
// movement exists), so a hit on idx_stock_movements_reference_idempotent is a
// conflict, not a success: the stock level was already changed in this
// transaction.
func stockMovementWriteError(ctx context.Context, movement types.StockMovement, err error) error {
	if isStockMovementUniqueViolation(err) {
		err = apperr.Conflict("stock movement " + movement.ReferenceType + ":" + movement.ReferenceID + " was already recorded")
	} else {
		err = logging.LogInfraErrorAndReturn(
			ctx, "inventory.movement.create_failed", "inventory.service", "create_movement", err,
		)
	}
	return fmt.Errorf("create stock movement for %s: %w", movement.ProductID, err)
}

func isStockMovementUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" &&
		pgErr.ConstraintName == "idx_stock_movements_reference_idempotent"
}

// stockMutationCommands turns the request's lines into commands; the
// request-level fields are defaults for each line.
func stockMutationCommands(req types.AtomicStockUpdateRequest) ([]stockMutationCommand, error) {
	cmds := make([]stockMutationCommand, 0, len(req.Items))
	for _, item := range req.Items {
		if item.ProductID == "" || item.WarehouseID == "" {
			return nil, apperr.Validation("product_id and warehouse_id are required")
		}
		if !plugincaps.StockQuantityFitsScale(item.QuantityChange) {
			return nil, apperr.Validation("quantity must be finite with at most four decimal places")
		}
		if item.UnitCost < 0 || !validate.NumericFitsScale(item.UnitCost, 15, 4) {
			return nil, apperr.Validation("unit_cost must be non-negative with at most four decimal places and fit numeric(19,4)")
		}
		movementType := stringutil.FirstNonEmpty(item.MovementType, req.MovementType)
		if _, known := stockMovementTypes[movementType]; !known {
			return nil, apperr.Validation(fmt.Sprintf("unknown stock movement type %q", movementType))
		}
		if item.QuantityChange > 0 && item.UnitCost > 0 && (movementBlendsCost(movementType) || req.RequireEmptyStockHistory) &&
			!validate.NumericFitsScale(item.UnitCost, 10, 4) {
			return nil, apperr.Validation("inbound unit_cost must fit product cost_price numeric(14,4)")
		}
		refID := stringutil.FirstNonEmpty(item.ReferenceID, req.ReferenceID)
		refType := stringutil.FirstNonEmpty(item.ReferenceType, req.ReferenceType)
		if strings.TrimSpace(refID) == "" {
			return nil, apperr.Validation("reference_id is required for stock mutations")
		}
		if refType == "" {
			refType = movementType
		}
		cmds = append(cmds, stockMutationCommand{
			ProductID:        item.ProductID,
			VariantID:        item.VariantID,
			WarehouseID:      item.WarehouseID,
			Delta:            item.QuantityChange,
			UnitCost:         item.UnitCost,
			UnitCostProvided: item.UnitCostProvided,
			OpeningStock:     req.RequireEmptyStockHistory,
			MovementType:     movementType,
			Reason:           stringutil.FirstNonEmpty(item.Reason, req.Reason),
			ReferenceType:    refType,
			ReferenceID:      refID,
			ReferenceNumber:  stringutil.FirstNonEmpty(item.ReferenceNumber, req.ReferenceNumber),
			ReservationRef:   item.ReservationRef,
			SerialNumbers:    item.SerialNumbers,
			Batches:          item.Batches,
		})
	}
	return cmds, nil
}

// mergeStockMutationCommands folds referenced lines that share a movement key
// (same product, variant, warehouse and reference) into one line: one
// reference records one movement per key. An inbound merged line carries the
// quantity-weighted unit cost of its inbound parts.
func mergeStockMutationCommands(cmds []stockMutationCommand) ([]stockMutationCommand, error) {
	out := make([]stockMutationCommand, 0, len(cmds))
	index := make(map[stockMovementKey]int, len(cmds))
	inboundValue := make(map[int]float64)
	inboundQty := make(map[int]float64)
	for _, cmd := range cmds {
		key := stockMovementDedupKey(cmd)
		i, seen := index[key]
		if seen && cmd.ReferenceID != "" {
			if out[i].MovementType != cmd.MovementType || (out[i].ReservationRef != "" && cmd.ReservationRef != "" && out[i].ReservationRef != cmd.ReservationRef) {
				return nil, apperr.Validation("stock lines sharing a reference have conflicting movement details")
			}
		}
		if cmd.ReferenceID == "" || !seen {
			i = len(out)
			if cmd.ReferenceID != "" {
				index[key] = i
			}
			out = append(out, cmd)
			out[i].Delta = 0
			out[i].SerialNumbers, out[i].Batches = nil, nil
		}
		out[i].Delta += cmd.Delta
		out[i].SerialNumbers = append(out[i].SerialNumbers, cmd.SerialNumbers...)
		out[i].Batches = append(out[i].Batches, cmd.Batches...)
		if cmd.Delta > 0 && (cmd.UnitCostProvided || cmd.UnitCost > 0 || cmd.MovementType == "goods_receipt") {
			inboundValue[i] += cmd.Delta * cmd.UnitCost
			inboundQty[i] += cmd.Delta
		}
		if out[i].Reason == "" {
			out[i].Reason = cmd.Reason
		}
		if out[i].ReservationRef == "" {
			out[i].ReservationRef = cmd.ReservationRef
		}
	}
	merged := out[:0]
	for i, cmd := range out {
		if cmd.Delta == 0 {
			continue
		}
		if !plugincaps.StockQuantityFitsScale(cmd.Delta) {
			return nil, apperr.Validation("merged stock quantity must fit numeric(19,4)")
		}
		if q := inboundQty[i]; q > 0 {
			cost := money.Round(inboundValue[i]/q, money.MaxDecimals)
			if movementBlendsCost(cmd.MovementType) || cmd.OpeningStock {
				if !validate.NumericFitsScale(cost, 10, money.MaxDecimals) {
					return nil, apperr.Validation("merged inbound unit cost exceeds product cost precision")
				}
				if q == cmd.Delta && money.Round(q*cost, money.MaxDecimals) != money.Round(inboundValue[i], money.MaxDecimals) {
					return nil, apperr.Validation("merged inbound unit cost changes the stock value; use separate references")
				}
			}
			cmd.UnitCost = cost
			cmd.UnitCostProvided = true
		}
		merged = append(merged, cmd)
	}
	return merged, nil
}

// stockProductNames reads the names of the commands' products, one query per
// 500 products, for the movements' searchable product_name.
func (s *DefaultService) stockProductNames(ctx context.Context, cmds []stockMutationCommand) (map[string]string, error) {
	names := make(map[string]string, len(cmds))
	productIDs := make([]string, 0, len(cmds))
	variantIDs := make([]string, 0)
	for _, cmd := range cmds {
		if _, seen := names[cmd.ProductID]; !seen {
			names[cmd.ProductID] = ""
			productIDs = append(productIDs, cmd.ProductID)
		}
		if cmd.VariantID != "" {
			if _, seen := names[cmd.VariantID]; !seen {
				names[cmd.VariantID] = ""
				variantIDs = append(variantIDs, cmd.VariantID)
			}
		}
	}
	if err := s.loadStockNames(ctx, "Product", productIDs, names); err != nil {
		return nil, err
	}
	if err := s.loadStockNames(ctx, "ProductVariant", variantIDs, names); err != nil {
		return nil, err
	}
	return names, nil
}

// stockMovementItemName is what a movement row is listed and searched by: the
// variant's own name ("Shirt - M / Black") when it moves a variant.
func stockMovementItemName(names map[string]string, cmd stockMutationCommand) string {
	if cmd.VariantID != "" && names[cmd.VariantID] != "" {
		return names[cmd.VariantID]
	}
	return names[cmd.ProductID]
}

func (s *DefaultService) loadStockNames(ctx context.Context, entity string, ids []string, names map[string]string) error {
	for len(ids) > 0 {
		chunk := ids[:min(len(ids), pagination.InternalScanBatch)]
		ids = ids[len(chunk):]
		// Archived items too: a movement of one (a void, a return) is still
		// listed and searched by its name.
		filters := withArchived(map[string]any{
			"id": map[string]any{"$in": chunk}, "__fields": []string{"id", "name"}, "__skip_total": true,
		})
		if entity == "ProductVariant" {
			filters = withArchivedVariant(filters)
		}
		rows, _, err := s.Repo().List(ctx, entity, filters, int32(len(chunk)), 0)
		if err != nil {
			return fmt.Errorf("load %s names: %w", entity, err)
		}
		for _, row := range rows {
			names[conv.AsString(row["id"])] = conv.AsString(row["name"])
		}
	}
	return nil
}

// lockStockReferences takes a transaction-scoped advisory lock per reference
// (in a fixed order, so two batches cannot deadlock), serialising concurrent
// attempts to apply the same document's stock.
func lockStockReferences(ctx context.Context, tenantID string, cmds []stockMutationCommand) error {
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return nil
	}
	seen := make(map[string]bool, len(cmds))
	keys := make([]string, 0, len(cmds))
	for _, cmd := range cmds {
		if cmd.ReferenceID == "" {
			continue
		}
		key := tenantID + ":" + cmd.ReferenceType + ":" + cmd.ReferenceID
		if !seen[key] {
			seen[key] = true
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	for _, key := range keys {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('stock-ref:' || $1::text, 0))", key); err != nil {
			return fmt.Errorf("lock stock reference: %w", err)
		}
	}
	return nil
}

// styleStockExemptMovements reverse stock that an earlier document booked, so
// they return it to the row it left even when that row was the product's own
// (data written before its variants existed).
var styleStockExemptMovements = map[string]bool{
	"void_reversal":  true,
	"return_restock": true,
	assemblyUnmake:   true,
	assemblyReturn:   true,
}

// requireVariantForStyles refuses a stock line that names a product with
// active variants but no variant: for a clothes style the sizes and colours
// are the stocked, sellable rows, so selling, receiving or adjusting the style
// itself would put stock where no till or list can see it. Catalog says which
// products have variants (catalog.stock_facts), in the stock transaction;
// without catalog no product has any.
func requireVariantForStyles(ctx context.Context, facts StockFactsSource, tenantID string, cmds []stockMutationCommand) error {
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return nil
	}
	seen := make(map[string]bool, len(cmds))
	ids := make([]string, 0, len(cmds))
	for _, cmd := range cmds {
		// A credit note is a new document: it names the variant it returns.
		exempt := styleStockExemptMovements[cmd.MovementType] && cmd.ReferenceType != creditNoteStockReference
		if cmd.VariantID != "" || cmd.ProductID == "" || exempt || seen[cmd.ProductID] {
			continue
		}
		seen[cmd.ProductID] = true
		ids = append(ids, cmd.ProductID)
	}
	if len(ids) == 0 || facts == nil {
		return nil
	}
	catalog, ok, err := facts(ctx)
	if err != nil {
		return fmt.Errorf("check product variants: %w", err)
	}
	if !ok {
		return nil
	}
	name, found, err := catalog.StyleWithVariants(ctx, tenantID, ids)
	if err != nil {
		return fmt.Errorf("check product variants: %w", err)
	}
	if !found {
		return nil
	}
	return apperr.Validation(fmt.Sprintf("%s has variants (sizes/colours): choose the variant to sell, receive or adjust", name))
}
