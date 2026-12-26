package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/defaultwarehouse"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/catalogrow"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Stock references of a web sales invoice (the issue and its void restock)
// and of a sales credit note (the return restock and its void).
const (
	invoiceStockReference        = "invoice"
	invoiceVoidStockReference    = "invoice_void"
	creditNoteStockReference     = "credit_note"
	creditNoteVoidStockReference = plugincaps.StockReferenceCreditNoteVoid
	invoiceCOGSAccount           = "cost_of_goods_sold"
)

// invoiceStockLine is one stocked invoice line to issue.
type invoiceStockLine struct {
	ProductID   string
	VariantID   string
	WarehouseID string
	Quantity    float64
	// bundled is how much of Quantity is inside bundles: the document names no
	// batches for it.
	bundled float64
	documentPicks
}

// decodeInvoiceItems reads an invoice's items column (a JSON array of lines).
func decodeInvoiceItems(raw any) ([]map[string]any, error) {
	var encoded []byte
	switch v := raw.(type) {
	case nil:
		return nil, nil
	case string:
		encoded = []byte(v)
	case []byte:
		encoded = v
	case json.RawMessage:
		encoded = v
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return nil, apperr.Validation("invoice items must be a JSON list")
		}
		encoded = b
	}
	var rows []map[string]any
	if err := json.Unmarshal(encoded, &rows); err != nil {
		return nil, apperr.Validation("invoice items must be a JSON list")
	}
	if rows == nil {
		return nil, apperr.Validation("invoice items must be a JSON list")
	}
	for i, row := range rows {
		if row == nil {
			return nil, apperr.Validation(fmt.Sprintf("invoice item %d must be an object", i+1))
		}
	}
	return rows, nil
}

// invoiceItemLines sums the invoice's product lines per product, variant and
// warehouse (the line's own, else the invoice's), less what deliveries of its
// sales order already sent.
func invoiceItemLines(invoice map[string]any) ([]invoiceStockLine, error) {
	items, err := decodeInvoiceItems(invoice["items"])
	if err != nil {
		return nil, err
	}
	if items, err = itemsToShip(invoice, items); err != nil {
		return nil, err
	}
	return stockLinesFromItems(items, strings.TrimSpace(conv.AsString(invoice["warehouse_id"])))
}

func stockLinesFromItems(items []map[string]any, headerWarehouse string) ([]invoiceStockLine, error) {
	var out []invoiceStockLine
	index := map[string]int{}
	for i, item := range items {
		productID := strings.TrimSpace(conv.AsString(item["product_id"]))
		// A no_stock line bills a booking's fee: nothing is handed over.
		if productID == "" || conv.ToBool(item["no_stock"]) {
			continue
		}
		qty, ok := conv.AsFloat64(item["quantity"])
		if !ok || qty <= 0 {
			return nil, apperr.Validation(fmt.Sprintf("invoice item %d needs a positive quantity", i+1))
		}
		variantID := strings.TrimSpace(conv.AsString(conv.FirstNonNil(item["variant_id"], item["product_variant_id"])))
		warehouseID := strings.TrimSpace(conv.AsString(item["warehouse_id"]))
		if warehouseID == "" {
			warehouseID = headerWarehouse
		}
		var picks documentPicks
		if err := conv.ToStruct(item, &picks); err != nil {
			return nil, apperr.Validation(fmt.Sprintf("the serial numbers or batches of invoice item %d cannot be read", i+1))
		}
		key := productID + "|" + variantID + "|" + warehouseID
		if i, ok := index[key]; ok {
			out[i].Quantity += qty
			out[i].SerialNumbers = append(out[i].SerialNumbers, picks.SerialNumbers...)
			out[i].Batches = append(out[i].Batches, picks.Batches...)
			continue
		}
		index[key] = len(out)
		out = append(out, invoiceStockLine{ProductID: productID, VariantID: variantID, WarehouseID: warehouseID, Quantity: qty, documentPicks: picks})
	}
	return out, nil
}

// stockedInvoiceLines keeps the lines of products the company stocks:
// services, non-inventory and untracked products do not move stock.
// inbound is true for goods coming back (a credit note's restock): an
// archived product is then accepted, as it was sold before it was archived.
// Goods going out (issuing an invoice) still need a live product.
func (s *DefaultService) stockedInvoiceLines(ctx context.Context, companyID string, lines []invoiceStockLine, inbound bool) ([]invoiceStockLine, error) {
	if len(lines) == 0 {
		return nil, nil
	}
	ids := make([]string, 0, len(lines))
	seen := map[string]bool{}
	for _, l := range lines {
		if l.ProductID == "" || seen[l.ProductID] {
			continue
		}
		seen[l.ProductID] = true
		ids = append(ids, l.ProductID)
	}
	byID := make(map[string]map[string]any, len(ids))
	const batchSize = 500
	for start := 0; start < len(ids); start += batchSize {
		batch := ids[start:min(start+batchSize, len(ids))]
		filters := pagination.SkipTotal(map[string]any{"id": map[string]any{"$in": batch}, "company_id": companyID})
		if inbound {
			filters = withArchived(filters)
		}
		rows, _, err := s.Repo().List(ctx, "Product", filters, int32(len(batch)), 0)
		if err != nil {
			return nil, fmt.Errorf("load invoice products: %w", err)
		}
		for _, product := range rows {
			byID[conv.AsString(product["id"])] = product
		}
	}
	out := lines[:0:0]
	for _, l := range lines {
		product := byID[l.ProductID]
		if product == nil {
			return nil, apperr.Validation(fmt.Sprintf("invoice product %s was not found", l.ProductID))
		}
		if catalogrow.ProductTracksStock(product) {
			out = append(out, l)
		}
	}
	return out, nil
}

// invoiceDefaultWarehouse is the warehouse a line ships from when neither it
// nor its invoice names one: the company's only active warehouse, else its
// default ship-from warehouse (Settings, Sales & CRM), else the warehouse a
// confirmed order's goods are set aside in.
func (s *DefaultService) invoiceDefaultWarehouse(ctx context.Context, scope tenant.ResolvedScope) (string, error) {
	rows, _, err := s.Repo().List(ctx, "Warehouse", map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "is_active": true, "__skip_total": true,
	}, 2, 0)
	if err != nil {
		return "", fmt.Errorf("list warehouses: %w", err)
	}
	switch len(rows) {
	case 0:
		return "", apperr.Validation("the company has no active warehouse to ship the invoice's goods from")
	case 1:
		return conv.AsString(rows[0]["id"]), nil
	}
	settings, err := salessettings.Load(ctx, s.Repo(), scope.CompanyID)
	if err != nil {
		return "", err
	}
	if settings.DefaultWarehouseID != "" {
		chosen, _, err := s.Repo().List(ctx, "Warehouse", map[string]any{
			"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "is_active": true,
			"id": settings.DefaultWarehouseID, "__skip_total": true,
		}, 1, 0)
		if err != nil {
			return "", fmt.Errorf("load the default warehouse: %w", err)
		}
		if len(chosen) == 1 {
			return settings.DefaultWarehouseID, nil
		}
	}
	return defaultwarehouse.ID(ctx, scope.CompanyID, s.warehouses.List)
}

func (s *DefaultService) invoiceStockItems(ctx context.Context, scope tenant.ResolvedScope, lines []invoiceStockLine, direction float64) ([]types.StockUpdateItem, error) {
	items := make([]types.StockUpdateItem, 0, len(lines))
	var defaultWarehouse string
	for _, line := range lines {
		warehouseID := line.WarehouseID
		if warehouseID == "" {
			if defaultWarehouse == "" {
				var err error
				defaultWarehouse, err = s.invoiceDefaultWarehouse(ctx, scope)
				if err != nil {
					return nil, err
				}
			}
			warehouseID = defaultWarehouse
		}
		items = append(items, types.StockUpdateItem{
			ProductID: line.ProductID, VariantID: line.VariantID, WarehouseID: warehouseID,
			QuantityChange: direction * line.Quantity,
			SerialNumbers:  line.SerialNumbers, Batches: line.Batches,
		})
	}
	return items, nil
}

// invoiceMovements lists the stock movements recorded for the invoice under
// referenceType.
func (s *DefaultService) invoiceMovements(ctx context.Context, scope tenant.ResolvedScope, referenceType, invoiceID string) ([]map[string]any, error) {
	filters := pagination.SkipTotal(map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID,
		"reference_type": referenceType, "reference_id": invoiceID,
	})
	rows, err := pagination.ScanCapped(0, func(limit, offset int32) ([]map[string]any, error) {
		page, _, err := s.Repo().List(ctx, "StockMovement", filters, limit, offset)
		return page, err
	})
	if err != nil {
		return nil, fmt.Errorf("list invoice stock movements: %w", err)
	}
	return rows, nil
}

// IssueInvoiceStock relieves a web sales invoice's stocked lines in the
// caller's transaction: each line leaves the company's default warehouse at
// the product's average cost (recorded on the movement), under the product's
// negative-stock rule, and Dr cost of goods sold / Cr inventory is posted
// once. A line of a serial- or batch-tracked product names the serials or
// batches it ships; a bundle ships its parts. What the order's deliveries sent
// does not leave again: the journal moves its cost from goods delivered, not
// invoiced (billDeliveredGoods). A retry skips lines already issued and finds
// the journal posted. An invoice whose void inventory applied first ships
// nothing.
func (s *DefaultService) IssueInvoiceStock(ctx context.Context, invoice map[string]any) error {
	invoiceID := strings.TrimSpace(conv.AsString(invoice["id"]))
	if invoiceID == "" {
		return apperr.Validation("invoice id is required")
	}
	scope, err := tenant.ResolveScope(ctx, conv.AsString(invoice["tenant_id"]), conv.AsString(invoice["company_id"]))
	if err != nil {
		return err
	}
	return s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if err := claimInvoiceStockDocument(txCtx, scope, invoiceStockDocInvoice, invoiceID); err != nil {
			return err
		}
		if voided, err := invoiceStockVoided(txCtx, scope, invoiceStockDocInvoice, invoiceID); err != nil || voided {
			return err
		}
		delivered, deliveredBundles, err := s.billDeliveredGoods(txCtx, scope, invoice)
		if err != nil {
			return err
		}
		issued, err := s.invoiceMovements(txCtx, scope, invoiceStockReference, invoiceID)
		if err != nil {
			return err
		}
		if len(issued) == 0 {
			if err := recordShippedBundles(txCtx, scope, invoiceStockDocInvoice, invoiceID, deliveredBundles); err != nil {
				return err
			}
			parsed, err := invoiceItemLines(invoice)
			if err != nil {
				return err
			}
			orderID := strings.TrimSpace(conv.AsString(invoice["sales_order_id"]))
			kept, err := s.setAsideBundles(txCtx, scope, orderID)
			if err != nil {
				return err
			}
			parsed, bundles, err := s.expandBundles(txCtx, scope, parsed, kept, false)
			if err != nil {
				return err
			}
			allowArchived := len(kept) > 0 || orderID != ""
			lines, err := s.stockedInvoiceLines(txCtx, scope.CompanyID, parsed, allowArchived)
			if err != nil {
				return err
			}
			if len(lines) == 0 {
				return s.postInvoiceCOGS(txCtx, scope, invoice, nil, delivered, false)
			}
			items, err := s.invoiceStockItems(txCtx, scope, lines, -1)
			if err != nil {
				return err
			}
			if len(bundles) > 0 {
				if err := s.pickBundledBatches(txCtx, lines, items); err != nil {
					return err
				}
				deliveredBundles.addAll(bundles)
				if err := recordShippedBundles(txCtx, scope, invoiceStockDocInvoice, invoiceID, deliveredBundles); err != nil {
					return err
				}
			}
			if err := s.checkDocumentPicks(txCtx, items, nil); err != nil {
				return err
			}
			// A sales order's invoice ships what the order set aside; finance
			// releases what is left once the order is fully invoiced.
			for i := range items {
				items[i].ReservationRef = orderID
			}
			if err := s.lockOrderGoods(txCtx, scope, orderID, items); err != nil {
				return err
			}
			if _, err := s.AtomicStockUpdate(txCtx, types.AtomicStockUpdateRequest{
				TenantID: scope.TenantID, CompanyID: scope.CompanyID, Items: items,
				MovementType: "sale", ReferenceType: invoiceStockReference, ReferenceID: invoiceID,
				ReferenceNumber: conv.AsString(invoice["invoice_number"]),
				Reason:          "Invoice " + conv.AsString(invoice["invoice_number"]),
			}); err != nil {
				return err
			}
			if err := s.sellSerialsToInvoice(txCtx, scope, items, invoiceID); err != nil {
				return err
			}
			if issued, err = s.invoiceMovements(txCtx, scope, invoiceStockReference, invoiceID); err != nil {
				return err
			}
		}
		return s.postInvoiceCOGS(txCtx, scope, invoice, issued, delivered, false)
	})
}

// RestockVoidedInvoice puts back what IssueInvoiceStock issued for the
// invoice, at the cost it left at, and reverses its cost of goods sold, in
// the void's transaction. Goods a delivery sent stay with the customer, back to
// delivered, not invoiced. A retry finds the restock recorded. A void that
// arrives before the issue it reverses records that, so the issue skips.
func (s *DefaultService) RestockVoidedInvoice(ctx context.Context, invoice map[string]any) error {
	invoiceID := strings.TrimSpace(conv.AsString(invoice["id"]))
	if invoiceID == "" {
		return apperr.Validation("invoice id is required")
	}
	scope, err := tenant.ResolveScope(ctx, conv.AsString(invoice["tenant_id"]), conv.AsString(invoice["company_id"]))
	if err != nil {
		return err
	}
	return s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if err := claimInvoiceStockDocument(txCtx, scope, invoiceStockDocInvoice, invoiceID); err != nil {
			return err
		}
		issued, err := s.invoiceMovements(txCtx, scope, invoiceStockReference, invoiceID)
		if err != nil {
			return err
		}
		delivered, err := s.unbillDeliveredGoods(txCtx, scope, invoice)
		if err != nil {
			return err
		}
		if len(issued) == 0 {
			if len(delivered) > 0 {
				return s.postInvoiceCOGS(txCtx, scope, invoice, nil, delivered, true)
			}
			return recordInvoiceStockVoid(txCtx, scope, invoiceStockDocInvoice, invoice, invoiceID)
		}
		items, reversed, err := s.reversalItems(txCtx, scope, issued, invoiceVoidStockReference, invoiceID, true)
		if err != nil {
			return err
		}
		if _, err := s.AtomicStockUpdate(txCtx, types.AtomicStockUpdateRequest{
			TenantID: scope.TenantID, CompanyID: scope.CompanyID, Items: items,
			MovementType: "void_reversal", ReferenceType: invoiceVoidStockReference, ReferenceID: invoiceID,
			ReferenceNumber: conv.AsString(invoice["invoice_number"]),
			Reason:          "Void of invoice " + conv.AsString(invoice["invoice_number"]),
		}); err != nil {
			return err
		}
		if !reversed {
			if err := s.takeSerialsBackFromInvoice(txCtx, scope, items, invoiceID); err != nil {
				return err
			}
		}
		return s.postInvoiceCOGS(txCtx, scope, invoice, issued, delivered, true)
	})
}

// restockItemFromMovement reverses an issued or restocked movement. Stock
// coming back re-enters at the cost recorded on that movement (a zero cost
// too), so the void moves inventory value by exactly what its journal
// reverses. Stock going out (a credit note's void) leaves at the current
// average like any issue, and is journaled from the movement it records.
func restockItemFromMovement(m map[string]any, inbound bool) types.StockUpdateItem {
	item := types.StockUpdateItem{
		ProductID:      conv.AsString(m["product_id"]),
		VariantID:      conv.AsString(m["product_variant_id"]),
		WarehouseID:    conv.AsString(m["warehouse_id"]),
		QuantityChange: -math.Abs(conv.ToFloat64(m["quantity"])),
		SerialNumbers:  splitMovementSerials(m["serial_number"]),
	}
	if inbound {
		item.QuantityChange = -item.QuantityChange
		item.UnitCost = math.Abs(conv.ToFloat64(m["unit_cost"]))
		item.UnitCostProvided = true
	}
	return item
}

// invoiceCOGSValues values the issued movements at the cost recorded on them,
// the total rounded to the base currency's decimals.
func invoiceCOGSValues(issued []map[string]any, decimals int) ([]plugincaps.ProductValue, []string, float64) {
	values := make([]plugincaps.ProductValue, 0, len(issued))
	ids := make([]string, 0, len(issued))
	var total float64
	for _, m := range issued {
		value := math.Abs(conv.ToFloat64(m["quantity"])) * math.Abs(conv.ToFloat64(m["unit_cost"]))
		if value <= 0 {
			continue
		}
		pid := conv.AsString(m["product_id"])
		values = append(values, plugincaps.ProductValue{ProductID: pid, Value: value})
		ids = append(ids, pid)
		total += value
	}
	return values, ids, money.Round(total, decimals)
}

// invoiceCOGSLines books total as Dr cost of goods sold / Cr the products'
// inventory accounts, or the reverse for a void.
func invoiceCOGSLines(values []plugincaps.ProductValue, accounts map[string]string, total float64, decimals int, reverse bool, desc string) []plugincaps.JournalLine {
	if total <= 0 {
		return nil
	}
	cogs := plugincaps.JournalLine{AccountID: invoiceCOGSAccount, Description: desc}
	if reverse {
		cogs.Credit = total
		return append(plugincaps.InventoryJournalLines(values, accounts, total, decimals, true, desc), cogs)
	}
	cogs.Debit = total
	return append([]plugincaps.JournalLine{cogs}, plugincaps.InventoryJournalLines(values, accounts, total, decimals, false, desc)...)
}

func (s *DefaultService) postInvoiceCOGS(ctx context.Context, scope tenant.ResolvedScope, invoice map[string]any, issued []map[string]any, delivered []deliveredGoods, reverse bool) error {
	if s.finance == nil {
		return nil
	}
	repo := s.deps.CRUD
	decimals, err := plugincaps.CompanyDecimals(ctx, repo, scope.CompanyID)
	if err != nil {
		return err
	}
	values, ids, total := invoiceCOGSValues(issued, decimals)
	sent := deliveredGoodsTotal(delivered, decimals)
	if total <= 0 && sent <= 0 {
		return nil
	}
	invoiceID := conv.AsString(invoice["id"])
	number := conv.AsString(invoice["invoice_number"])
	desc, key := "Cost of goods sold, invoice "+number, "invoice-cogs:"+invoiceID
	if reverse {
		desc, key = "Cost of goods sold reversed, void of invoice "+number, "invoice-cogs-void:"+invoiceID
	}
	return s.postCOGSJournal(ctx, scope, invoiceID, number, conv.AsString(invoice["cost_center_id"]), values, ids, total, sent, decimals, reverse, desc, key, documentPostingDate(invoice, reverse))
}

// documentPostingDate dates a document's cost journal on the document's date,
// the day its revenue is booked (finance dates the invoice journal the same
// way); a void is booked when it happens.
func documentPostingDate(doc map[string]any, void bool) time.Time {
	if void {
		return time.Time{}
	}
	switch v := doc["invoice_date"].(type) {
	case time.Time:
		return v
	case *time.Time:
		if v != nil {
			return *v
		}
	}
	raw := strings.TrimSpace(conv.AsString(doc["invoice_date"]))
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t
	}
	if t, err := time.Parse(time.DateOnly, raw); err == nil {
		return t
	}
	return time.Time{}
}

// postCOGSJournal books total between cost of goods sold and the products'
// inventory accounts, and delivered between it and goods delivered, not
// invoiced (reverse: back into them), once per dedupe key, in the cost center
// of the document its revenue is in.
func (s *DefaultService) postCOGSJournal(
	ctx context.Context,
	scope tenant.ResolvedScope,
	documentID, documentNumber, costCenterID string,
	values []plugincaps.ProductValue,
	ids []string,
	total, delivered float64,
	decimals int,
	reverse bool,
	desc, key string,
	date time.Time,
) error {
	repo := s.deps.CRUD
	accounts, err := plugincaps.InventoryAccounts(ctx, repo, scope.TenantID, scope.CompanyID, ids)
	if err != nil {
		return fmt.Errorf("classify invoiced products: %w", err)
	}
	invoiceID := documentID
	_, err = plugincaps.PostJournalSideEffect(ctx, s.finance, plugincaps.JournalSideEffectConfig{
		CompanyID:       scope.CompanyID,
		Description:     desc,
		DedupeKey:       key,
		ReferenceType:   "invoice",
		ReferenceID:     invoiceID,
		ReferenceNumber: documentNumber,
		Date:            date,
		Lines:           withDeliveredGoods(invoiceCOGSLines(values, accounts, total, decimals, reverse, desc), delivered, decimals, reverse, desc),
		CostSource:      plugincaps.CostSource{CostCenterID: costCenterID},
	})
	return err
}
