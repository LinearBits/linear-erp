package service

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/defaultwarehouse"
	"github.com/LinearBits/linear-erp/internal/pkg/inventorysettings"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	reservationStatusActive    = "active"
	reservationStatusReleased  = "released"
	reservationStatusFulfilled = "fulfilled"
)

// defaultReservationTTL bounds how long a persisted hold stays active before it is
// considered expired, for a hold made without a time (ReserveStock fills in the
// company's till hold time first). Holds carry an explicit expires_at so an offline POS can decide
// whether a reservation is still valid after reconnecting.
const defaultReservationTTL = 30 * time.Minute

// ReserveStock sets the hold a reference (the POS session) keeps on a product
// (the variant's stock for a product with variants) in a warehouse to
// req.Quantity: the first call reserves, a later call with a
// new quantity grows or shrinks the same hold, a repeat is a no-op. Available
// and reserved quantity move by the difference in the same transaction, under
// the stock-level lock. Without a warehouse the register's warehouse is used,
// else the company's default warehouse (the one a sale without a warehouse
// sells from). The response carries the hold's id.
func (s *DefaultService) ReserveStock(ctx context.Context, req types.ReserveStockRequest) (*types.ReserveStockResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ReserveStock")
	defer span.End()
	ctx = logging.WithOperation(ctx, "inventory", "ReserveStock")
	req.Normalize()

	if req.ProductID == "" || req.Quantity <= 0 || !plugincaps.StockQuantityFitsScale(req.Quantity) {
		return nil, apperr.Validation("product_id and a positive quantity with at most 4 decimals are required")
	}
	if req.ReservationID == "" {
		return nil, apperr.Validation("session_id or reservation_id is required to reserve stock")
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	if req.WarehouseID == "" {
		if req.WarehouseID, err = s.reservationWarehouseID(ctx, resolved, req.RegisterID); err != nil {
			return nil, err
		}
	}

	if req.ExpiresInMinutes <= 0 && !req.NoExpiry {
		if req.ExpiresInMinutes, err = s.companyReservationMinutes(ctx, resolved); err != nil {
			return nil, err
		}
	}

	var hold types.StockReservation
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		var holdErr error
		hold, holdErr = s.setReservationHold(txCtx, resolved, req, time.Now())
		return holdErr
	})
	if err != nil {
		return nil, logging.LogAndReturn(ctx, "inventory.reserve.failed", err)
	}
	s.invalidateHubStatsCache(ctx, resolved.TenantID, resolved.CompanyID)

	logging.DomainEvent(
		ctx, "inventory.stock_reserved",
		slog.String("product_id", req.ProductID),
		slog.String("warehouse_id", req.WarehouseID),
		slog.Float64("quantity", req.Quantity),
	)
	return &types.ReserveStockResponse{
		Success:       true,
		ReservationID: hold.ID,
		ReferenceID:   hold.ReferenceID,
		WarehouseID:   hold.WarehouseID,
		Quantity:      hold.Quantity,
		ExpiresAt:     hold.ExpiresAt,
	}, nil
}

// reservationWarehouseID is the warehouse a hold without one is placed in:
// the register's warehouse, else the company's default warehouse
// (defaultwarehouse.ID: the oldest active one), the same one a sale without
// a warehouse sells from and a receipt without one receives into, so a sale
// finds its holds.
func (s *DefaultService) reservationWarehouseID(ctx context.Context, resolved tenant.ResolvedScope, registerID string) (string, error) {
	if registerID != "" {
		reg, err := s.Repo().Get(ctx, "Register", registerID)
		if err != nil && !apperr.IsNotFound(err) {
			return "", err
		}
		if reg == nil || err != nil ||
			conv.AsString(reg["tenant_id"]) != resolved.TenantID || conv.AsString(reg["company_id"]) != resolved.CompanyID {
			return "", apperr.Validation("register " + registerID + " was not found")
		}
		if wid := conv.AsString(reg["warehouse_id"]); wid != "" {
			return wid, nil
		}
	}
	id, err := defaultwarehouse.ID(ctx, resolved.CompanyID, s.warehouses.List)
	if err != nil {
		return "", err
	}
	if id == "" {
		return "", apperr.Validation("no warehouse to reserve from: set a warehouse on the register or create one")
	}
	return id, nil
}

// setReservationHold brings the reference's hold on the product/warehouse to
// req.Quantity. It runs inside the caller's transaction.
func (s *DefaultService) setReservationHold(
	ctx context.Context,
	resolved tenant.ResolvedScope,
	req types.ReserveStockRequest,
	now time.Time,
) (types.StockReservation, error) {
	// The stock level is locked, so concurrent reservations of the product
	// serialize here and cannot both pass the availability check.
	key := reservationKey(req)
	level, err := s.lockStockLevel(ctx, resolved.TenantID, resolved.CompanyID, key)
	if err != nil {
		return types.StockReservation{}, s.LogInfraError(ctx, "reservation.lock", err)
	}
	if level == nil {
		return types.StockReservation{}, s.LogDomainError(ctx, "reservation.not_found", apperr.Validation(
			fmt.Sprintf("no stock level found for product %s in warehouse %s", req.ProductID, req.WarehouseID)))
	}
	holds, err := s.activeReservationHolds(ctx, resolved, key, req.ReservationID)
	if err != nil {
		return types.StockReservation{}, s.LogInfraError(ctx, "reservation.hold_lookup", err)
	}
	if err := refuseStandingHolds(holds, req.NoExpiry); err != nil {
		return types.StockReservation{}, err
	}
	var held float64
	for i := range holds {
		held += holds[i].Quantity
	}

	// release is what moves from reserved back to available: negative when
	// the hold grows.
	var release float64
	switch delta := req.Quantity - held; {
	case delta > 1e-9:
		// The same tolerance: growing a 0.7 hold to 0.8 needs 0.1, not 0.1
		// plus the float remainder of 0.8 - 0.7.
		if level.QuantityAvailable+1e-9 < delta {
			return types.StockReservation{}, s.LogDomainError(ctx, "reservation.insufficient_stock", apperr.InsufficientStock(
				fmt.Sprintf("insufficient available stock: have %s, need %s", plainQuantity(level.QuantityAvailable), plainQuantity(delta))))
		}
		release = -delta
	case delta < -1e-9:
		release = math.Min(-delta, level.QuantityReserved)
	default:
		if len(holds) > 0 {
			return holds[0], nil
		}
	}
	if _, err := s.applyStockLevelDelta(ctx, resolved.TenantID, resolved.CompanyID, key, 0, release, level); err != nil {
		return types.StockReservation{}, s.LogInfraError(ctx, "reservation.update", err)
	}

	var expiresAt *time.Time
	if !req.NoExpiry {
		at := now.Add(reservationTTL(req.ExpiresInMinutes))
		expiresAt = &at
	}
	internal := withReservationInternalWrite(ctx)
	if len(holds) == 0 {
		hold := types.StockReservation{
			BaseModel:   types.NewBaseModel(resolved.TenantID, resolved.CompanyID),
			ProductID:   req.ProductID,
			VariantID:   req.VariantID,
			WarehouseID: req.WarehouseID,
			Quantity:    req.Quantity,
			Status:      reservationStatusActive,
			Reason:      req.Reason,
			ReferenceID: req.ReservationID,
			ExpiresAt:   expiresAt,
		}
		if _, err := s.reservations.CreateTyped(internal, hold); err != nil {
			return types.StockReservation{}, s.LogInfraError(ctx, "reservation.persist", err)
		}
		return hold, nil
	}
	hold := holds[0]
	hold.Quantity = req.Quantity
	hold.ExpiresAt = expiresAt
	hold.UpdatedAt = now
	if _, err := s.reservations.UpdateTyped(internal, hold.ID, hold); err != nil {
		return types.StockReservation{}, s.LogInfraError(ctx, "reservation.persist", err)
	}
	// One hold per reference and product/warehouse; fold any others into it.
	for i := 1; i < len(holds); i++ {
		holds[i].Status = reservationStatusReleased
		holds[i].ReleasedAt = &now
		holds[i].UpdatedAt = now
		if _, err := s.reservations.UpdateTyped(internal, holds[i].ID, holds[i]); err != nil {
			return types.StockReservation{}, s.LogInfraError(ctx, "reservation.persist", err)
		}
	}
	return hold, nil
}

// reservationKey is the stock row a hold request reserves.
func reservationKey(req types.ReserveStockRequest) types.StockKey {
	return types.StockKey{ProductID: req.ProductID, VariantID: req.VariantID, WarehouseID: req.WarehouseID}
}

// ReleaseStockReservation returns up to req.Quantity of a hold to available
// stock and marks what it frees released. req.ReservationID is the hold id
// ReserveStock returned, or the reference the hold was placed under.
func (s *DefaultService) ReleaseStockReservation(
	ctx context.Context,
	req types.ReserveStockRequest,
) (*types.ReserveStockResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ReleaseStockReservation")
	defer span.End()
	ctx = logging.WithOperation(ctx, "inventory", "ReleaseStockReservation")
	req.Normalize()

	if req.ProductID == "" || req.WarehouseID == "" || req.Quantity <= 0 || !plugincaps.StockQuantityFitsScale(req.Quantity) {
		return nil, apperr.Validation("product_id, warehouse_id, and a positive quantity with at most 4 decimals are required")
	}
	// Without the hold's id a release would free whichever holds come first,
	// i.e. another cart's reserved stock.
	if req.ReservationID == "" {
		return nil, apperr.Validation("reservation_id is required to release a reservation")
	}

	if err := s.releaseReservation(ctx, req); err != nil {
		return nil, logging.LogAndReturn(ctx, "inventory.release_reservation.failed", err)
	}

	logging.DomainEvent(
		ctx, "inventory.stock_reservation_released",
		slog.String("product_id", req.ProductID),
		slog.String("warehouse_id", req.WarehouseID),
		slog.Float64("quantity", req.Quantity),
	)
	return &types.ReserveStockResponse{Success: true, ReservationID: req.ReservationID}, nil
}

// releaseReservation frees what the matching active holds carry, up to
// req.Quantity, under the stock-level lock: an unknown or already-released
// reservation frees nothing.
func (s *DefaultService) releaseReservation(ctx context.Context, req types.ReserveStockRequest) error {
	now := time.Now()
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return err
	}
	key := reservationKey(req)
	return s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		level, err := s.lockStockLevel(txCtx, resolved.TenantID, resolved.CompanyID, key)
		if err != nil {
			return s.LogInfraError(txCtx, "reservation.lock", err)
		}
		if level == nil {
			return s.LogDomainError(txCtx, "reservation.not_found", apperr.Validation(
				fmt.Sprintf("no stock level found for product %s in warehouse %s", req.ProductID, req.WarehouseID)))
		}
		holds, err := s.reservationHoldsByIDOrReference(txCtx, resolved, key, req.ReservationID)
		if err != nil {
			return s.LogInfraError(txCtx, "reservation.release_lookup", err)
		}
		if err := refuseStandingHolds(holds, req.NoExpiry); err != nil {
			return err
		}
		var held float64
		for i := range holds {
			held += holds[i].Quantity
		}
		releaseQty := math.Min(math.Min(req.Quantity, held), level.QuantityReserved)
		if releaseQty <= 0 {
			return nil
		}
		if _, err := s.applyStockLevelDelta(txCtx, resolved.TenantID, resolved.CompanyID, key, 0, releaseQty, level); err != nil {
			return s.LogInfraError(txCtx, "reservation.update", err)
		}
		if err := s.settleReservationHolds(txCtx, holds, releaseQty, reservationStatusReleased, now); err != nil {
			return s.LogInfraError(txCtx, "reservation.release_persist", err)
		}
		return nil
	})
}

// refuseStandingHolds keeps a till's reserve and release (which always hold
// for minutes) off the holds without an expiry: a draft stock transfer's,
// which only its ship, cancel or delete may change (standing true).
func refuseStandingHolds(holds []types.StockReservation, standing bool) error {
	if standing {
		return nil
	}
	for i := range holds {
		if holds[i].ExpiresAt == nil {
			return apperr.Forbidden("this stock is set aside by a stock transfer: ship, cancel or delete the transfer instead")
		}
	}
	return nil
}

// reservationHoldsByIDOrReference returns the active hold on key whose id is
// reservationID, else the active holds on key placed under that reference.
func (s *DefaultService) reservationHoldsByIDOrReference(
	ctx context.Context,
	resolved tenant.ResolvedScope,
	key types.StockKey,
	reservationID string,
) ([]types.StockReservation, error) {
	if reservationID == "" {
		// Nothing names a hold: another reference's holds are not released.
		return nil, nil
	}
	byID, _, err := s.reservations.ListTyped(ctx, map[string]any{
		"id":           reservationID,
		"status":       reservationStatusActive,
		"product_id":   key.ProductID,
		"warehouse_id": key.WarehouseID,
		"tenant_id":    resolved.TenantID,
		"company_id":   resolved.CompanyID,
	}, 1, 0)
	if err != nil {
		return nil, err
	}
	if len(byID) > 0 && byID[0].VariantID == key.VariantID {
		return byID, nil
	}
	return s.activeReservationHolds(ctx, resolved, key, reservationID)
}

// consumeReservationHolds hands a stock decrement the active holds its
// reservation reference placed on the product/warehouse (a POS sale selling
// what its cart tab reserved), then the other holds of the same POS session
// (its other tabs): up to the decremented quantity leaves quantity_reserved
// and those holds are marked fulfilled, so a cashier's own holds never block
// their sale of the last units. level is the stock row the mutation holds
// locked; it returns the reserved quantity the decrement frees, which the
// caller moves with the decrement. The lines' queued writes are sent before
// the holds are locked.
func (s *DefaultService) consumeReservationHolds(
	ctx context.Context,
	resolved tenant.ResolvedScope,
	cmd stockMutationCommand,
	level *types.StockLevel,
	writes *stockWrites,
	now time.Time,
) (float64, error) {
	if cmd.ReservationRef == "" || cmd.Delta >= 0 || level == nil || level.QuantityReserved <= 0 || s.reservations == nil {
		return 0, nil
	}
	holds, err := s.sessionReservationHolds(ctx, resolved, cmd.key(), cmd.ReservationRef)
	if err != nil {
		return 0, fmt.Errorf("load reservation holds for %s: %w", cmd.ProductID, err)
	}
	var held float64
	for i := range holds {
		held += holds[i].Quantity
	}
	take := math.Min(math.Min(-cmd.Delta, held), level.QuantityReserved)
	if take <= 0 {
		return 0, nil
	}
	if err := writes.send(ctx); err != nil {
		return 0, err
	}
	return take, s.settleReservationHolds(ctx, holds, take, reservationStatusFulfilled, now)
}

// sessionReservationHolds returns the active holds on key placed under
// reference, then those of the other tabs of reference's POS session, each
// group oldest first.
func (s *DefaultService) sessionReservationHolds(
	ctx context.Context,
	resolved tenant.ResolvedScope,
	key types.StockKey,
	reference string,
) ([]types.StockReservation, error) {
	all, err := s.activeReservationHolds(ctx, resolved, key, "")
	if err != nil {
		return nil, err
	}
	session := plugincaps.POSHoldSession(reference)
	var own, others []types.StockReservation
	for _, h := range all {
		switch {
		case h.ReferenceID == reference:
			own = append(own, h)
		case session != "" && plugincaps.POSHoldSession(h.ReferenceID) == session:
			others = append(others, h)
		}
	}
	return append(own, others...), nil
}

// activeReservationHolds returns the active holds a reference placed on the
// stock row key (every reference's when reference is empty), oldest first.
func (s *DefaultService) activeReservationHolds(
	ctx context.Context,
	resolved tenant.ResolvedScope,
	key types.StockKey,
	reference string,
) ([]types.StockReservation, error) {
	filters := map[string]any{
		"status":       reservationStatusActive,
		"product_id":   key.ProductID,
		"warehouse_id": key.WarehouseID,
		"tenant_id":    resolved.TenantID,
		"company_id":   resolved.CompanyID,
	}
	if reference != "" {
		filters["reference_id"] = reference
	}
	var out []types.StockReservation
	const pageSize = 200
	for offset := int32(0); ; offset += pageSize {
		page, _, err := s.reservations.ListTyped(ctx, filters, pageSize, offset)
		if err != nil {
			return nil, err
		}
		for i := range page {
			if page[i].VariantID == key.VariantID {
				out = append(out, page[i])
			}
		}
		if len(page) < pageSize {
			break
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

// companyReservationMinutes is how long the company's till carts hold stock
// (inventory setting reservation_minutes, 15 unless saved).
func (s *DefaultService) companyReservationMinutes(ctx context.Context, resolved tenant.ResolvedScope) (int, error) {
	settings, err := inventorysettings.ReadInventory(ctx, s.deps.CRUD, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return 0, fmt.Errorf("read the company's reservation time: %w", err)
	}
	return settings.ReservationMinutes, nil
}

// maxReservationTTL caps a client-requested hold lifetime so a hold cannot be
// made effectively permanent.
const maxReservationTTL = 24 * time.Hour

func reservationTTL(minutes int) time.Duration {
	ttl := defaultReservationTTL
	if minutes > 0 {
		ttl = time.Duration(minutes) * time.Minute
	}
	return min(ttl, maxReservationTTL)
}

// settleReservationHolds takes qty from the given holds in order: a hold fully
// covered gets status (released, or fulfilled when a sale consumed it), a
// partly covered one keeps the rest active. The sale was judged itself, so a
// rule on holds is not asked about the ones it uses up.
func (s *DefaultService) settleReservationHolds(
	ctx context.Context,
	holds []types.StockReservation,
	qty float64,
	status string,
	now time.Time,
) error {
	write, usedUp := withReservationInternalWrite(ctx), status == reservationStatusFulfilled
	if usedUp {
		write = crud.WithOwnRecordEvent(write)
	}
	remaining := qty
	for i := range holds {
		if remaining <= 0 {
			break
		}
		hold := &holds[i]
		var before map[string]any
		if usedUp {
			var err error
			before, err = conv.ToSingleMap(*hold)
			if err != nil {
				return err
			}
		}
		take := math.Min(hold.Quantity, remaining)
		remaining = money.Round(remaining-take, money.MaxDecimals)
		hold.UpdatedAt = now
		left := money.Round(hold.Quantity-take, money.MaxDecimals)
		if left > 0 {
			hold.Quantity = left
		} else {
			hold.Status = status
			hold.ReleasedAt = &now
		}
		after, err := conv.ToSingleMap(*hold)
		if err != nil {
			return err
		}
		saved, err := s.reservations.Update(write, hold.ID, after)
		if err != nil {
			return err
		}
		if !usedUp {
			continue
		}
		if err := crud.PublishUpdated(rulehooks.Settled(ctx), "StockReservation", hold.ID, before, saved); err != nil {
			return err
		}
	}
	return nil
}
