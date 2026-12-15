package service

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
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
// together, once per goods receipt.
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

	lcID := uuid.New().String()
	var allocations []types.LandedCostAllocation
	err = e.txMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		// Serialise allocations for one receipt on its row, then refuse a second
		// allocation: re-running would capitalise the same freight twice.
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
		if !landedCostReceiptPosted(gr) {
			return apperr.Validation("landed costs are allocated to a received goods receipt; this one is " + conv.AsString(gr["status"]))
		}
		lines, lineErr := goodsReceiptLandedCostLines(gr)
		if lineErr != nil {
			return lineErr
		}
		if len(lines) == 0 {
			return apperr.Validation("no items found in goods receipt")
		}
		var perProduct []productLandedCost
		allocations, perProduct, err = allocateLandedCost(lines, method, totalCost, decimals)
		if err != nil {
			return err
		}
		existing, _, listErr := e.repo.List(txCtx, "LandedCost", map[string]any{
			"tenant_id":        resolved.TenantID,
			"company_id":       resolved.CompanyID,
			"goods_receipt_id": goodsReceiptID,
			"status":           "allocated",
		}, 1, 0)
		if listErr != nil {
			return fmt.Errorf("check existing landed cost: %w", listErr)
		}
		if len(existing) > 0 {
			ref := conv.AsString(gr["receipt_number"])
			if ref == "" {
				ref = goodsReceiptID
			}
			return apperr.Conflict("landed costs are already allocated for goods receipt " + ref)
		}
		var capitalisedValues []plugincaps.ProductValue
		for _, pc := range perProduct {
			if pc.allocated <= 0 {
				continue
			}
			share, capErr := e.capitaliseLandedCost(txCtx, resolved, pc, decimals)
			if capErr != nil {
				return capErr
			}
			if share > 0 {
				capitalisedValues = append(capitalisedValues, plugincaps.ProductValue{ProductID: pc.productID, Value: share})
			}
			for i := range allocations {
				if allocations[i].ProductID == pc.productID && allocations[i].VariantID == pc.variantID {
					allocations[i].Capitalized = share > 0 && allocations[i].AllocatedCost > 0
				}
			}
		}
		if _, createErr := e.repo.Create(txCtx, "LandedCost", map[string]any{
			"id":               lcID,
			"tenant_id":        resolved.TenantID,
			"company_id":       resolved.CompanyID,
			"goods_receipt_id": goodsReceiptID,
			"total_cost":       totalCost,
			"status":           "allocated",
			"raw_payload":      map[string]any{"costs": req.Costs, "allocations": allocations, "method": method},
			"created_at":       time.Now(),
		}); createErr != nil {
			return fmt.Errorf("create landed cost: %w", createErr)
		}
		return e.postLandedCostJournal(txCtx, resolved, goodsReceiptID, totalCost, decimals, capitalisedValues)
	})
	if err != nil {
		return nil, err
	}
	return &types.AllocateLandedCostsResponse{ID: lcID, TotalCost: totalCost, Method: method, Allocations: allocations}, nil
}

// capitaliseLandedCost adds the share of the allocated amount that still sits
// in on-hand stock to the average cost: new = current + capitalised/onHand.
// Goods already sold and amounts below the stored unit-cost precision go to
// COGS (the caller journals that split). With nothing on hand there is no
// inventory to capitalise into.
func (e *LandedCostEngine) capitaliseLandedCost(ctx context.Context, resolved tenant.ResolvedScope, pc productLandedCost, decimals int) (float64, error) {
	entity, id, costColumn := "Product", pc.productID, "cost_price"
	if pc.variantID != "" {
		entity, id = "ProductVariant", pc.variantID
	}
	// Advisory lock first so WAC and landed cost never take product-row locks
	// in opposite order.
	if err := lockProductValuationBasis(ctx, resolved.TenantID, pc.productID, true); err != nil {
		return 0, err
	}
	if err := lockProductCostBasis(ctx, resolved.TenantID, pc.productID, pc.variantID); err != nil {
		return 0, err
	}
	// An item archived after it was received still carries its stock and
	// takes its share of the cost, as inbound stock does.
	filter := withArchived(scopedEntityFilter(resolved, id))
	if pc.variantID != "" {
		filter = withArchivedVariant(filter)
	}
	rows, _, err := e.repo.ListForUpdate(ctx, entity, filter, 1, 0)
	if err != nil {
		return 0, fmt.Errorf("lock %s %s: %w", entity, id, err)
	}
	if len(rows) == 0 {
		return 0, nil
	}
	row := rows[0]

	levelFilters := map[string]any{
		"tenant_id":          resolved.TenantID,
		"company_id":         resolved.CompanyID,
		"product_id":         pc.productID,
		"product_variant_id": nil,
	}
	if pc.variantID != "" {
		levelFilters["product_variant_id"] = pc.variantID
	}
	onHand, err := e.repo.Sum(ctx, "StockLevel", "quantity_on_hand", levelFilters)
	if err != nil {
		return 0, fmt.Errorf("sum on-hand for %s: %w", id, err)
	}
	if math.IsNaN(onHand) || math.IsInf(onHand, 0) {
		return 0, apperr.Conflict("stock on-hand quantity is invalid")
	}
	if onHand <= 0 {
		return 0, nil
	}
	share := pc.allocated
	if pc.quantity > 0 && onHand < pc.quantity {
		share = pc.allocated * onHand / pc.quantity
	}
	if math.IsNaN(share) || math.IsInf(share, 0) || share < 0 {
		return 0, apperr.Conflict("landed cost share is invalid")
	}
	current, valid := conv.AsFloat64(row[costColumn])
	if !valid || current < 0 || !validate.NumericFitsScale(current, 10, 4) {
		return 0, apperr.Conflict("stock cost basis is invalid")
	}
	increment := decimal.NewFromFloat(share).Div(decimal.NewFromFloat(onHand)).Truncate(4)
	if increment.IsZero() {
		return 0, nil
	}
	newCost, _ := decimal.NewFromFloat(current).Add(increment).Float64()
	if !validate.NumericFitsScale(newCost, 10, 4) {
		return 0, apperr.Validation("landed cost exceeds the supported cost range")
	}
	applied, _ := increment.Mul(decimal.NewFromFloat(onHand)).Float64()
	if money.Round(applied, decimals) <= 0 {
		return 0, nil
	}
	if _, err := e.repo.Update(ctx, entity, id, map[string]any{
		costColumn:   newCost,
		"updated_at": time.Now(),
	}); err != nil {
		return 0, fmt.Errorf("update cost for %s %s: %w", entity, id, err)
	}
	return applied, nil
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
	lines := plugincaps.InventoryJournalLines(capitalisedValues, accounts, capitalised, decimals, true, "Landed cost capitalised")
	if expensed > 0 {
		lines = append(lines, plugincaps.JournalLine{AccountID: "cost_of_goods_sold", Debit: expensed, Description: "Landed cost not capitalised into stock"})
	}
	return append(lines, plugincaps.JournalLine{AccountID: "landed_cost_clearing", Credit: money.Round(totalCost, decimals), Description: "Landed cost clearing"})
}

func (e *LandedCostEngine) postLandedCostJournal(
	ctx context.Context,
	resolved tenant.ResolvedScope,
	goodsReceiptID string,
	totalCost float64,
	decimals int,
	capitalisedValues []plugincaps.ProductValue,
) error {
	if totalCost <= 0 {
		return nil
	}
	ids := make([]string, 0, len(capitalisedValues))
	for _, v := range capitalisedValues {
		ids = append(ids, v.ProductID)
	}
	accounts, err := plugincaps.InventoryAccounts(ctx, e.repo, resolved.TenantID, resolved.CompanyID, ids)
	if err != nil {
		return fmt.Errorf("classify landed cost inventory accounts: %w", err)
	}
	_, err = plugincaps.PostJournalSideEffect(ctx, e.finance, plugincaps.JournalSideEffectConfig{
		CompanyID:     resolved.CompanyID,
		Description:   "Landed costs for goods receipt " + goodsReceiptID,
		DedupeKey:     "landed-cost:" + goodsReceiptID,
		ReferenceType: "goods_receipt",
		ReferenceID:   goodsReceiptID,
		Lines:         landedCostJournalLines(totalCost, decimals, capitalisedValues, accounts),
	})
	return err
}
