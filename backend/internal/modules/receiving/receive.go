package receiving

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	receivingservice "github.com/LinearBits/linear-erp/internal/modules/receiving/service"
	receivingtypes "github.com/LinearBits/linear-erp/internal/modules/receiving/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/inventorysettings"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/journalpost"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// goodsReceiptMovementType is the stock movement (and reference) type of a
// goods receipt.
const goodsReceiptMovementType = "goods_receipt"

// NewReceiver posts goods receipts through inventory.stock and finance.post.
func NewReceiver(deps pluginkit.ServiceDeps) receivingservice.Receiver {
	return newReceiver(deps, newGoodsReceiptStore(deps))
}

func newReceiver(deps pluginkit.ServiceDeps, receipts goodsReceiptStore) *receiver {
	return &receiver{
		inventory: pluginkit.InventoryStockFromRegistry(deps.Registry),
		finance:   journalpost.DeferringPost(deps.Registry, deps.Outbox),
		auth:      pluginkit.AuthorizationFromRegistry(deps.Registry),
		crud:      deps.CRUD,
		receipts:  receipts,
	}
}

type receiver struct {
	inventory plugincaps.InventoryPort
	finance   plugincaps.FinancePostPort
	auth      plugincaps.AuthorizationPort
	crud      plugincaps.CRUDPort
	receipts  goodsReceiptStore
}

// receiptScope is the caller's tenant, company and user; receipts are always
// posted in the caller's company.
type receiptScope struct {
	TenantID, CompanyID, UserID string
}

func scopeFrom(ctx context.Context) (receiptScope, error) {
	s := tenant.FromContext(ctx)
	scope := receiptScope{
		TenantID:  strings.TrimSpace(s.TenantID),
		CompanyID: strings.TrimSpace(s.CompanyID),
		UserID:    strings.TrimSpace(s.UserID),
	}
	if scope.TenantID == "" || scope.CompanyID == "" {
		return scope, apperr.Forbidden("receiving goods needs a company")
	}
	return scope, nil
}

// receiptLine is one goods receipt line as stored in goods_receipts.items
// (finance matches bills against product/variant/quantity/unit_cost; landed
// cost allocates over them). UnitCost is in the receipt's document currency.
type receiptLine struct {
	PurchaseOrderLineID string   `json:"po_line_id,omitempty"`
	ProductID           string   `json:"product_id"`
	VariantID           string   `json:"variant_id,omitempty"`
	ProductName         string   `json:"product_name,omitempty"`
	WarehouseID         string   `json:"warehouse_id"`
	Quantity            float64  `json:"quantity"`
	UnitCost            float64  `json:"unit_cost"`
	BillUnitPrice       float64  `json:"bill_unit_price,omitempty"`
	BillAmount          *float64 `json:"bill_amount,omitempty"`
	// How the line was counted when it came in packs, and the cost of one
	// (a receipt without an order: an order's lines carry its own terms).
	receivingtypes.InPacks
	PackCost *float64 `json:"pack_cost,omitempty"`
	// ReturnedQuantity is how much of the line went back to the supplier;
	// ReturnedValue what the receipt had accrued for it, in the company
	// currency. A bill of the receipt matches only what is left.
	ReturnedQuantity float64 `json:"returned_quantity,omitempty"`
	ReturnedValue    float64 `json:"returned_value,omitempty"`
	receivingtypes.Tracking
}

// receiptDate parses an optional YYYY-MM-DD date as that day in the company's
// time zone (now when empty): the receipt, its stock movements, journal and
// draft bill are then dated the day the company received the goods, wherever
// the server runs.
func receiptDate(raw string, loc *time.Location) (time.Time, error) {
	d := strings.TrimSpace(raw)
	if loc == nil {
		loc = time.UTC
	}
	// In the company's zone: the receipt's exchange rate is that of the
	// company's day, as its journal and bill are, not the server's.
	now := time.Now().In(loc)
	if d == "" {
		return now, nil
	}
	parsed, err := time.ParseInLocation(time.DateOnly, d, loc)
	if err != nil {
		return time.Time{}, apperr.Validation("received_date must be a date (YYYY-MM-DD)")
	}
	// Goods cannot be received on a day the company has not reached yet.
	if parsed.After(now) {
		return time.Time{}, apperr.Validation("received_date cannot be in the future")
	}
	return parsed, nil
}

func validQuantity(q float64) bool { return q > 0 && !math.IsInf(q, 0) }

func validStockQuantity(q float64) bool {
	return validQuantity(q) && plugincaps.StockQuantityFitsScale(q)
}

// purchasingRules reads the company's purchasing settings: whether every
// receipt leaves a draft supplier bill (on by default) and how far a receipt
// may exceed its order (not at all by default).
func (r *receiver) purchasingRules(ctx context.Context, scope receiptScope) (inventorysettings.Purchasing, error) {
	settings, err := inventorysettings.ReadPurchasing(ctx, r.crud, scope.TenantID, scope.CompanyID)
	if err != nil {
		return inventorysettings.Purchasing{}, fmt.Errorf("read purchasing settings: %w", err)
	}
	return settings, nil
}

// defaultReceivingWarehouse is where a receipt that names no warehouse goes:
// the one its order is for, then the company's receiving warehouse (Settings →
// Purchasing), whichever is active, else the company's default (oldest active)
// warehouse.
func (r *receiver) defaultReceivingWarehouse(ctx context.Context, scope receiptScope, orderFor string, rules inventorysettings.Purchasing) (string, error) {
	for _, id := range []string{orderFor, rules.DefaultWarehouseID} {
		if id == "" {
			continue
		}
		err := r.receipts.CheckWarehouse(ctx, scope, id)
		if err == nil {
			return id, nil
		}
		if !apperr.IsBadRequest(err) {
			return "", err
		}
	}
	return r.receipts.DefaultWarehouseID(ctx, scope)
}

// ReceivePurchaseOrder receives goods against a purchase order into the chosen
// warehouse. In one transaction it locks the order and its lines, records the
// goods receipt, posts the stock at each line's net unit cost (in base
// currency) with the receipt journal, adds the received quantities to the
// order lines and derives the order status (partially_received / received).
// Receiving more than a line has open is refused, unless the company's own
// variance rule lets it in; a retry with the same receipt_id posts nothing
// twice.
func (r *receiver) ReceivePurchaseOrder(ctx context.Context, req receivingtypes.ReceivePurchaseOrderRequest) (receivingtypes.ReceivePurchaseOrderResult, error) {
	var out receivingtypes.ReceivePurchaseOrderResult
	scope, err := scopeFrom(ctx)
	if err != nil {
		return out, err
	}
	req.PurchaseOrderID = strings.TrimSpace(req.PurchaseOrderID)
	req.ReceiptID = strings.TrimSpace(req.ReceiptID)
	req.WarehouseID = strings.TrimSpace(req.WarehouseID)
	switch {
	case req.PurchaseOrderID == "":
		return out, apperr.Validation("purchase_order_id is required")
	case req.ReceiptID == "":
		return out, apperr.Validation("receipt_id is required")
	case len(req.Lines) == 0:
		return out, apperr.Validation("add at least one received line")
	}
	receivedAt, err := receiptDate(req.ReceivedDate, companyday.Location(ctx, r.crud, scope.CompanyID))
	if err != nil {
		return out, err
	}
	if r.receipts == nil {
		return out, apperr.ServiceUnavailable("goods receipt persistence is unavailable")
	}

	err = r.receipts.InTx(ctx, func(txCtx context.Context) error {
		po, poLines, err := r.receipts.LockPurchaseOrder(txCtx, scope, req.PurchaseOrderID)
		if err != nil {
			return err
		}
		if err := r.unpackOrderLines(txCtx, req.Lines, poLines); err != nil {
			return err
		}
		snapshot, alreadyPosted, err := r.receipts.PostedReceipt(txCtx, scope, req.ReceiptID, po.ID)
		if err != nil {
			return err
		}
		if req.WarehouseID == "" {
			req.WarehouseID = snapshot.WarehouseID
		}
		var rules inventorysettings.Purchasing
		if !alreadyPosted || req.WarehouseID == "" {
			rules, err = r.purchasingRules(txCtx, scope)
			if err != nil {
				return err
			}
		}
		if req.WarehouseID == "" {
			if req.WarehouseID, err = r.defaultReceivingWarehouse(txCtx, scope, po.WarehouseID, rules); err != nil {
				return err
			}
			if req.WarehouseID == "" {
				return apperr.Validation("choose the warehouse the goods are received into")
			}
		}
		head := receiptHead{
			ID: req.ReceiptID, PurchaseOrderID: po.ID, PurchaseOrderNumber: po.OrderNumber,
			WarehouseID: req.WarehouseID, SupplierID: po.SupplierID, SupplierName: po.SupplierName,
			ReceivedAt: receivedAt, ReceivedDateExplicit: strings.TrimSpace(req.ReceivedDate) != "",
			Notes: strings.TrimSpace(req.Notes), Currency: firstNonBlank(snapshot.Currency, po.Currency), PaymentTerms: po.PaymentTerms,
		}
		head.NoBill = !rules.AutoBillOnReceipt
		if strings.TrimSpace(head.Currency) == "" {
			if head.Currency, err = plugincaps.CompanyCurrency(txCtx, r.crud, scope.CompanyID); err != nil {
				return err
			}
		}
		posted, number, previousLines, err := r.receipts.BeginReceipt(txCtx, scope, head)
		if err != nil {
			return err
		}
		head.Number = number
		out = receivingtypes.ReceivePurchaseOrderResult{
			ReceiptID: req.ReceiptID, ReceiptNumber: head.Number, BillID: headBillID(head),
			PurchaseOrderID: po.ID, PurchaseOrderStatus: po.Status,
		}
		if posted {
			if !receiptLinesMatch(len(req.Lines), previousLines, func(i int, line receiptLine) bool {
				requested := req.Lines[i]
				lineID := strings.TrimSpace(requested.PurchaseOrderLineID)
				productID := strings.TrimSpace(requested.ProductID)
				variantID := strings.TrimSpace(requested.VariantID)
				if lineID == "" && productID == "" {
					return false
				}
				return line.WarehouseID == req.WarehouseID && validStockQuantity(line.Quantity) && validStockQuantity(requested.Quantity) &&
					money.Round(line.Quantity, money.MaxDecimals) == money.Round(requested.Quantity, money.MaxDecimals) &&
					(lineID == "" || lineID == line.PurchaseOrderLineID) &&
					(productID == "" || productID == line.ProductID) &&
					(variantID == "" || variantID == line.VariantID) &&
					sameReceiptTracking(requested.Tracking, line.Tracking)
			}) {
				return apperr.Conflict("receipt_id is already used with different lines")
			}
			decimals, err := r.currencyDecimals(txCtx, scope, head.Currency)
			if err != nil {
				return err
			}
			if out.Total, err = receiptDocumentTotal(previousLines, decimals); err != nil {
				return err
			}
			if out.BillID, err = r.receipts.PostedReceiptBillID(txCtx, scope, req.ReceiptID); err != nil {
				return err
			}
			out.AlreadyReceived = true
			return nil
		}
		switch po.Status {
		case "approved", "sent", "partially_received":
		case "received":
			return apperr.Conflict("purchase order is already fully received")
		default:
			return apperr.Conflict("purchase order " + po.OrderNumber + " is " + po.Status + "; only approved or sent orders can be received")
		}
		if err := r.receipts.CheckWarehouse(txCtx, scope, req.WarehouseID); err != nil {
			return err
		}
		allowance := rules.OverReceiptPct
		lines, err := resolvePurchaseOrderLines(req.Lines, poLines, req.WarehouseID, allowance)
		var aboveSetting error
		if apperr.IsConflict(err) {
			// More than the setting allows: the company's own rule may let it in.
			aboveSetting, allowance = err, inventorysettings.MaxOverReceiptPct
			if lines, err = resolvePurchaseOrderLines(req.Lines, poLines, req.WarehouseID, allowance); err != nil {
				return aboveSetting
			}
		}
		if err != nil {
			return err
		}
		policyCtx, decisions := logicinvoke.WithDecisions(txCtx)
		warnings, err := checkReceivingVariancePolicy(policyCtx, r.auth, lines, poLines, rules.OverReceiptPct, aboveSetting)
		if err != nil {
			return err
		}
		out.Warnings = warnings
		decimals, err := r.currencyDecimals(txCtx, scope, head.Currency)
		if err != nil {
			return err
		}
		if err := r.allocatePurchaseBillAmounts(txCtx, scope, po.ID, lines, poLines, decimals); err != nil {
			return err
		}
		if err := r.recordTracking(txCtx, scope, head, lines); err != nil {
			return err
		}
		if err := r.postStockAndJournal(txCtx, scope, req.ReceiptID, head.Number, lines, po.Currency, receivedAt); err != nil {
			return err
		}
		received := make(map[string]float64, len(lines))
		for _, l := range lines {
			received[l.PurchaseOrderLineID] = money.Round(received[l.PurchaseOrderLineID]+l.Quantity, money.MaxDecimals)
		}
		if out.Total, err = receiptDocumentTotal(lines, decimals); err != nil {
			return err
		}
		if out.PurchaseOrderStatus, err = r.receipts.ApplyPurchaseOrderReceipt(txCtx, scope, po.ID, received, allowance); err != nil {
			return err
		}
		if err := r.receipts.MarkReceived(txCtx, scope, req.ReceiptID, lines); err != nil {
			return err
		}
		decided := decisions.List()
		if len(decided) > 0 || len(warnings) > 0 {
			policyPayload := map[string]any{}
			if len(decided) > 0 {
				policyPayload[logicinvoke.DecisionsField] = decided
			}
			if len(warnings) > 0 {
				policyPayload["variance_warnings"] = warnings
			}
			if err := r.receipts.SaveReceiptPolicy(txCtx, scope, req.ReceiptID, policyPayload); err != nil {
				return err
			}
		}
		if !head.NoBill {
			if err := r.receipts.CreateDraftBill(txCtx, scope, receiptBill(head, lines, decimals, "", req.Notes)); err != nil {
				return err
			}
		}
		return publishReceiptPostedWithPolicy(txCtx, head, out.Total, po.Status, out.PurchaseOrderStatus, decisions.List(), warnings)
	})
	if err != nil {
		return receivingtypes.ReceivePurchaseOrderResult{}, err
	}
	return out, nil
}

// resolvePurchaseOrderLines uses po_line_id or a unique open product/variant
// match. It uses that order line's net unit cost and enforces its open
// balance: what was ordered less what was received, plus the company's
// over-receipt allowance (overReceiptPct of the ordered quantity).
func resolvePurchaseOrderLines(requested []receivingtypes.ReceivePurchaseOrderLine, poLines []orderLine, warehouseID string, overReceiptPct float64) ([]receiptLine, error) {
	open := make(map[string]int64, len(poLines))
	due := make(map[string]int64, len(poLines))
	byID := make(map[string]orderLine, len(poLines))
	for _, l := range poLines {
		ordered := money.ToMinor(l.Ordered, money.MaxDecimals)
		received := money.ToMinor(l.Received, money.MaxDecimals)
		open[l.ID] = receiptLimit(l, overReceiptPct) - received
		due[l.ID] = ordered - received
		byID[l.ID] = l
	}
	out := make([]receiptLine, 0, len(requested))
	for i, req := range requested {
		if !validQuantity(req.Quantity) {
			return nil, apperr.Validation(fmt.Sprintf("line %d: the received quantity must be greater than zero", i+1))
		}
		if !validStockQuantity(req.Quantity) {
			return nil, apperr.Validation(fmt.Sprintf("line %d: the received quantity supports at most four decimal places", i+1))
		}
		quantity := money.ToMinor(req.Quantity, money.MaxDecimals)
		if quantity <= 0 {
			return nil, apperr.Validation(fmt.Sprintf("line %d: the received quantity is below the supported precision", i+1))
		}
		lineID := strings.TrimSpace(req.PurchaseOrderLineID)
		productID, variantID := strings.TrimSpace(req.ProductID), strings.TrimSpace(req.VariantID)
		if lineID == "" {
			if productID == "" {
				return nil, apperr.Validation(fmt.Sprintf("line %d: po_line_id or product_id is required", i+1))
			}
			// A line still short of its order first; the over-receipt
			// allowance only when no matching line is short.
			for _, allowance := range []bool{false, true} {
				for _, l := range poLines {
					left := open[l.ID]
					if !allowance {
						left = due[l.ID]
					}
					if l.ProductID == productID && (variantID == "" || l.VariantID == variantID) && left > 0 {
						if lineID != "" {
							return nil, apperr.Validation(fmt.Sprintf("line %d: po_line_id is required when multiple open order lines match product %s", i+1, productID))
						}
						lineID = l.ID
					}
				}
				if lineID != "" || overReceiptPct == 0 {
					break
				}
			}
			if lineID == "" {
				return nil, apperr.Conflict(fmt.Sprintf("line %d: the purchase order has no open line for product %s", i+1, productID))
			}
		}
		pl, ok := byID[lineID]
		if !ok {
			return nil, apperr.Validation(fmt.Sprintf("line %d: %s is not a line of this purchase order", i+1, lineID))
		}
		if productID != "" && productID != pl.ProductID || variantID != "" && variantID != pl.VariantID {
			return nil, apperr.Validation(fmt.Sprintf("line %d: product or variant does not match po_line_id", i+1))
		}
		if !(pl.UnitCost >= 0) || math.IsInf(pl.UnitCost, 0) {
			return nil, apperr.Validation(fmt.Sprintf("line %d: the purchase order unit cost must be finite and non-negative", i+1))
		}
		if quantity > open[lineID] {
			return nil, apperr.Conflict(fmt.Sprintf("line %d: receiving %v of %s exceeds the %v still open on the order",
				i+1, req.Quantity, pl.Name(), money.FromMinor(max(open[lineID], 0), money.MaxDecimals)))
		}
		open[lineID] -= quantity
		due[lineID] -= quantity
		out = append(out, receiptLine{
			PurchaseOrderLineID: pl.ID, ProductID: pl.ProductID, VariantID: pl.VariantID, ProductName: pl.Description,
			WarehouseID: warehouseID, Quantity: money.FromMinor(quantity, money.MaxDecimals), UnitCost: pl.UnitCost,
			BillUnitPrice: pl.BillUnitPrice, Tracking: req.Tracking,
			InPacks: orderedPacks(req.InPacks, pl, money.FromMinor(quantity, money.MaxDecimals)),
		})
	}
	return out, nil
}

// receiptLimit is the most an order line may have received with an over-receipt
// allowance of overReceiptPct percent, in minor units.
func receiptLimit(line orderLine, overReceiptPct float64) int64 {
	factor := decimal.NewFromInt(1).Add(decimal.NewFromFloat(overReceiptPct).Shift(-2))
	return decimal.NewFromInt(money.ToMinor(line.Ordered, money.MaxDecimals)).Mul(factor).Floor().IntPart()
}

// firstNonBlank is the first value that is not blank.
func firstNonBlank(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
