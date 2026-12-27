package service

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	sellableSerialLimit = 200
	batchMovementLimit  = 2000
)

// companyReader is the company's scope and what its reads run on, with the
// context to run them in: the transaction in ctx, else the read pool.
func (s *DefaultService) companyReader(ctx context.Context) (context.Context, tenant.ResolvedScope, db.DBTX, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return ctx, resolved, nil, err
	}
	if resolved.CompanyID == "" {
		return ctx, resolved, nil, apperr.BadRequest("company scope is required: select a company first")
	}
	if tx := db.TxFromContext(ctx); tx != nil {
		return ctx, resolved, tx, nil
	}
	if s.deps.ReadPool == nil {
		return ctx, resolved, nil, apperr.Internal("inventory reads: read pool unavailable", nil)
	}
	return pluginkit.ReadCtx(ctx), resolved, s.deps.ReadPool, nil
}

// The serials a sale of the line would accept, oldest first. A serial without
// a warehouse is sold from any (sales takes it the same way).
const sellableSerialsSQL = `SELECT serial, created_at, COUNT(*) OVER ()
	FROM serial_numbers
	WHERE tenant_id = $1::uuid AND company_id = $2 AND product_id = $3 AND status = 'available' AND deleted_at IS NULL
		AND (product_variant_id IS NULL OR product_variant_id = NULLIF($4, ''))
		AND (warehouse_id IS NULL OR warehouse_id = $5)
		AND ($6 = '' OR strpos(LOWER(serial), LOWER($6)) > 0)
	ORDER BY created_at, serial
	LIMIT $7`

// The batches a sale of the line would accept, earliest expiry first and those
// without an expiry last.
const sellableBatchesSQL = `SELECT b.id, b.batch_number, COALESCE(to_char(b.expiry_date, 'YYYY-MM-DD'), ''), b.quantity::float8
	FROM batches b
	WHERE b.tenant_id = $1::uuid AND b.company_id = $2 AND b.product_id = $3 AND b.deleted_at IS NULL
		AND b.status = 'active' AND b.quantity > 0 AND (b.expiry_date IS NULL OR b.expiry_date > $4::date)
	ORDER BY b.expiry_date NULLS LAST, b.created_at, b.batch_number`

// GetSellableTracking lists the serial numbers and batches a line of a product
// can be sold with from a warehouse, and suggests how much to take from each
// batch, earliest expiry first. The sale checks again what it is given.
func (s *DefaultService) GetSellableTracking(ctx context.Context, req types.GetSellableTrackingRequest) (*types.GetSellableTrackingResponse, error) {
	req.ProductID, req.VariantID, req.WarehouseID = strings.TrimSpace(req.ProductID), strings.TrimSpace(req.VariantID), strings.TrimSpace(req.WarehouseID)
	if req.ProductID == "" || req.WarehouseID == "" {
		return nil, apperr.Validation("product_id and warehouse_id are required")
	}
	if req.Quantity < 0 || math.IsNaN(req.Quantity) || math.IsInf(req.Quantity, 0) {
		return nil, apperr.Validation("quantity must be zero or more")
	}
	ctx, resolved, q, err := s.companyReader(ctx)
	if err != nil {
		return nil, err
	}
	tracking, err := s.trackingOf(ctx, req.ProductID, req.VariantID)
	if err != nil {
		return nil, err
	}
	out := &types.GetSellableTrackingResponse{
		TracksSerials: tracking.serial, TracksBatches: tracking.batch,
		Serials: []types.SellableSerial{}, Batches: []types.SellableBatch{},
	}
	if tracking.serial {
		rows, err := q.Query(ctx, sellableSerialsSQL, resolved.TenantID, resolved.CompanyID,
			req.ProductID, req.VariantID, req.WarehouseID, strings.TrimSpace(req.Search), sellableSerialLimit)
		if err != nil {
			return nil, s.LogInfraError(ctx, "sellable_tracking.serials", err)
		}
		out.Serials, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (types.SellableSerial, error) {
			var serial types.SellableSerial
			err := row.Scan(&serial.SerialNumber, &serial.ReceivedAt, &out.SerialCount)
			return serial, err
		})
		if err != nil {
			return nil, s.LogInfraError(ctx, "sellable_tracking.serials", err)
		}
	}
	if !tracking.batch {
		return out, nil
	}
	batches, err := s.sellableBatches(ctx, resolved, q, batchPlace{variantID: req.VariantID, warehouseID: req.WarehouseID}, req.ProductID,
		companyday.TodayString(ctx, s.deps.CRUD, resolved.CompanyID, time.Now()))
	if err != nil {
		return nil, err
	}
	left := req.Quantity
	for _, batch := range batches {
		batch.SuggestedQuantity = min(left, batch.Quantity)
		left = money.Round(left-batch.SuggestedQuantity, money.MaxDecimals)
		out.Batches = append(out.Batches, batch)
	}
	out.BatchShortfall = left
	return out, nil
}

// sellableBatches are the batches of a product a line at a warehouse can take,
// earliest expiry first, each with the units in reach of it (see
// batchPlaces.draw). at names no batch.
func (s *DefaultService) sellableBatches(ctx context.Context, resolved tenant.ResolvedScope, q db.DBTX, at batchPlace, productID, today string) ([]types.SellableBatch, error) {
	rows, err := q.Query(ctx, sellableBatchesSQL, resolved.TenantID, resolved.CompanyID, productID, today)
	if err != nil {
		return nil, s.LogInfraError(ctx, "sellable_batches.query", err)
	}
	batches, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (types.SellableBatch, error) {
		var batch types.SellableBatch
		return batch, row.Scan(&batch.BatchID, &batch.BatchNumber, &batch.ExpiryDate, &batch.Quantity)
	})
	if err != nil {
		return nil, s.LogInfraError(ctx, "sellable_batches.scan", err)
	}
	ids := make([]string, len(batches))
	for i, batch := range batches {
		ids[i] = batch.BatchID
	}
	places, err := loadBatchPlaces(ctx, resolved, q, ids)
	if err != nil {
		return nil, s.LogInfraError(ctx, "sellable_batches.places", err)
	}
	out := batches[:0]
	for _, batch := range batches {
		at.batchID = batch.BatchID
		reach, have, err := places.draw(ctx, at, productID, batch.Quantity)
		if err != nil {
			return nil, s.LogInfraError(ctx, "sellable_batches.places", err)
		}
		if have <= 0 {
			continue
		}
		batch.Quantity = have
		for place, units := range reach {
			if place.warehouseID != at.warehouseID {
				batch.UnplacedQuantity = money.Round(batch.UnplacedQuantity+units, money.MaxDecimals)
			}
		}
		out = append(out, batch)
	}
	return out, nil
}

// batchBranches are the branches the caller is held to when following batches,
// nil for the whole company. A batch itself belongs to no branch.
func (s *DefaultService) batchBranches(ctx context.Context) []string {
	if held, limited := plugincaps.BranchLimit(ctx, s.auth, "batch", plugincaps.ActionView); limited {
		return append([]string{}, held...)
	}
	return nil
}

// list names the units of every place, by batch and then by warehouse, those
// without one last, only in branches unless that is nil.
func (p *batchPlaces) list(branches []string) []types.BatchPlace {
	out := []types.BatchPlace{}
	for place, quantity := range p.units {
		if quantity > 0 && (branches == nil || slices.Contains(branches, place.warehouseID)) {
			out = append(out, types.BatchPlace{
				BatchID: place.batchID, WarehouseID: place.warehouseID, WarehouseName: p.names[place.warehouseID],
				VariantID: place.variantID, Quantity: quantity,
			})
		}
	}
	slices.SortFunc(out, func(a, b types.BatchPlace) int {
		if a.BatchID == b.BatchID && (a.WarehouseID == "") != (b.WarehouseID == "") {
			return cmp.Compare(b.WarehouseID, a.WarehouseID)
		}
		return cmp.Or(cmp.Compare(a.BatchID, b.BatchID), cmp.Compare(a.WarehouseName, b.WarehouseName),
			cmp.Compare(a.WarehouseID, b.WarehouseID), cmp.Compare(a.VariantID, b.VariantID))
	})
	return out
}

// ListBatchStock says where the units of up to 500 batches are.
func (s *DefaultService) ListBatchStock(ctx context.Context, req types.ListBatchStockRequest) (*types.ListBatchStockResponse, error) {
	if len(req.BatchIDs) == 0 || len(req.BatchIDs) > valuationIDChunk {
		return nil, apperr.Validation("batch_ids must name between 1 and 500 batches")
	}
	ctx, resolved, q, err := s.companyReader(ctx)
	if err != nil {
		return nil, err
	}
	places, err := loadBatchPlaces(ctx, resolved, q, req.BatchIDs)
	if err != nil {
		return nil, s.LogInfraError(ctx, "batch_stock.query", err)
	}
	return &types.ListBatchStockResponse{Places: places.list(s.batchBranches(ctx))}, nil
}

const tracedBatchSQL = `SELECT id, COALESCE(batch_number, ''), COALESCE(product_id, ''), COALESCE(to_char(expiry_date, 'YYYY-MM-DD'), ''),
		COALESCE(status, ''), COALESCE(raw_payload->>'hold_reason', ''), COALESCE(quantity, 0)::float8, created_at
	FROM batches WHERE tenant_id = $1::uuid AND company_id = $2 AND id = $3 AND deleted_at IS NULL`

// A supplier return is recorded on its receipt, whose number it carries.
const batchMovementsSQL = `SELECT m.id, m.moved_at, m.movement_type, c.quantity::float8, COALESCE(m.warehouse_id, ''),
		COALESCE(w.name, m.warehouse_name, ''), COALESCE(m.product_variant_id, ''), COALESCE(m.product_name, ''),
		COALESCE(m.reference_type, ''), COALESCE(m.reference_id, ''), COALESCE(m.reference_number, ''),
		COALESCE(r.supplier_id, ''), COALESCE(r.supplier_name, ''),
		SUM(c.quantity) OVER ()::float8, COUNT(*) OVER ()
	FROM stock_movement_batches c
	JOIN stock_movements m ON m.id = c.stock_movement_id
	LEFT JOIN warehouses w ON w.id = m.warehouse_id
	LEFT JOIN LATERAL (
		SELECT g.supplier_id, g.supplier_name FROM goods_receipts g
		WHERE g.tenant_id = m.tenant_id AND g.company_id = m.company_id
			AND ((m.movement_type = 'goods_receipt' AND g.id = m.reference_id)
				OR (m.movement_type = 'supplier_return' AND g.receipt_number = m.reference_number))
		LIMIT 1
	) r ON m.movement_type IN ('goods_receipt', 'supplier_return')
	WHERE c.tenant_id = $1::uuid AND c.company_id = $2 AND c.batch_id = $3
		AND ($5::text[] IS NULL OR m.warehouse_id = ANY($5))
	ORDER BY m.moved_at, m.created_at, m.id
	LIMIT $4`

// GetBatchTrace follows a batch from the supplier to the documents that took
// it, which is what a recall asks.
func (s *DefaultService) GetBatchTrace(ctx context.Context, req types.GetBatchTraceRequest) (*types.GetBatchTraceResponse, error) {
	id := strings.TrimSpace(req.BatchID)
	if id == "" {
		return nil, apperr.Validation("batch_id is required")
	}
	ctx, resolved, q, err := s.companyReader(ctx)
	if err != nil {
		return nil, err
	}
	out := &types.GetBatchTraceResponse{}
	b := &out.Batch
	err = q.QueryRow(ctx, tracedBatchSQL, resolved.TenantID, resolved.CompanyID, id).
		Scan(&b.ID, &b.BatchNumber, &b.ProductID, &b.ExpiryDate, &b.Status, &b.HoldReason, &b.Quantity, &b.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound("Batch", id)
	}
	if err != nil {
		return nil, s.LogInfraError(ctx, "batch_trace.batch", err)
	}
	places, err := loadBatchPlaces(ctx, resolved, q, []string{id})
	if err != nil {
		return nil, s.LogInfraError(ctx, "batch_trace.places", err)
	}
	branches := s.batchBranches(ctx)
	out.Places = places.list(branches)
	if branches == nil {
		out.InTransit = places.transit[id]
	}
	rows, err := q.Query(ctx, batchMovementsSQL, resolved.TenantID, resolved.CompanyID, id, batchMovementLimit, branches)
	if err != nil {
		return nil, s.LogInfraError(ctx, "batch_trace.movements", err)
	}
	var recorded float64
	var count int64
	out.Movements, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (types.BatchMovement, error) {
		var m types.BatchMovement
		err := row.Scan(&m.MovementID, &m.MovedAt, &m.MovementType, &m.Quantity, &m.WarehouseID, &m.WarehouseName, &m.VariantID, &m.ItemName,
			&m.ReferenceType, &m.ReferenceID, &m.ReferenceNumber, &m.SupplierID, &m.SupplierName, &recorded, &count)
		return m, err
	})
	if err != nil {
		return nil, s.LogInfraError(ctx, "batch_trace.movements", err)
	}
	placed := 0.0
	for _, place := range out.Places {
		placed += place.Quantity
	}
	out.Unrecorded = max(0, money.Round(placed-recorded, money.MaxDecimals))
	out.More = count > int64(len(out.Movements))
	return out, nil
}

// SetBatchHold holds a batch back from sale, a recall for instance, or lets it
// be sold again. Held units can still be moved, written off and sent back.
func (s *DefaultService) SetBatchHold(ctx context.Context, req types.SetBatchHoldRequest) (*types.SetBatchHoldResponse, error) {
	id, reason := strings.TrimSpace(req.BatchID), strings.TrimSpace(req.Reason)
	if id == "" {
		return nil, apperr.Validation("batch_id is required")
	}
	switch strings.ToLower(strings.TrimSpace(req.Action)) {
	case "":
	case types.BatchHoldAction:
		req.Hold = true
	case types.BatchReleaseAction:
		req.Hold = false
	default:
		return nil, apperr.Validation("action must be hold or release")
	}
	if req.Hold && reason == "" {
		return nil, apperr.Validation("say why the batch is held")
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	out := &types.SetBatchHoldResponse{BatchID: id}
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		rows, _, err := s.Repo().ListForUpdate(txCtx, "Batch", scopedEntityFilter(resolved, id), 1, 0)
		if err != nil {
			return s.LogInfraError(ctx, "batch_hold.lock", err)
		}
		if len(rows) == 0 {
			return apperr.NotFound("Batch", id)
		}
		row := rows[0]
		held := cmp.Or(strings.ToLower(conv.AsString(row["status"])), batchActive) == batchOnHold
		raw, _ := row["raw_payload"].(map[string]any)
		if raw = maps.Clone(raw); raw == nil {
			raw = map[string]any{}
		}
		switch {
		case req.Hold:
			out.Status, raw["hold_reason"] = batchOnHold, reason
		case !held:
			out.Status = conv.AsString(row["status"])
			return nil
		default:
			out.Status = batchActive
			if conv.ToFloat64(row["quantity"]) <= 0 {
				out.Status = batchDepleted
			}
			delete(raw, "hold_reason")
		}
		saved, err := s.Repo().Update(txCtx, "Batch", id, map[string]any{"status": out.Status, "raw_payload": raw, "updated_at": time.Now()})
		if err != nil {
			return err
		}
		return crud.PublishUpdated(txCtx, "Batch", id, row, saved)
	})
	if err != nil {
		return nil, err
	}
	logging.LogAuditTrail(ctx, "inventory.batch.hold", "Batch", id, "set_hold",
		slog.Bool("hold", req.Hold), slog.String("status", out.Status), slog.String("reason", reason))
	return out, nil
}
