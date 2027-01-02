package service

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type LandedCostEngine struct {
	repo    plugincaps.CRUDPort
	txMgr   db.TxManager
	finance plugincaps.FinancePostPort
}

func NewLandedCostEngine(repo plugincaps.CRUDPort, txMgr db.TxManager, finance plugincaps.FinancePostPort) *LandedCostEngine {
	return &LandedCostEngine{repo: repo, txMgr: txMgr, finance: finance}
}

// AllocateLandedCosts spreads freight, duty and other costs over a goods
// receipt and capitalises them into the received products' average cost, then
// books Dr inventory (or COGS for goods no longer on hand) / Cr landed cost
// clearing. The allocation record, every cost change and the journal commit
// together, once per request id. A receipt can take several landed costs: its
// bills arrive weeks apart.
func (e *LandedCostEngine) AllocateLandedCosts(
	ctx context.Context,
	req types.AllocateLandedCostsRequest,
) (*types.AllocateLandedCostsResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.LandedCostEngine.AllocateLandedCosts")
	defer span.End()
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	goodsReceiptID := strings.TrimSpace(req.GoodsReceiptID)
	if goodsReceiptID == "" || len(req.Costs) == 0 {
		return nil, apperr.Validation("goods_receipt_id and costs are required")
	}
	method := strings.ToLower(strings.TrimSpace(req.AllocationMethod))
	if method == "" {
		method = "by_value"
	}
	if !landedCostMethods[method] {
		return nil, apperr.Validation("allocation_method must be by_value, by_weight, by_volume or by_quantity")
	}
	// Landed costs are booked in the company's base currency.
	decimals, err := plugincaps.CompanyDecimals(ctx, e.repo, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	totalCost, err := sumLandedCostAmounts(req.Costs, decimals)
	if err != nil {
		return nil, err
	}

	lcID, err := clientDocumentID(req.ID)
	if err != nil {
		return nil, err
	}
	reference := strings.TrimSpace(req.BillReference)
	if len([]rune(reference)) > maxLandedCostText {
		return nil, apperr.Validation(fmt.Sprintf("bill_reference takes at most %d characters", maxLandedCostText))
	}
	var allocations []types.LandedCostAllocation
	var recorded *types.AllocateLandedCostsResponse
	err = e.txMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		// Serialise the receipt's landed costs on its row: a retry of one
		// waits here and then finds it recorded.
		locked, _, lockErr := e.repo.ListForUpdate(txCtx, "GoodsReceipt", map[string]any{
			"id": goodsReceiptID, "tenant_id": resolved.TenantID, "company_id": resolved.CompanyID,
		}, 1, 0)
		if lockErr != nil {
			return fmt.Errorf("lock goods receipt: %w", lockErr)
		}
		if len(locked) == 0 {
			return apperr.NotFound("goods_receipt", goodsReceiptID)
		}
		gr := locked[0]
		var err error
		if recorded, err = e.recordedLandedCost(txCtx, resolved, gr, req, lcID, totalCost); err != nil || recorded != nil {
			return err
		}
		if !landedCostReceiptPosted(gr) {
			return apperr.Validation("landed costs are allocated to a received goods receipt; this one is " + conv.AsString(gr["status"]))
		}
		lines, lineErr := goodsReceiptLandedCostLines(gr)
		if lineErr != nil {
			return lineErr
		}
		if len(lines) == 0 {
			return apperr.Validation("the goods receipt has no items left to carry the cost")
		}
		var perProduct []productLandedCost
		allocations, perProduct, err = allocateLandedCost(lines, method, totalCost, decimals)
		if err != nil {
			return err
		}
		var capitalisedValues []plugincaps.ProductValue
		shares := make([]landedCostShare, 0, len(perProduct))
		for _, pc := range perProduct {
			if pc.allocated <= 0 {
				continue
			}
			share, capErr := e.capitaliseLandedCost(txCtx, resolved, pc, decimals)
			if capErr != nil {
				return capErr
			}
			shares = append(shares, landedCostShare{ProductID: pc.productID, VariantID: pc.variantID, Quantity: pc.quantity, Allocated: pc.allocated, Capitalised: share})
			if share > 0 {
				capitalisedValues = append(capitalisedValues, plugincaps.ProductValue{ProductID: pc.productID, Value: share})
			}
			for i := range allocations {
				if allocations[i].ProductID == pc.productID && allocations[i].VariantID == pc.variantID {
					allocations[i].Capitalized = share > 0 && allocations[i].AllocatedCost > 0
				}
			}
		}
		row := map[string]any{
			"id":               lcID,
			"tenant_id":        resolved.TenantID,
			"company_id":       resolved.CompanyID,
			"goods_receipt_id": goodsReceiptID,
			"total_cost":       totalCost,
			"status":           landedCostAllocated,
			"raw_payload":      map[string]any{"costs": req.Costs, "allocations": allocations, "method": method, "shares": shares},
			"created_by_id":    resolved.UserID,
			"created_at":       time.Now(),
		}
		if reference != "" {
			row["bill_reference"] = reference
		}
		created, err := e.repo.Create(txCtx, "LandedCost", row)
		if err != nil {
			return fmt.Errorf("create landed cost: %w", err)
		}
		if err := crud.PublishCreated(txCtx, "LandedCost", lcID, created); err != nil {
			return err
		}
		accounts, err := e.landedCostAccounts(txCtx, resolved, capitalisedValues)
		if err != nil {
			return err
		}
		return e.postLandedCostJournal(txCtx, resolved, gr, "landed-cost:"+lcID, "", "Landed costs for goods receipt ",
			landedCostJournalLines(totalCost, decimals, capitalisedValues, accounts))
	})
	if err != nil {
		return nil, err
	}
	if recorded != nil {
		return recorded, nil
	}
	return &types.AllocateLandedCostsResponse{ID: lcID, TotalCost: totalCost, Method: method, Allocations: allocations}, nil
}

// capitaliseLandedCost adds the share of the allocated amount that still sits
// in on-hand stock to the average cost: new = current + capitalised/onHand.
// Goods already sold and amounts below the stored unit-cost precision go to
// COGS (the caller journals that split). With nothing on hand there is no
// inventory to capitalise into.
func (e *LandedCostEngine) capitaliseLandedCost(ctx context.Context, resolved tenant.ResolvedScope, pc productLandedCost, decimals int) (float64, error) {
	item, err := e.lockLandedCostItem(ctx, resolved, pc.productID, pc.variantID)
	if err != nil || item.onHand <= 0 {
		return 0, err
	}
	share := landedCostStillInStock(pc.allocated, pc.quantity, item.onHand)
	if math.IsNaN(share) || math.IsInf(share, 0) || share < 0 {
		return 0, apperr.Conflict("landed cost share is invalid")
	}
	increment := decimal.NewFromFloat(share).Div(decimal.NewFromFloat(item.onHand)).Truncate(4)
	newCost, _ := decimal.NewFromFloat(item.unitCost).Add(increment).Float64()
	if !validate.NumericFitsScale(newCost, 10, 4) {
		return 0, apperr.Validation("landed cost exceeds the supported cost range")
	}
	applied, _ := increment.Mul(decimal.NewFromFloat(item.onHand)).Float64()
	if money.Round(applied, decimals) <= 0 {
		return 0, nil
	}
	return applied, e.setLandedCostItem(ctx, item, newCost)
}

// landedCostStillInStock is the part of an amount spread over quantity
// received units that the units on hand carry: goods sold since took theirs.
func landedCostStillInStock(amount, quantity, onHand float64) float64 {
	if quantity > 0 && onHand < quantity {
		return amount * onHand / quantity
	}
	return amount
}

// landedCostItem is a product or variant locked for a change of its average
// cost. onHand is 0 when there is no stock whose value could change.
type landedCostItem struct {
	entity, id       string
	unitCost, onHand float64
}

func (e *LandedCostEngine) setLandedCostItem(ctx context.Context, item landedCostItem, unitCost float64) error {
	if _, err := e.repo.Update(ctx, item.entity, item.id, map[string]any{"cost_price": unitCost, "updated_at": time.Now()}); err != nil {
		return fmt.Errorf("update cost for %s %s: %w", item.entity, item.id, err)
	}
	return nil
}

// lockLandedCostItem locks the item's cost and reads it with its stock.
func (e *LandedCostEngine) lockLandedCostItem(ctx context.Context, resolved tenant.ResolvedScope, productID, variantID string) (landedCostItem, error) {
	item := landedCostItem{entity: "Product", id: productID}
	if variantID != "" {
		item.entity, item.id = "ProductVariant", variantID
	}
	// Advisory lock first so WAC and landed cost never take product-row locks
	// in opposite order.
	if err := lockProductValuationBasis(ctx, resolved.TenantID, productID, true); err != nil {
		return item, err
	}
	if err := lockProductCostBasis(ctx, resolved.TenantID, productID, variantID); err != nil {
		return item, err
	}
	// An item archived after it was received still carries its stock and
	// takes its share of the cost, as inbound stock does.
	filter := withArchived(scopedEntityFilter(resolved, item.id))
	if variantID != "" {
		filter = withArchivedVariant(filter)
	}
	rows, _, err := e.repo.ListForUpdate(ctx, item.entity, filter, 1, 0)
	if err != nil {
		return item, fmt.Errorf("lock %s %s: %w", item.entity, item.id, err)
	}
	if len(rows) == 0 {
		return item, nil
	}

	levelFilters := map[string]any{
		"tenant_id":          resolved.TenantID,
		"company_id":         resolved.CompanyID,
		"product_id":         productID,
		"product_variant_id": nil,
	}
	if variantID != "" {
		levelFilters["product_variant_id"] = variantID
	}
	onHand, err := e.repo.Sum(ctx, "StockLevel", "quantity_on_hand", levelFilters)
	if err != nil {
		return item, fmt.Errorf("sum on-hand for %s: %w", item.id, err)
	}
	if math.IsNaN(onHand) || math.IsInf(onHand, 0) {
		return item, apperr.Conflict("stock on-hand quantity is invalid")
	}
	if onHand <= 0 {
		return item, nil
	}
	rawCost := rows[0]["cost_price"]
	if variantID != "" && rawCost == nil {
		parentRows, _, pErr := e.repo.List(ctx, "Product", withArchived(scopedEntityFilter(resolved, productID)), 1, 0)
		if pErr != nil {
			return item, fmt.Errorf("read parent product %s: %w", productID, pErr)
		}
		if len(parentRows) > 0 {
			rawCost = parentRows[0]["cost_price"]
		}
	}
	unitCost := 0.0
	if rawCost != nil {
		var valid bool
		unitCost, valid = conv.AsFloat64(rawCost)
		if !valid || unitCost < 0 || !validate.NumericFitsScale(unitCost, 10, 4) {
			return item, apperr.Conflict("stock cost basis is invalid")
		}
	}
	item.unitCost, item.onHand = unitCost, onHand
	return item, nil
}

// landedCostJournalLines books a receipt's landed costs: the part capitalised
// into on-hand stock to each product's inventory account (raw materials,
// finished goods or inventory), the remainder to cost of goods sold, against
// the landed-cost clearing account. The carrier or customs bill then books
// Dr clearing / Cr AP, so AP is credited once by the bill.
func landedCostJournalLines(totalCost float64, decimals int, capitalisedValues []plugincaps.ProductValue, accounts map[string]string) []plugincaps.JournalLine {
	var capitalisedTotal float64
	for _, v := range capitalisedValues {
		capitalisedTotal += v.Value
	}
	capitalised := money.Round(math.Min(capitalisedTotal, totalCost), decimals)
	expensed := money.Round(totalCost-capitalised, decimals)
	lines := plugincaps.InventoryJournalLines(capitalisedValues, accounts, capitalised, decimals, true, "Landed cost capitalized")
	if expensed > 0 {
		lines = append(lines, plugincaps.JournalLine{AccountID: "cost_of_goods_sold", Debit: expensed, Description: "Landed cost not capitalized into stock"})
	}
	return append(lines, plugincaps.JournalLine{AccountID: "landed_cost_clearing", Credit: money.Round(totalCost, decimals), Description: "Landed cost clearing"})
}

// landedCostAccounts is the inventory account of each product valued.
func (e *LandedCostEngine) landedCostAccounts(ctx context.Context, resolved tenant.ResolvedScope, values []plugincaps.ProductValue) (map[string]string, error) {
	ids := make([]string, 0, len(values))
	for _, v := range values {
		ids = append(ids, v.ProductID)
	}
	accounts, err := plugincaps.InventoryAccounts(ctx, e.repo, resolved.TenantID, resolved.CompanyID, ids)
	if err != nil {
		return nil, fmt.Errorf("classify landed cost inventory accounts: %w", err)
	}
	return accounts, nil
}

func (e *LandedCostEngine) postLandedCostJournal(ctx context.Context, resolved tenant.ResolvedScope, receipt map[string]any, dedupeKey, reverses, description string, lines []plugincaps.JournalLine) error {
	id := conv.AsString(receipt["id"])
	_, err := plugincaps.PostJournalSideEffect(ctx, e.finance, plugincaps.JournalSideEffectConfig{
		CompanyID:       resolved.CompanyID,
		Description:     description + cmp.Or(conv.AsString(receipt["receipt_number"]), id),
		DedupeKey:       dedupeKey,
		ReferenceType:   "goods_receipt",
		ReferenceID:     id,
		ReferenceNumber: conv.AsString(receipt["receipt_number"]),
		Lines:           lines,
		CostSource:      plugincaps.CostSource{WarehouseID: conv.AsString(receipt["warehouse_id"]), Reverses: reverses},
	})
	return err
}
