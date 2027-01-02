package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A stock assembly makes a product kept in stock out of its parts (its "Made
// of" list): the parts leave the warehouse at their average cost and the
// finished units enter it at what the parts cost, in one transaction. Undoing
// moves both back. Bundles are not made: their parts leave when they are sold.
const (
	assemblyUse    = "assembly_use"
	assemblyMake   = "assembly_make"
	assemblyUnmake = "assembly_unmake"
	assemblyReturn = "assembly_return"

	assemblyReference     = "stock_assembly"
	assemblyUndoReference = "stock_assembly_undo"

	// serialRetired is a unit built into another product. An adjustment cannot
	// find it again, as it can one written off; undoing the assembly can.
	serialRetired = "retired"
)

var assemblyMovements = map[string]bool{
	assemblyUse: true, assemblyMake: true, assemblyUnmake: true, assemblyReturn: true,
}

// MakeItems makes a quantity of a product from its parts.
func (s *DefaultService) MakeItems(ctx context.Context, req types.MakeItemsRequest) (*types.MadeItems, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.MakeItems")
	defer span.End()
	ctx = s.ContextWithOp(ctx, "MakeItems")
	id, err := clientDocumentID(req.ID)
	if err != nil {
		return nil, err
	}
	resolved, err := s.assemblyScope(ctx)
	if err != nil {
		return nil, err
	}
	finished := &trackedMove{
		productID: strings.TrimSpace(req.ProductID), variantID: strings.TrimSpace(req.VariantID),
		warehouseID: strings.TrimSpace(req.WarehouseID), delta: req.Quantity,
		serials: req.SerialNumbers, batchNumber: req.BatchNumber, expiryDate: req.ExpiryDate,
	}
	if err := checkAssembly(finished); err != nil {
		return nil, err
	}
	var out *types.MadeItems
	err = db.WithReadCommittedTx(ctx, s.txMgr, func(txCtx context.Context, _ db.Tx) error {
		tx := db.TxFromContext(txCtx)
		if tx == nil {
			return apperr.Internal("making items needs a database transaction", nil)
		}
		// A retry waits here for the first attempt, then answers with it.
		if err := lockStockReferences(txCtx, resolved.TenantID, []stockMutationCommand{{ReferenceType: assemblyReference, ReferenceID: id}}); err != nil {
			return err
		}
		if out, err = loadAssembly(txCtx, tx, resolved, id); err != nil || out != nil {
			if out != nil && out.WarehouseID != finished.warehouseID {
				return apperr.Conflict("this id was used for items made in another warehouse")
			}
			return err
		}
		if out, err = s.makeItems(txCtx, tx, resolved, id, finished, req); err != nil {
			return err
		}
		s.auditAssembly(txCtx, resolved, out, "make_items")
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.invalidateHubStatsCache(ctx, resolved.TenantID, resolved.CompanyID)
	s.hideAssemblyCosts(ctx, out)
	return out, nil
}

func checkAssembly(m *trackedMove) error {
	switch {
	case m.productID == "" || m.warehouseID == "":
		return apperr.Validation("product_id and warehouse_id are required")
	case !(m.delta > 0) || math.IsInf(m.delta, 0):
		return apperr.Validation("enter how many to make")
	case !plugincaps.StockQuantityFitsScale(m.delta):
		return apperr.Validation("the quantity to make can have at most four decimal places")
	}
	return nil
}

// assemblyScope is the caller's company. A role that may not adjust stock may
// not turn it into other stock either.
func (s *DefaultService) assemblyScope(ctx context.Context) (tenant.ResolvedScope, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return resolved, err
	}
	if resolved.TenantID == "" || resolved.CompanyID == "" {
		return resolved, apperr.BadRequest("company scope is required: select a company first")
	}
	if s.auth == nil {
		return resolved, nil
	}
	limits, err := s.auth.CheckPermissionWithLimits(ctx, "stocklevel", plugincaps.ActionEdit)
	if err != nil {
		return resolved, err
	}
	if !limits.CanAdjustStock {
		return resolved, apperr.Forbidden("Your role does not let you change stock, so you cannot make items or undo them.")
	}
	return resolved, nil
}

func (s *DefaultService) makeItems(
	ctx context.Context, tx pgx.Tx, resolved tenant.ResolvedScope, id string, finished *trackedMove, req types.MakeItemsRequest,
) (*types.MadeItems, error) {
	list, err := s.assemblyParts(ctx, resolved, finished.productID, finished.variantID)
	if err != nil {
		return nil, err
	}
	tracking, err := s.checkTrackedSelection(ctx, finished)
	if err != nil {
		return nil, err
	}
	parts, err := assemblyLines(list, finished, req.Parts)
	if err != nil {
		return nil, err
	}
	made := types.StockUpdateItem{
		ProductID: finished.productID, VariantID: finished.variantID, WarehouseID: finished.warehouseID, QuantityChange: finished.delta,
		MovementType: assemblyMake, UnitCostProvided: true, SerialNumbers: finished.serials, Batches: finished.batches(),
	}
	locked, err := s.lockAssembly(ctx, resolved, assemblyReference, id, append(parts[:len(parts):len(parts)], made))
	if err != nil {
		return nil, err
	}
	name := locked.names[len(parts)]
	if err := checkPartsOnHand(name, finished.delta, parts, locked); err != nil {
		return nil, err
	}
	picks, err := s.PickBatches(ctx, parts)
	if err != nil {
		return nil, err
	}
	for i := range parts {
		parts[i].Batches = picks[i]
	}
	before, err := s.averageUnitCost(ctx, finished.productID, finished.variantID)
	if err != nil {
		return nil, err
	}
	number, err := s.docNumber(ctx, resolved.TenantID, resolved.CompanyID, assemblyReference, "MAKE")
	if err != nil {
		return nil, err
	}

	now := time.Now()
	move := types.AtomicStockUpdateRequest{
		TenantID: resolved.TenantID, CompanyID: resolved.CompanyID,
		ReferenceType: assemblyReference, ReferenceID: id, ReferenceNumber: number,
	}
	move.Items, move.Reason = parts, fmt.Sprintf("Used to make %s %s", plainQuantity(finished.delta), name)
	total, err := s.moveAssembly(ctx, move)
	if err != nil {
		return nil, err
	}
	made.UnitCost = money.Round(total/finished.delta, money.MaxDecimals)
	move.Items, move.Reason = []types.StockUpdateItem{made}, "Made from parts"
	if _, err := s.moveAssembly(ctx, move); err != nil {
		return nil, err
	}
	for _, part := range parts {
		if len(part.SerialNumbers) == 0 {
			continue
		}
		if err := s.takeSerials(ctx, resolved, stockLineMove(part), serialRetired, now); err != nil {
			return nil, err
		}
	}
	if tracking.serial {
		if err := s.putSerials(ctx, resolved, *finished, "", "Made "+number, now); err != nil {
			return nil, err
		}
	}
	decimals, err := plugincaps.CompanyDecimals(ctx, s.deps.CRUD, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	finishedValue := money.Round(finished.delta*made.UnitCost, decimals)
	if err := s.postAssemblyJournal(ctx, resolved, assemblyJournal{
		key: "stock-assembly:" + id, reference: assemblyReference, id: id, number: number,
		description: fmt.Sprintf("Made %s %s (%s)", plainQuantity(finished.delta), name, number),
		warehouseID: finished.warehouseID,
		parts:       parts, partsValue: total, finished: finished.productID, finishedValue: finishedValue, made: true,
	}); err != nil {
		return nil, err
	}

	out := &types.MadeItems{
		ID: id, Number: number, ProductID: finished.productID, VariantID: finished.variantID, Name: name,
		WarehouseID: finished.warehouseID, WarehouseName: locked.warehouse, Quantity: finished.delta, Status: types.MadeItemsMade,
		UnitCost: &made.UnitCost, TotalCost: &total, SerialNumbers: emptyIfNil(finished.serials),
		BatchNumber: finished.batchNumber, ExpiryDate: finished.expiryDate, Notes: strings.TrimSpace(req.Notes), MadeAt: now,
		Parts: make([]types.MadeItemsPart, len(parts)),
	}
	for i, part := range parts {
		out.Parts[i] = types.MadeItemsPart{
			ProductID: part.ProductID, VariantID: part.VariantID, Name: locked.names[i], Quantity: -part.QuantityChange,
			UnitCost: &parts[i].UnitCost, SerialNumbers: emptyIfNil(part.SerialNumbers), Batches: emptyIfNil(part.Batches),
		}
	}
	return out, saveAssembly(ctx, tx, resolved, out, before)
}

// assemblyParts is what the product, or its variant, is made of, or why it
// cannot be made ahead.
func (s *DefaultService) assemblyParts(ctx context.Context, resolved tenant.ResolvedScope, productID, variantID string) (plugincaps.ProductParts, error) {
	product, err := s.productSnapshot(ctx, productID)
	if err != nil {
		return plugincaps.ProductParts{}, err
	}
	lists, err := s.productParts(ctx, resolved.TenantID, resolved.CompanyID, []string{productID})
	if err != nil {
		return plugincaps.ProductParts{}, s.LogInfraError(ctx, "assembly.parts", err)
	}
	list, _ := lists.Of(productID, variantID)
	switch {
	case list.Bundle:
		return list, apperr.Validation(product.Name + " is a bundle: its parts leave stock when it is sold, so there is nothing to make ahead")
	case !product.TrackInventory:
		return list, apperr.Validation(product.Name + " is not kept in stock, so it cannot be made ahead")
	case product.HasVariants && variantID == "":
		return list, apperr.Validation(product.Name + " comes in sizes or colors: choose which one to make")
	case len(list.Parts) == 0:
		return list, apperr.Validation(product.Name + " has no parts yet: open the product and fill in what it is made of")
	}
	return list, nil
}

// assemblyLines are the stock lines of the parts the finished quantity takes.
func assemblyLines(list plugincaps.ProductParts, finished *trackedMove, chosen []types.MakeItemsPart) ([]types.StockUpdateItem, error) {
	serials := map[stockItem][]string{}
	for _, part := range chosen {
		item := stockItem{strings.TrimSpace(part.ProductID), strings.TrimSpace(part.VariantID)}
		serials[item] = append(serials[item], part.SerialNumbers...)
	}
	lines := make([]types.StockUpdateItem, len(list.Parts))
	for i, part := range list.Parts {
		if part.Unusable != "" {
			return nil, apperr.Validation(fmt.Sprintf("%s cannot be made: its part %s %s", list.Name, part.Name, part.Unusable))
		}
		needed := money.Round(part.Quantity*finished.delta, money.MaxDecimals)
		if needed <= 0 {
			return nil, apperr.Validation("too little of " + part.Name + " would be used to take it from stock: make more at once")
		}
		lines[i] = types.StockUpdateItem{
			ProductID: part.ProductID, VariantID: part.VariantID, WarehouseID: finished.warehouseID,
			QuantityChange: -needed, MovementType: assemblyUse,
		}
		if !part.Tracking.Serial {
			continue
		}
		sel := plugincaps.TrackedSelection{Serials: serials[stockItem{part.ProductID, part.VariantID}], Quantity: needed}
		if err := plugincaps.ValidateTrackedSelection(plugincaps.TrackingFlags{Serial: true, Name: part.Name}, &sel,
			plugincaps.TrackingValidateOptions{Exclusive: true}); err != nil {
			return nil, err
		}
		lines[i].SerialNumbers = sel.Serials
	}
	return lines, nil
}

// lockedAssembly is the stock an assembly moves, locked: the warehouse's
// level and the name of each line.
type lockedAssembly struct {
	warehouse string
	levels    []float64
	names     []string
}

// lockAssembly takes the locks of every line at once, in the order each stock
// move takes them, as the two moves that follow would each lock only theirs:
// serial numbers first, as a sale does.
func (s *DefaultService) lockAssembly(
	ctx context.Context, resolved tenant.ResolvedScope, reference, id string, lines []types.StockUpdateItem,
) (*lockedAssembly, error) {
	cmds, err := stockMutationCommands(types.AtomicStockUpdateRequest{Items: lines, ReferenceType: reference, ReferenceID: id})
	if err != nil {
		return nil, err
	}
	out := &lockedAssembly{}
	if out.warehouse, err = s.ownedWarehouseName(ctx, resolved.TenantID, resolved.CompanyID, lines[0].WarehouseID); err != nil {
		return nil, err
	}
	names, err := s.stockProductNames(ctx, cmds)
	if err != nil {
		return nil, err
	}
	var serials []string
	for _, cmd := range cmds {
		serials = append(serials, cmd.SerialNumbers...)
	}
	if _, err := s.lockSerials(ctx, resolved, serials); err != nil {
		return nil, err
	}
	levels, err := s.batchLockStockLevels(ctx, resolved.TenantID, resolved.CompanyID, cmds)
	if err != nil {
		return nil, err
	}
	if err := lockStockProductValuations(ctx, resolved.TenantID, cmds, false); err != nil {
		return nil, err
	}
	if err := lockStockCostBases(ctx, resolved.TenantID, cmds); err != nil {
		return nil, err
	}
	for _, cmd := range cmds {
		out.names = append(out.names, stockMovementItemName(names, cmd))
		onHand := 0.0
		if level := levels[cmd.key()]; level != nil {
			onHand = level.QuantityOnHand
		}
		out.levels = append(out.levels, onHand)
	}
	return out, nil
}

// checkPartsOnHand refuses to use parts the warehouse does not have, also when
// the part may be sold below zero: what is not there has no cost to pass on.
func checkPartsOnHand(name string, quantity float64, parts []types.StockUpdateItem, locked *lockedAssembly) error {
	var short []string
	for i, part := range parts {
		if locked.levels[i]+part.QuantityChange < -trackingEpsilon {
			short = append(short, fmt.Sprintf("%s: %s needed, %s there", locked.names[i], plainQuantity(-part.QuantityChange), plainQuantity(math.Max(locked.levels[i], 0))))
		}
	}
	if len(short) == 0 {
		return nil
	}
	return apperr.InsufficientStock(fmt.Sprintf("Not enough parts in %s to make %s %s. %s.", locked.warehouse, plainQuantity(quantity), name, strings.Join(short, "; ")))
}

// moveAssembly moves one side of an assembly, writes the cost each line moved
// at back to it and returns their value.
func (s *DefaultService) moveAssembly(ctx context.Context, move types.AtomicStockUpdateRequest) (float64, error) {
	moved, err := s.AtomicStockUpdate(ctx, move)
	if err != nil {
		return 0, err
	}
	costs := make(map[stockItem]float64, len(moved.UpdatedItems))
	for _, item := range moved.UpdatedItems {
		costs[stockItem{item.ProductID, item.VariantID}] = item.UnitCost
	}
	var value float64
	for i, line := range move.Items {
		cost, ok := costs[stockItem{line.ProductID, line.VariantID}]
		if !ok {
			return 0, apperr.Validation("a part or the finished item is no longer kept in stock, so its stock cannot be moved")
		}
		move.Items[i].UnitCost = cost
		value += math.Abs(line.QuantityChange) * cost
	}
	return money.Round(value, money.MaxDecimals), nil
}

func stockLineMove(line types.StockUpdateItem) trackedMove {
	return trackedMove{productID: line.ProductID, variantID: line.VariantID, warehouseID: line.WarehouseID, delta: line.QuantityChange, serials: line.SerialNumbers}
}

type assemblyJournal struct {
	key, reference, id, number, description string
	warehouseID                             string
	parts                                   []types.StockUpdateItem
	partsValue                              float64
	finished                                string
	finishedValue                           float64
	made                                    bool
}

// postAssemblyJournal moves the value between the inventory accounts of the
// parts and of the finished item, and is refused in a closed period. When they
// are the same account nothing changes in the books, and finance records no
// entry. A difference (an undone item whose average cost changed since it was
// made) is an inventory adjustment.
func (s *DefaultService) postAssemblyJournal(ctx context.Context, resolved tenant.ResolvedScope, j assemblyJournal) error {
	if s.finance == nil {
		return nil
	}
	values := make([]plugincaps.ProductValue, len(j.parts))
	ids := []string{j.finished}
	for i, part := range j.parts {
		values[i] = plugincaps.ProductValue{ProductID: part.ProductID, Value: math.Abs(part.QuantityChange) * part.UnitCost}
		ids = append(ids, part.ProductID)
	}
	accounts, err := plugincaps.InventoryAccounts(ctx, s.deps.CRUD, resolved.TenantID, resolved.CompanyID, ids)
	if err != nil {
		return fmt.Errorf("classify assembled products: %w", err)
	}
	decimals, err := plugincaps.CompanyDecimals(ctx, s.deps.CRUD, resolved.CompanyID)
	if err != nil {
		return err
	}
	parts, finished := money.Round(j.partsValue, decimals), money.Round(j.finishedValue, decimals)
	lines := plugincaps.InventoryJournalLines([]plugincaps.ProductValue{{ProductID: j.finished, Value: finished}}, accounts, finished, decimals, j.made, j.description)
	lines = append(lines, plugincaps.InventoryJournalLines(values, accounts, parts, decimals, !j.made, j.description)...)
	// Balance any rounding/costing difference: made debits finished and credits
	// parts (imbalance = finished - parts), while undo reverses both sides.
	imbalance := money.Round(finished-parts, decimals)
	if !j.made {
		imbalance = money.Round(parts-finished, decimals)
	}
	switch {
	case imbalance > 0:
		lines = append(lines, plugincaps.JournalLine{AccountID: inventoryAdjustmentAccount, Credit: imbalance, Description: j.description})
	case imbalance < 0:
		lines = append(lines, plugincaps.JournalLine{AccountID: inventoryAdjustmentAccount, Debit: -imbalance, Description: j.description})
	}
	_, err = plugincaps.PostJournalSideEffect(ctx, s.finance, plugincaps.JournalSideEffectConfig{
		CompanyID: resolved.CompanyID, Description: j.description, DedupeKey: j.key,
		ReferenceType: j.reference, ReferenceID: j.id, ReferenceNumber: j.number, Lines: lines,
		CostSource: plugincaps.CostSource{WarehouseID: j.warehouseID},
	})
	return err
}

func saveAssembly(ctx context.Context, tx pgx.Tx, resolved tenant.ResolvedScope, made *types.MadeItems, previousCost float64) error {
	serials, err := json.Marshal(made.SerialNumbers)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO stock_assemblies (id, tenant_id, company_id, assembly_number, product_id, product_variant_id, product_name,
			warehouse_id, quantity, unit_cost, total_cost, previous_unit_cost, serial_numbers, batch_number, expiry_date, notes, made_at, made_by_id)
		VALUES ($1, $2::uuid, $3, $4, $5, NULLIF($6, ''), $7, $8, $9, $10, $11, $12, $13::jsonb, NULLIF($14, ''), NULLIF($15, '')::date, NULLIF($16, ''), $17, NULLIF($18, ''))`,
		made.ID, resolved.TenantID, resolved.CompanyID, made.Number, made.ProductID, made.VariantID, made.Name,
		made.WarehouseID, made.Quantity, *made.UnitCost, *made.TotalCost, previousCost, string(serials), made.BatchNumber, made.ExpiryDate, made.Notes,
		made.MadeAt, tenant.FromContext(ctx).UserID); err != nil {
		return fmt.Errorf("record made items: %w", err)
	}
	batch := &pgx.Batch{}
	for i, part := range made.Parts {
		serials, err := json.Marshal(part.SerialNumbers)
		if err != nil {
			return err
		}
		batches, err := json.Marshal(part.Batches)
		if err != nil {
			return err
		}
		batch.Queue(`INSERT INTO stock_assembly_lines (tenant_id, company_id, assembly_id, product_id, product_variant_id, product_name,
				quantity, unit_cost, serial_numbers, batches, sort_order)
			VALUES ($1::uuid, $2, $3, $4, NULLIF($5, ''), $6, $7, $8, $9::jsonb, $10::jsonb, $11)`,
			resolved.TenantID, resolved.CompanyID, made.ID, part.ProductID, part.VariantID, part.Name, part.Quantity, *part.UnitCost,
			string(serials), string(batches), i)
	}
	if err := db.ExecBatch(ctx, tx, batch); err != nil {
		return fmt.Errorf("record used parts: %w", err)
	}
	return nil
}

func (s *DefaultService) auditAssembly(ctx context.Context, resolved tenant.ResolvedScope, made *types.MadeItems, action string) {
	if s.deps.Audit == nil {
		return
	}
	s.deps.Audit.WriteEntry(ctx, audit.Entry{
		TenantID: resolved.TenantID, CompanyID: resolved.CompanyID,
		EntityType: "StockAssembly", EntityID: made.ID, Action: action, Timestamp: time.Now(),
		Metadata: map[string]any{
			"number": made.Number, "product_id": made.ProductID, "variant_id": made.VariantID, "name": made.Name,
			"warehouse_id": made.WarehouseID, "quantity": made.Quantity, "total_cost": *made.TotalCost, "reason": made.UndoReason,
		},
	})
}

func emptyIfNil[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}
