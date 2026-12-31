package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// receiptAccrual is what receipts booked Dr inventory / Cr goods received not
// invoiced for the goods a bill is for, per receipt line.
type receiptAccrual struct {
	Total float64
	Lines []receiptAccrualLine
	// Decimals of the company base currency the accrual was booked in.
	Decimals int
}

// receiptAccrualLine is one received product: its quantity and the share of
// the receipt journal booked for it.
type receiptAccrualLine struct {
	Key   string
	Qty   float64
	Value float64
}

func (s *DefaultService) receiptJournalAccrualTotal(ctx context.Context, tenantID, companyID string, journal *types.Journal, decimals int) (float64, error) {
	if len(journal.Entries) == 0 {
		return journal.TotalDebit, nil
	}
	var entries []struct {
		AccountID  string  `json:"account_id"`
		AccountRef string  `json:"account_ref"`
		Debit      float64 `json:"debit"`
		Credit     float64 `json:"credit"`
	}
	if err := json.Unmarshal(journal.Entries, &entries); err != nil {
		return 0, fmt.Errorf("decode goods receipt journal: %w", err)
	}
	var total float64
	var hasRefs bool
	for _, entry := range entries {
		if entry.AccountRef != "" {
			hasRefs = true
		}
		if entry.AccountRef == plugincaps.GoodsReceivedNotInvoicedAccount {
			total += entry.Credit - entry.Debit
		}
	}
	if hasRefs {
		return money.Round(total, decimals), nil
	}
	grni, err := s.postingAccount(ctx, tenantID, companyID, plugincaps.GoodsReceivedNotInvoicedAccount)
	if err != nil {
		return 0, err
	}
	for _, entry := range entries {
		if entry.AccountID == grni {
			total += entry.Credit - entry.Debit
		}
	}
	if total != 0 {
		return money.Round(total, decimals), nil
	}
	return journal.TotalDebit, nil
}

func productKey(productID, variantID string) string {
	return strings.TrimSpace(productID) + "|" + strings.TrimSpace(variantID)
}

func decodeRowArray(v any) ([]map[string]any, error) {
	var items []map[string]any
	switch t := v.(type) {
	case nil:
		return nil, nil
	case []map[string]any:
		return t, nil
	case string:
		if err := json.Unmarshal([]byte(t), &items); err != nil {
			return nil, fmt.Errorf("decode line items: %w", err)
		}
	case []byte:
		if err := json.Unmarshal(t, &items); err != nil {
			return nil, fmt.Errorf("decode line items: %w", err)
		}
	case json.RawMessage:
		if err := json.Unmarshal(t, &items); err != nil {
			return nil, fmt.Errorf("decode line items: %w", err)
		}
	default:
		b, err := json.Marshal(t)
		if err != nil {
			return nil, fmt.Errorf("encode line items: %w", err)
		}
		if err := json.Unmarshal(b, &items); err != nil {
			return nil, fmt.Errorf("decode line items: %w", err)
		}
	}
	return items, nil
}

// allocateReceiptValue spreads the booked receipt total over the received
// lines by their cost (quantity x unit cost), so each line carries its share
// of what was actually booked, in minor units of a currency with the given
// decimals. A free line was booked at nothing and takes nothing; only when no
// line has a cost is the total spread by quantity.
func allocateReceiptValue(total float64, qtys, costs []float64, decimals int) []float64 {
	weights := make([]float64, len(qtys))
	var sum float64
	useCost := false
	for i := range qtys {
		if costs[i] > 0 && qtys[i] > 0 {
			useCost = true
		}
	}
	for i := range qtys {
		w := qtys[i]
		if useCost {
			w = qtys[i] * costs[i]
		}
		if w < 0 {
			w = 0
		}
		weights[i] = w
		sum += w
	}
	out := make([]float64, len(qtys))
	if sum <= 0 {
		return out
	}
	parts := money.Allocate(money.ToMinor(total, decimals), weights)
	for i, part := range parts {
		out[i] = money.FromMinor(part, decimals)
	}
	return out
}

func (s *DefaultService) lockPurchaseEntityRow(ctx context.Context, entity, tenantID, companyID, id string) (map[string]any, error) {
	if id == "" {
		return nil, apperr.Validation("entity id is required")
	}
	if db.TxFromContext(ctx) == nil {
		return s.fetchJournalSourceEntity(ctx, entity, tenantID, companyID, id)
	}
	rows, _, err := s.Repo().ListForUpdate(ctx, entity, map[string]any{
		"id": id, "tenant_id": tenantID, "company_id": companyID, "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 || rows[0] == nil {
		return nil, apperr.NotFound(entity, id)
	}
	return rows[0], nil
}

// loadReceiptAccrual returns the accrual booked at receipt for the goods a
// bill is for (bills carry no receipt-line reference, so bill lines are
// matched to receipt lines by product and variant). A bill naming a goods
// receipt matches that receipt's journal and lines. A bill naming only a
// purchase order matches the journals of its goods receipts. found is false
// when no receipt journal exists (the goods were not accrued). Inside a
// transaction it locks PurchaseOrder before GoodsReceipt rows in ascending ID
// order so concurrent bills serialize without deadlocking.
func (s *DefaultService) loadReceiptAccrual(ctx context.Context, tenantID, companyID string, raw map[string]any) (receiptAccrual, bool, error) {
	var acc receiptAccrual
	decimals, err := s.ledgerDecimals(ctx, tenantID, companyID)
	if err != nil {
		return acc, false, err
	}
	acc.Decimals = decimals
	inTx := db.TxFromContext(ctx) != nil
	if grID := crud.Stringify(raw["goods_receipt_id"]); grID != "" {
		// Lock PurchaseOrder before GoodsReceipt to match the PO branch ordering.
		if inTx {
			poID := crud.Stringify(raw["purchase_order_id"])
			if poID == "" {
				if peek, peekErr := s.fetchJournalSourceEntity(ctx, "GoodsReceipt", tenantID, companyID, grID); peekErr == nil && peek != nil {
					poID = crud.Stringify(peek["purchase_order_id"])
				}
			}
			if poID != "" {
				if _, lockErr := s.lockPurchaseEntityRow(ctx, "PurchaseOrder", tenantID, companyID, poID); lockErr != nil && !apperr.IsNotFound(lockErr) {
					return acc, false, fmt.Errorf("lock purchase order: %w", lockErr)
				}
			}
		}
		j, err := s.financeRepo.GetJournalByDedupeKey(ctx, tenantID, companyID, plugincaps.GoodsReceiptJournalKey(grID))
		if err != nil {
			return acc, false, fmt.Errorf("goods receipt journal lookup: %w", err)
		}
		gr, grErr := s.lockPurchaseEntityRow(ctx, "GoodsReceipt", tenantID, companyID, grID)
		if grErr != nil && !apperr.IsNotFound(grErr) {
			return acc, j != nil, grErr
		}
		if j != nil {
			acc.Total, err = s.receiptJournalAccrualTotal(ctx, tenantID, companyID, j, decimals)
			if err != nil {
				return acc, true, err
			}
			if gr != nil {
				var poLines []poLine
				if poID := crud.Stringify(gr["purchase_order_id"]); poID != "" {
					if poLines, err = s.purchaseOrderLines(ctx, tenantID, companyID, poID); err != nil {
						return acc, true, err
					}
				}
				lines, lineErr := goodsReceiptAccrualLines(gr, acc.Total, poLines, decimals)
				if lineErr != nil {
					return acc, true, lineErr
				}
				acc.Lines = lines
			}
			return acc, true, nil
		}
		// A receipt whose goods had no cost posts stock and no journal. The
		// quantities were still received: a later bill matches them, and its
		// price is the variance.
		if gr == nil || !goodsReceiptPosted(gr) {
			return acc, false, nil
		}
		var poLines []poLine
		if poID := crud.Stringify(gr["purchase_order_id"]); poID != "" {
			if poLines, err = s.purchaseOrderLines(ctx, tenantID, companyID, poID); err != nil {
				return acc, false, err
			}
		}
		lines, lineErr := goodsReceiptAccrualLines(gr, 0, poLines, decimals)
		if lineErr != nil {
			return acc, false, lineErr
		}
		acc.Lines = lines
		return acc, true, nil
	}
	poID := crud.Stringify(raw["purchase_order_id"])
	if poID == "" {
		return acc, false, nil
	}
	if inTx {
		if _, lockErr := s.lockPurchaseEntityRow(ctx, "PurchaseOrder", tenantID, companyID, poID); lockErr != nil && !apperr.IsNotFound(lockErr) {
			return acc, false, fmt.Errorf("lock purchase order: %w", lockErr)
		}
	}
	poLines, err := s.purchaseOrderLines(ctx, tenantID, companyID, poID)
	if err != nil {
		return acc, false, err
	}
	receipts, err := pagination.ScanCapped(0, func(limit, offset int32) ([]map[string]any, error) {
		page, _, listErr := s.Repo().List(ctx, "GoodsReceipt", pagination.SkipTotal(map[string]any{
			"tenant_id": tenantID, "company_id": companyID, "purchase_order_id": poID,
		}), limit, offset)
		return page, listErr
	})
	if err != nil {
		return acc, false, fmt.Errorf("list goods receipts: %w", err)
	}
	if inTx {
		grIDs := make([]string, 0, len(receipts))
		for _, gr := range receipts {
			if id := crud.Stringify(gr["id"]); id != "" && rowInScope(gr, tenantID, companyID) {
				grIDs = append(grIDs, id)
			}
		}
		slices.Sort(grIDs)
		grIDs = slices.Compact(grIDs)
		locked := make([]map[string]any, 0, len(grIDs))
		for _, id := range grIDs {
			gr, lockErr := s.lockPurchaseEntityRow(ctx, "GoodsReceipt", tenantID, companyID, id)
			if lockErr != nil {
				if apperr.IsNotFound(lockErr) {
					continue
				}
				return acc, false, fmt.Errorf("lock goods receipt: %w", lockErr)
			}
			locked = append(locked, gr)
		}
		receipts = locked
	}
	found := false
	for _, gr := range receipts {
		grID := crud.Stringify(gr["id"])
		if grID == "" || !rowInScope(gr, tenantID, companyID) || !goodsReceiptPosted(gr) {
			continue
		}
		j, err := s.financeRepo.GetJournalByDedupeKey(ctx, tenantID, companyID, plugincaps.GoodsReceiptJournalKey(grID))
		if err != nil {
			return acc, false, fmt.Errorf("goods receipt journal lookup: %w", err)
		}
		journalTotal := 0.0
		if j != nil {
			journalTotal, err = s.receiptJournalAccrualTotal(ctx, tenantID, companyID, j, decimals)
			if err != nil {
				return acc, false, err
			}
			acc.Total += journalTotal
		}
		lines, lineErr := goodsReceiptAccrualLines(gr, journalTotal, poLines, decimals)
		if lineErr != nil {
			return acc, false, lineErr
		}
		if j == nil && len(lines) == 0 {
			continue
		}
		found = true
		acc.Lines = append(acc.Lines, lines...)
	}
	return acc, found, nil
}

// goodsReceiptPosted reports whether a goods receipt's quantities were
// posted to stock and the purchase order (the receiving module's posted
// statuses).
func goodsReceiptPosted(gr map[string]any) bool {
	switch strings.ToLower(strings.TrimSpace(crud.Stringify(gr["status"]))) {
	case "received", "posted", "completed", "matched", "quality_hold", "closed":
		return true
	}
	return false
}

// goodsReceiptAccrualLines spreads what a goods receipt journal booked over
// the receipt's lines by cost (the line's unit cost, else its PO line's).
func goodsReceiptAccrualLines(gr map[string]any, journalTotal float64, poLines []poLine, decimals int) ([]receiptAccrualLine, error) {
	poCosts := make(map[string]float64, len(poLines))
	for _, l := range poLines {
		poCosts[l.key] = l.unitCost
	}
	var keys []string
	var qtys, costs, returnedQty, returnedValue []float64
	rows, err := decodeRowArray(gr["items"])
	if err != nil {
		return nil, err
	}
	for _, it := range rows {
		returnedQty = append(returnedQty, conv.ToFloat64(it["returned_quantity"]))
		returnedValue = append(returnedValue, conv.ToFloat64(it["returned_value"]))
		key := productKey(crud.Stringify(it["product_id"]), firstNonEmptyString(crud.Stringify(it["variant_id"]), crud.Stringify(it["product_variant_id"])))
		cost := conv.ToFloat64(it["unit_cost"])
		if cost <= 0 {
			cost = poCosts[key]
		}
		keys = append(keys, key)
		qtys = append(qtys, conv.ToFloat64(it["quantity"]))
		costs = append(costs, cost)
	}
	out := make([]receiptAccrualLine, 0, len(keys))
	for i, v := range allocateReceiptValue(journalTotal, qtys, costs, decimals) {
		// Goods sent back to the supplier are no longer there to bill: their
		// return debited goods received not invoiced with what they accrued.
		qty := money.Round(qtys[i]-returnedQty[i], money.MaxDecimals)
		if qty <= 0 {
			qty, v = 0, 0
		} else {
			v = math.Max(money.Round(v-returnedValue[i], decimals), 0)
		}
		out = append(out, receiptAccrualLine{Key: keys[i], Qty: qty, Value: v})
	}
	return out, nil
}

type poLine struct {
	key      string
	unitCost float64
}

// purchaseOrderLines returns the received PO lines with their net unit cost
// (the line's net value per ordered unit), which values a goods receipt line
// that carries no cost of its own.
func (s *DefaultService) purchaseOrderLines(ctx context.Context, tenantID, companyID, poID string) ([]poLine, error) {
	filters := pagination.SkipTotal(map[string]any{
		"tenant_id": tenantID, "company_id": companyID, "purchase_order_id": poID,
	})
	rows, err := pagination.ScanCapped(0, func(limit, offset int32) ([]map[string]any, error) {
		page, _, listErr := s.Repo().List(ctx, "PurchaseOrderItem", filters, limit, offset)
		return page, listErr
	})
	if err != nil {
		return nil, fmt.Errorf("list purchase order lines: %w", err)
	}
	if len(rows) == 0 {
		return []poLine{}, nil
	}
	// Line totals are rounded to the order currency's minor units.
	po, err := s.Repo().Get(ctx, "PurchaseOrder", poID)
	if err != nil {
		return nil, fmt.Errorf("load purchase order: %w", err)
	}
	base, err := s.companyBaseCurrency(ctx, tenantID, companyID)
	if err != nil {
		return nil, err
	}
	d := money.Decimals(documentCurrency(po, base))
	out := make([]poLine, 0, len(rows))
	for _, r := range rows {
		ordered := conv.ToFloat64(r["quantity"])
		if conv.ToFloat64(r["received_quantity"]) <= 0 {
			continue
		}
		// The stored line_total when it is a plausible net, else quantity x
		// unit price less the line discount.
		cost := conv.ToFloat64(r["unit_price"])
		if ordered > 0 {
			gross := packs.Gross(r)
			net := gross - conv.ToFloat64(r["discount_amount"])
			if lt := conv.ToFloat64(r["line_total"]); lt > 0 && money.ToMinor(lt, d) <= money.ToMinor(gross, d) {
				net = lt
			}
			cost = net / ordered
		}
		out = append(out, poLine{
			key:      productKey(crud.Stringify(r["product_id"]), crud.Stringify(r["product_variant_id"])),
			unitCost: math.Max(cost, 0),
		})
	}
	return out, nil
}
