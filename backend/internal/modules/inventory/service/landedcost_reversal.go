package service

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	landedCostAllocated = "allocated"
	landedCostReversed  = "reversed"
	maxLandedCostText   = 200
)

// landedCostShare is a product's or variant's part of a landed cost: spread
// over quantity received units, of which capitalised went into the average
// cost of the stock on hand and the rest to cost of goods sold.
type landedCostShare struct {
	ProductID   string  `json:"product_id"`
	VariantID   string  `json:"variant_id,omitempty"`
	Quantity    float64 `json:"quantity"`
	Allocated   float64 `json:"allocated"`
	Capitalised float64 `json:"capitalised"`
}

type landedCostPayload struct {
	Method      string                       `json:"method"`
	Costs       []types.LandedCostLine       `json:"costs"`
	Allocations []types.LandedCostAllocation `json:"allocations"`
	// Shares is missing on landed costs from before they could be reversed.
	Shares []landedCostShare `json:"shares"`
}

func readLandedCostPayload(row map[string]any) (landedCostPayload, error) {
	var out landedCostPayload
	var raw []byte
	switch value := row["raw_payload"].(type) {
	case []byte:
		raw = value
	case json.RawMessage:
		raw = value
	case string:
		raw = []byte(value)
	default:
		var err error
		if raw, err = json.Marshal(value); err != nil {
			return out, fmt.Errorf("read landed cost: %w", err)
		}
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return out, fmt.Errorf("read landed cost: %w", err)
	}
	return out, nil
}

// recordedLandedCost answers a retry with the landed cost already recorded
// under its id. A request without an id cannot be told from a retry, so it is
// refused once the receipt has a landed cost.
func (e *LandedCostEngine) recordedLandedCost(ctx context.Context, resolved tenant.ResolvedScope, receipt map[string]any, req types.AllocateLandedCostsRequest, id string, total float64) (*types.AllocateLandedCostsResponse, error) {
	filters := map[string]any{"tenant_id": resolved.TenantID, "company_id": resolved.CompanyID}
	named := strings.TrimSpace(req.ID) != ""
	receiptID := conv.AsString(receipt["id"])
	if named {
		filters["id"] = id
	} else {
		filters["goods_receipt_id"], filters["status"] = receiptID, landedCostAllocated
	}
	rows, _, err := e.repo.ListForUpdate(ctx, "LandedCost", filters, 1, 0)
	if err != nil {
		return nil, fmt.Errorf("check existing landed cost: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	if !named {
		return nil, apperr.Conflict("goods receipt " + cmp.Or(conv.AsString(receipt["receipt_number"]), receiptID) +
			" already has a landed cost; reload the page to add another")
	}
	payload, err := readLandedCostPayload(rows[0])
	if err != nil {
		return nil, err
	}
	method := strings.ToLower(cmp.Or(strings.TrimSpace(req.AllocationMethod), "by_value"))
	if conv.AsString(rows[0]["goods_receipt_id"]) != receiptID || conv.ToFloat64(rows[0]["total_cost"]) != total ||
		payload.Method != method || !slices.Equal(payload.Costs, req.Costs) ||
		strings.TrimSpace(conv.AsString(rows[0]["bill_reference"])) != strings.TrimSpace(req.BillReference) {
		return nil, apperr.Conflict("this id was already used for another landed cost")
	}
	return &types.AllocateLandedCostsResponse{ID: id, TotalCost: total, Method: payload.Method, Allocations: payload.Allocations}, nil
}

// ReverseLandedCost takes an allocated landed cost back: what the stock on hand
// still carries of it leaves the average cost, the rest leaves cost of goods
// sold, and landed cost clearing gets the whole amount back. The row, every
// cost change and the journal commit together, once.
func (e *LandedCostEngine) ReverseLandedCost(ctx context.Context, req types.ReverseLandedCostRequest) (*types.ReverseLandedCostResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.LandedCostEngine.ReverseLandedCost")
	defer span.End()
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	id, reason := strings.TrimSpace(req.ID), strings.TrimSpace(req.Reason)
	if id == "" || reason == "" {
		return nil, apperr.Validation("id and reason are required")
	}
	if len([]rune(reason)) > maxLandedCostText {
		return nil, apperr.Validation(fmt.Sprintf("reason takes at most %d characters", maxLandedCostText))
	}
	decimals, err := plugincaps.CompanyDecimals(ctx, e.repo, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	out := &types.ReverseLandedCostResponse{ID: id, Status: landedCostReversed}
	err = e.txMgr.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
		row, receipt, err := e.lockLandedCost(ctx, resolved, id)
		if err != nil {
			return err
		}
		shares, err := landedCostShares(row, receipt)
		if err != nil {
			return err
		}
		var values []plugincaps.ProductValue
		var fromStock float64
		for _, share := range shares {
			taken, err := e.releaseLandedCost(ctx, resolved, share, row["created_at"], decimals)
			if err != nil {
				return err
			}
			if taken > 0 {
				values = append(values, plugincaps.ProductValue{ProductID: share.ProductID, Value: taken})
				fromStock += taken
			}
		}
		out.TotalCost = conv.ToFloat64(row["total_cost"])
		out.FromStock = money.Round(math.Min(fromStock, out.TotalCost), decimals)
		out.FromCostOfSales = money.Round(out.TotalCost-out.FromStock, decimals)
		now := time.Now()
		reversed, err := e.repo.Update(ctx, "LandedCost", id, map[string]any{
			"status": landedCostReversed, "reversed_at": now, "reversed_by_id": resolved.UserID, "reversal_reason": reason, "updated_at": now,
		})
		if err != nil {
			return fmt.Errorf("mark landed cost reversed: %w", err)
		}
		if err := crud.PublishStatusChange(ctx, "LandedCost", id, row, reversed); err != nil {
			return err
		}
		accounts, err := e.landedCostAccounts(ctx, resolved, values)
		if err != nil {
			return err
		}
		lines := plugincaps.InventoryJournalLines(values, accounts, out.FromStock, decimals, false, "Landed cost taken out of stock")
		if out.FromCostOfSales > 0 {
			lines = append(lines, plugincaps.JournalLine{AccountID: "cost_of_goods_sold", Credit: out.FromCostOfSales, Description: "Landed cost of goods already sold"})
		}
		lines = append(lines, plugincaps.JournalLine{AccountID: "landed_cost_clearing", Debit: money.Round(out.TotalCost, decimals), Description: "Landed cost clearing"})
		return e.postLandedCostJournal(ctx, resolved, receipt, "landed-cost-reversal:"+id, "landed-cost:"+id, "Reversed landed costs of goods receipt ", lines)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// lockLandedCost locks the landed cost's receipt and then the landed cost, the
// order an allocation takes them in.
func (e *LandedCostEngine) lockLandedCost(ctx context.Context, resolved tenant.ResolvedScope, id string) (row, receipt map[string]any, err error) {
	found, _, err := e.repo.List(ctx, "LandedCost", scopedEntityFilter(resolved, id), 1, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("find landed cost: %w", err)
	}
	if len(found) == 0 {
		return nil, nil, apperr.NotFound("landed_cost", id)
	}
	receipts, _, err := e.repo.ListForUpdate(ctx, "GoodsReceipt", scopedEntityFilter(resolved, conv.AsString(found[0]["goods_receipt_id"])), 1, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("lock goods receipt: %w", err)
	}
	if len(receipts) == 0 {
		return nil, nil, apperr.NotFound("goods_receipt", conv.AsString(found[0]["goods_receipt_id"]))
	}
	rows, _, err := e.repo.ListForUpdate(ctx, "LandedCost", scopedEntityFilter(resolved, id), 1, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("lock landed cost: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil, apperr.NotFound("landed_cost", id)
	}
	switch status := strings.ToLower(conv.AsString(rows[0]["status"])); status {
	case landedCostAllocated:
		return rows[0], receipts[0], nil
	case landedCostReversed:
		return nil, nil, apperr.Conflict("this landed cost is already reversed")
	default:
		return nil, nil, apperr.Validation("only an allocated landed cost can be reversed; this one is " + cmp.Or(status, "a draft"))
	}
}

// landedCostShares are the landed cost's shares in the order an allocation
// takes product locks. One from before shares were kept has them worked out
// from its lines and the receipt's; capitalised is -1 there, not known.
func landedCostShares(row, receipt map[string]any) ([]landedCostShare, error) {
	payload, err := readLandedCostPayload(row)
	if err != nil {
		return nil, err
	}
	shares := payload.Shares
	if len(shares) == 0 {
		items, err := decodeItemList(receipt["items"])
		if err != nil {
			return nil, err
		}
		received := map[productLandedCostKey]float64{}
		for _, item := range items {
			received[productLandedCostKey{crud.Stringify(item["product_id"]), crud.Stringify(item["variant_id"])}] += conv.ToFloat64(item["quantity"])
		}
		index := map[productLandedCostKey]int{}
		for _, line := range payload.Allocations {
			key := productLandedCostKey{line.ProductID, line.VariantID}
			i, seen := index[key]
			if !seen {
				i = len(shares)
				index[key] = i
				shares = append(shares, landedCostShare{ProductID: line.ProductID, VariantID: line.VariantID, Quantity: received[key]})
			}
			shares[i].Allocated += line.AllocatedCost
			if line.Capitalized {
				shares[i].Capitalised = -1
			}
		}
	}
	slices.SortFunc(shares, func(a, b landedCostShare) int {
		return cmp.Or(cmp.Compare(a.ProductID, b.ProductID), cmp.Compare(a.VariantID, b.VariantID))
	})
	return shares, nil
}

// releaseLandedCost takes out of the item's average cost what its stock on hand
// still carries of the share, and returns the stock value removed.
func (e *LandedCostEngine) releaseLandedCost(ctx context.Context, resolved tenant.ResolvedScope, share landedCostShare, allocatedAt any, decimals int) (float64, error) {
	if share.Capitalised == 0 {
		return 0, nil
	}
	item, err := e.lockLandedCostItem(ctx, resolved, share.ProductID, share.VariantID)
	if err != nil || item.onHand <= 0 {
		return 0, err
	}
	left, onHandThen, err := e.stockLeftSince(ctx, resolved, share, allocatedAt, item.onHand)
	if err != nil {
		return 0, err
	}
	capitalised := share.Capitalised
	if capitalised < 0 {
		capitalised = landedCostStillInStock(share.Allocated, share.Quantity, math.Max(onHandThen, 0))
	}
	current := decimal.NewFromFloat(item.unitCost)
	totalReleasable := capitalised * left
	decrement := decimal.NewFromFloat(totalReleasable).Round(8).Div(decimal.NewFromFloat(item.onHand)).Round(4)
	decrement = decimal.Min(decrement, current)
	taken, _ := decrement.Mul(decimal.NewFromFloat(item.onHand)).Float64()
	taken = math.Min(taken, totalReleasable)
	if money.Round(taken, decimals) <= 0 {
		return 0, nil
	}
	newCost, _ := current.Sub(decrement).Float64()
	return taken, e.setLandedCostItem(ctx, item, newCost)
}

// stockLeftSince is the fraction of the stock on hand at a moment that is still
// on hand, and how much stock that was. Units leave and come back at the
// average cost, so an issue or a return leaves what each unit carries, also
// when the last one was sold and came back; another receipt spreads it over
// more units, and a transfer keeps its units' cost.
func (e *LandedCostEngine) stockLeftSince(ctx context.Context, resolved tenant.ResolvedScope, share landedCostShare, since any, onHand float64) (left, onHandThen float64, err error) {
	filters := map[string]any{
		"tenant_id": resolved.TenantID, "company_id": resolved.CompanyID,
		"product_id": share.ProductID, "product_variant_id": nil,
		"created_at": map[string]any{"$gt": since},
		"__fields":   []string{"id", "quantity", "movement_type", "created_at"}, "__skip_total": true,
	}
	if share.VariantID != "" {
		filters["product_variant_id"] = share.VariantID
	}
	movements, err := listAllRows(ctx, e.repo, "StockMovement", filters)
	if err != nil {
		return 0, 0, err
	}
	slices.SortFunc(movements, func(a, b map[string]any) int {
		return cmp.Or(conv.ToTime(b["created_at"]).Compare(conv.ToTime(a["created_at"])), cmp.Compare(conv.AsString(b["id"]), conv.AsString(a["id"])))
	})
	perUnit, now := 1.0, onHand
	for _, movement := range movements {
		quantity := conv.ToFloat64(movement["quantity"])
		before := roundScale4(onHand - quantity)
		switch movement["movement_type"] {
		case "transfer_out", "transfer_in", "transfer_rollback", "void_reversal", "return_restock", assemblyReturn:
		case assemblyUnmake:
			// The made units leave without the share they took on.
			if onHand > 0 {
				perUnit *= before / onHand
			}
		default:
			if quantity > 0 && before <= 0 {
				perUnit = 0
			} else if quantity > 0 {
				perUnit *= before / onHand
			}
		}
		onHand = before
	}
	left = perUnit
	if onHand > 0 {
		left *= now / onHand
	}
	return math.Min(left, 1), onHand, nil
}
