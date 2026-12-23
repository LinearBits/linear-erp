package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/journalpost"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// DefaultService is the production implementation of the inventory [Service].
type DefaultService struct {
	deps pluginkit.ServiceDeps
	*crud.CompositeService
	warehouses       *crud.BaseService[types.Warehouse]
	stockLevels      *crud.BaseService[types.StockLevel]
	movements        *crud.BaseService[types.StockMovement]
	adjustments      *crud.BaseService[types.StockAdjustment]
	goodsReceipts    *crud.BaseService[types.GoodsReceipt]
	serialNumbers    *crud.BaseService[types.SerialNumber]
	reservations     *crud.BaseService[types.StockReservation]
	stockTransfers   *crud.CompositeService
	stockCounts      *crud.CompositeService
	batches          *crud.CompositeService
	warehouseLevels  crud.Service
	txMgr            db.TxManager
	catalogSnap      plugincaps.CatalogProductSnapshotPort
	catalogLookup    plugincaps.CatalogLookupPort
	purchasingLookup plugincaps.PurchasingLookupPort
	valuation        *InventoryValuationEngine
	landedCost       *LandedCostEngine
	landedCosts      *crud.BaseService[landedCostRecord]
	transferItems    *crud.CompositeService
	countItems       *crud.CompositeService
	finance          plugincaps.FinancePostPort
	financeLookup    plugincaps.FinanceLookupPort
	auth             plugincaps.AuthorizationPort
	// adjustmentNumber allocates the next ADJ number of a company.
	adjustmentNumber func(ctx context.Context, tenantID, companyID string) (string, error)
	// docNumber allocates a company's next number of a document series
	// (SC-000001 for stock counts, TR-000001 for transfers).
	docNumber func(ctx context.Context, tenantID, companyID, series, prefix string) (string, error)
}

// NewService constructs an inventory [DefaultService].
func NewService(deps pluginkit.ServiceDeps) Service {
	repo := deps.CRUD
	catalogSnap := pluginkit.CatalogProductSnapshotFromRegistry(deps.Registry)
	txMgr := deps.TxMgr

	cs := crud.NewEntityService("Inventory", "inventory", deps)

	warehouseCfg := crud.EntityConfigWithNormalizers(
		"Warehouse", "inventory", NormalizeWarehouseCreate, NormalizeWarehouseUpdate,
	)
	warehouseCfg.EnableRevision = true
	// An archived warehouse drops out of the ownership check every stock
	// mutation makes, and an inactive or deleted one out of every warehouse
	// picker: stock left in it, or on its way in or out, could no longer be
	// sold, moved, received or counted. The refusal rolls the change back.
	warehouseCfg.AfterLifecycle = func(ctx context.Context, id, action string, _ map[string]any) error {
		if action != crud.LifecycleArchive {
			return nil
		}
		return refuseWarehouseInUse(ctx, repo, id, "archiving")
	}
	warehouseCfg.BeforeUpdate = func(ctx context.Context, id string, data map[string]any) error {
		if active, ok := data["is_active"].(bool); ok && !active {
			return refuseWarehouseInUse(ctx, repo, id, "deactivating")
		}
		return nil
	}
	warehouseCfg.BeforeDelete = func(ctx context.Context, id string) error {
		return refuseWarehouseInUse(ctx, repo, id, "deleting")
	}
	warehouseCfg.Validators = []crud.Validator{
		crud.TagValidator{Tags: map[string]string{
			"name": "required",
			"code": "required",
		}},
	}
	warehouseCS := crud.NewCompositeServiceFromDeps(warehouseCfg, deps)

	// On-hand quantity and the movement log are written only by stock
	// transactions. A generic save cannot invent either.
	stockLevelCS := crud.NewCompositeServiceFromDeps(crud.EntityConfig{
		EntityName:     "StockLevel",
		Module:         "inventory",
		EnableRevision: true,
		NoArchivable:   true,
		NoVoidable:     true,
		Validators: []crud.Validator{
			crud.TagValidator{Tags: map[string]string{
				"product_id":       "required",
				"warehouse_id":     "required",
				"quantity_on_hand": "required",
			}},
		},
		BeforeCreate: receiptOwnedCreateHook("stock levels"),
		BeforeUpdate: func(context.Context, string, map[string]any) error {
			return apperr.Validation("on-hand quantity is posted by stock transactions and cannot be edited")
		},
		BeforeDelete: receiptOwnedDeleteHook("stock levels"),
	}, deps)

	movementCS := crud.NewCompositeServiceFromDeps(crud.EntityConfig{
		EntityName:   "StockMovement",
		Module:       "inventory",
		NoArchivable: true,
		NoVoidable:   true,
		BeforeCreate: receiptOwnedCreateHook("stock movements"),
		BeforeUpdate: func(context.Context, string, map[string]any) error {
			return apperr.Validation("stock movements are posted by stock transactions and cannot be edited")
		},
		BeforeDelete: receiptOwnedDeleteHook("stock movements"),
	}, deps)

	var svc *DefaultService
	adjustmentCS := crud.NewCompositeServiceFromDeps(crud.EntityConfig{
		EntityName:   "StockAdjustment",
		Module:       "inventory",
		NoArchivable: true,
		NoVoidable:   true,
		Validators:   crud.RequireFields("adjustment_number", "warehouse_id"),
		NormalizeCreate: func(ctx context.Context, data map[string]any) error {
			return svc.assignStockAdjustmentNumber(ctx, data)
		},
		BeforeCreate: func(ctx context.Context, data map[string]any) error {
			return svc.stockAdjustmentBeforeCreateHook(ctx, data)
		},
		BeforeUpdate: func(ctx context.Context, id string, data map[string]any) error {
			return svc.stockAdjustmentBeforeUpdateHook(ctx, id, data)
		},
		BeforeDelete: stockAdjustmentBeforeDeleteHook,
	}, deps)

	goodsReceiptCS := crud.NewCompositeServiceFromDeps(crud.EntityConfig{
		EntityName: "GoodsReceipt",
		Module:     "inventory",
		// Receiving posts receipts through the raw port and publishes each
		// with crud.PublishCreated (receiving/receipt_events.go).
		EventCreated: events.GoodsReceiptPosted,
		NoArchivable: true,
		NoVoidable:   true,
		Validators:   crud.RequireFields("receipt_number", "warehouse_id"),
		BeforeCreate: receiptOwnedCreateHook("goods receipts"),
		BeforeUpdate: func(context.Context, string, map[string]any) error {
			return apperr.Validation("goods receipts are posted by receive and cannot be edited")
		},
		BeforeDelete: receiptOwnedDeleteHook("goods receipts"),
	}, deps)

	// EntityConfigFor carries the required-field and allowed-status validators
	// of the "stocktransfer" manifest entity. The hooks move
	// stock_transfer_items between warehouses as the transfer is shipped,
	// received or cancelled.
	stockTransferCfg := crud.EntityConfigFor("StockTransfer", "inventory")
	stockTransferCfg.BeforeCreate = stockTransferBeforeCreateHook
	// Ship, receive and cancel write the status through the raw port and
	// publish these with crud.PublishStatusChange (stock_transfer_actions.go).
	stockTransferCfg.StatusEvents = map[string]events.Type{
		"in_transit": events.StockTransferShipped,
		"received":   events.StockTransferReceived,
		"cancelled":  events.StockTransferCancelled,
	}
	stockTransferCfg.BeforeUpdate = stockTransferBeforeUpdateHook(repo)
	stockTransferCfg.BeforeDelete = func(ctx context.Context, id string) error {
		if err := stockTransferBeforeDeleteHook(repo)(ctx, id); err != nil {
			return err
		}
		return svc.releaseDraftTransferHolds(ctx, id)
	}

	reservationCfg := crud.EntityConfigFor("StockReservation", "inventory")
	reservationCfg.NoArchivable = true
	reservationCfg.NoVoidable = true
	reservationCfg.BeforeCreate = stockReservationBeforeCreateHook
	reservationCfg.BeforeUpdate = func(ctx context.Context, id string, data map[string]any) error {
		return svc.stockReservationBeforeUpdateHook(ctx, id, data)
	}
	reservationCfg.BeforeDelete = stockReservationBeforeDeleteHook
	stockTransferCS := crud.NewCompositeServiceFromDeps(stockTransferCfg, deps)
	stockCountCfg := crud.EntityConfigFor("StockCount", "inventory")
	stockCountCfg.BeforeCreate = stockCountBeforeCreateHook
	stockCountCfg.BeforeUpdate = func(ctx context.Context, id string, data map[string]any) error {
		return svc.stockCountBeforeUpdateHook(ctx, id, data)
	}
	stockCountCfg.BeforeDelete = stockCountBeforeDeleteHook(repo)
	stockCountCS := crud.NewCompositeServiceFromDeps(stockCountCfg, deps)
	serialCfg := crud.EntityConfigFor("SerialNumber", "inventory")
	serialCfg.BeforeCreate = receiptOwnedCreateHook("serial numbers")
	serialCfg.BeforeUpdate = editableFieldsUpdateHook(repo, "SerialNumber", serialNumberEditableFields)
	serialCfg.BeforeDelete = receiptOwnedDeleteHook("serial numbers")
	batchCfg := crud.EntityConfigFor("Batch", "inventory")
	batchCfg.BeforeCreate = receiptOwnedCreateHook("batches")
	batchCfg.BeforeUpdate = editableFieldsUpdateHook(repo, "Batch", batchEditableFields)
	batchCfg.BeforeDelete = receiptOwnedDeleteHook("batches")

	finance := journalpost.DeferringPost(deps.Registry, deps.Outbox)
	landedCost := NewLandedCostEngine(repo, txMgr, finance)

	svc = &DefaultService{
		deps:             deps,
		CompositeService: (*crud.CompositeService)(cs),
		warehouses:       crud.NewBaseService[types.Warehouse](warehouseCS),
		stockLevels:      crud.NewBaseService[types.StockLevel](stockLevelCS),
		movements:        crud.NewBaseService[types.StockMovement](movementCS),
		adjustments:      crud.NewBaseService[types.StockAdjustment](adjustmentCS),
		goodsReceipts:    crud.NewBaseService[types.GoodsReceipt](goodsReceiptCS),
		serialNumbers:    crud.NewBaseServiceFromDeps[types.SerialNumber](serialCfg, deps),
		batches:          crud.NewCompositeServiceFromDeps(batchCfg, deps),
		reservations:     crud.NewBaseServiceFromDeps[types.StockReservation](reservationCfg, deps),
		stockTransfers:   stockTransferCS,
		stockCounts:      stockCountCS,
		txMgr:            txMgr,
		catalogSnap:      catalogSnap,
		catalogLookup:    pluginkit.CatalogLookupFromRegistry(deps.Registry),
		purchasingLookup: pluginkit.PurchasingLookupFromRegistry(deps.Registry),
		financeLookup:    pluginkit.FinanceLookupFromRegistry(deps.Registry),
		valuation:        NewInventoryValuationEngine(deps),
		landedCost:       landedCost,
		landedCosts:      newLandedCostService(deps),
		transferItems:    newEngineLineService("StockTransferItem", "a transfer line is written when the transfer ships or is received", deps),
		countItems:       newEngineLineService("StockCountItem", "a count line is written when the count is saved or approved", deps),
		warehouseLevels:  newWarehouseLevelService(deps),
		finance:          finance,
		auth:             pluginkit.AuthorizationFromRegistry(deps.Registry),
		adjustmentNumber: func(ctx context.Context, tenantID, companyID string) (string, error) {
			return nextStockAdjustmentNumber(ctx, deps.DB, tenantID, companyID)
		},
		docNumber: func(ctx context.Context, tenantID, companyID, series, prefix string) (string, error) {
			var q db.DBTX = deps.DB
			if tx := db.TxFromContext(ctx); tx != nil {
				q = tx
			}
			return docnumber.NextFormatted(ctx, q, tenantID, companyID, series, prefix)
		},
	}
	svc.registerStockCountApprovalOutcome()
	svc.registerStockAdjustmentApprovalOutcome()
	return svc
}

func traceCall[T any, R any](ctx context.Context, name string, req T, fn func(context.Context, T) (R, error)) (R, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService."+name)
	defer span.End()
	return fn(ctx, req)
}

// Valuation delegation
func (s *DefaultService) CalculateInventoryValuation(
	ctx context.Context,
	req types.CalculateInventoryValuationRequest,
) (*types.CalculateInventoryValuationResponse, error) {
	return traceCall(ctx, "CalculateInventoryValuation", req, s.valuation.CalculateInventoryValuation)
}

func (s *DefaultService) Warehouses() crud.Service {
	return s.warehouses
}

func (s *DefaultService) StockLevels() crud.Service {
	return s.stockLevels
}

func (s *DefaultService) ListStockLevelsForUpdate(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ListStockLevelsForUpdate")
	defer span.End()
	return s.Repo().ListForUpdate(ctx, "StockLevel", filters, limit, offset)
}

func (s *DefaultService) Adjustments() crud.Service {
	return s.adjustments
}

func (s *DefaultService) Reservations() crud.Service {
	return s.reservations
}

func (s *DefaultService) GoodsReceipts() crud.Service {
	return s.goodsReceipts
}

func (s *DefaultService) Movements() crud.Service {
	return s.movements
}

func (s *DefaultService) SerialNumbers() crud.Service {
	return s.serialNumbers
}

func (s *DefaultService) StockTransfers() crud.Service {
	return s.stockTransfers
}

func (s *DefaultService) StockCounts() crud.Service {
	return s.stockCounts
}

func (s *DefaultService) Batches() crud.Service {
	return s.batches
}

func (s *DefaultService) LandedCosts() crud.Service {
	return s.landedCosts
}

func (s *DefaultService) StockTransferItems() crud.Service {
	return s.transferItems
}

// StockCountItems is the count line read API; with blind counts on it hides
// expected quantities from callers who cannot approve counts.
func (s *DefaultService) StockCountItems() crud.Service {
	return blindCountItems{CompositeService: s.countItems, svc: s}
}

func (s *DefaultService) AllocateLandedCosts(
	ctx context.Context,
	req types.AllocateLandedCostsRequest,
) (*types.AllocateLandedCostsResponse, error) {
	out, err := traceCall(ctx, "AllocateLandedCosts", req, s.landedCost.AllocateLandedCosts)
	if err == nil {
		s.landedCostsChanged(ctx)
	}
	return out, err
}

func (s *DefaultService) ReverseLandedCost(ctx context.Context, req types.ReverseLandedCostRequest) (*types.ReverseLandedCostResponse, error) {
	out, err := traceCall(ctx, "ReverseLandedCost", req, s.landedCost.ReverseLandedCost)
	if err == nil {
		s.landedCostsChanged(ctx)
	}
	return out, err
}

// landedCostsChanged drops the hub's cached stock value: average costs moved.
func (s *DefaultService) landedCostsChanged(ctx context.Context) {
	if resolved, err := tenant.ResolveScope(ctx, "", ""); err == nil {
		s.invalidateHubStatsCache(ctx, resolved.TenantID, resolved.CompanyID)
	}
}

// refuseWarehouseInUse refuses to take a warehouse out of use (archive,
// deactivate, delete) while it holds stock or a transfer from or to it has
// not finished: the stock would be stranded where nothing can reach it.
func refuseWarehouseInUse(ctx context.Context, repo plugincaps.CRUDPort, id, action string) error {
	rows, err := repo.ListData(ctx, "StockLevel", map[string]any{
		"warehouse_id": id, "quantity_on_hand": map[string]any{"$ne": 0}, "__fields": []string{"id"},
	}, 1, 0)
	if err != nil {
		return err
	}
	if len(rows) > 0 {
		return apperr.Conflict("This warehouse still holds stock. Transfer or adjust it out before " + action + " it.")
	}
	for _, side := range []string{"from_warehouse_id", "to_warehouse_id"} {
		open, err := repo.ListData(ctx, "StockTransfer", map[string]any{
			side: id, "status": map[string]any{"$in": []any{stockTransferDraft, stockTransferInTransit}}, "__fields": []string{"id"},
		}, 1, 0)
		if err != nil {
			return err
		}
		if len(open) > 0 {
			return apperr.Conflict("A stock transfer from or to this warehouse is still open. Receive or cancel it before " + action + " the warehouse.")
		}
	}
	return nil
}
