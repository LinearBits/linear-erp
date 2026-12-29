package purchasing

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/pkg/inventorysettings"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

// lockPurchaseOrderSQL locks the purchase order header a receipt posts against.
const lockPurchaseOrderSQL = `SELECT po.id, LOWER(COALESCE(po.status, '')), COALESCE(po.currency, ''), COALESCE(po.supplier_id, ''),
			COALESCE(po.order_number, ''), COALESCE(v.name, ''),
			COALESCE(po.subtotal, (SELECT COALESCE(SUM(i.line_total), 0) FROM purchase_order_items i
				WHERE i.purchase_order_id = po.id AND i.tenant_id = po.tenant_id AND i.company_id = po.company_id AND i.deleted_at IS NULL))::float8,
			COALESCE(po.payment_terms, ''), COALESCE(po.tax_total, 0)::float8, COALESCE(po.discount_total, 0)::float8,
			COALESCE(po.warehouse_id, '')
		FROM purchase_orders po
		LEFT JOIN vendors v ON v.id = po.supplier_id AND v.tenant_id = po.tenant_id AND v.company_id = po.company_id
		WHERE po.id = $1 AND po.tenant_id::text = $2 AND po.company_id = $3 AND po.deleted_at IS NULL
		FOR UPDATE OF po`

const lockPurchaseOrderLinesSQL = `SELECT id, COALESCE(product_id, ''), COALESCE(product_variant_id, ''), COALESCE(description, ''),
			quantity::float8, COALESCE(received_quantity, 0)::float8, line_total::float8, COALESCE(tax_amount, 0)::float8,
			CASE WHEN pack_quantity IS NOT NULL THEN COALESCE(unit_of_measure, '') ELSE '' END, COALESCE(units_per_pack, 0)::float8
		FROM purchase_order_items
		WHERE purchase_order_id = $1 AND tenant_id::text = $2 AND company_id = $3 AND deleted_at IS NULL
		ORDER BY created_at, id
		FOR UPDATE`

const applyPurchaseOrderLineSQL = `UPDATE purchase_order_items poi
			SET received_quantity = COALESCE(poi.received_quantity, 0) + v.qty, updated_at = NOW()
		FROM unnest($1::text[], $2::numeric[]) AS v(id, qty)
		WHERE poi.id = v.id AND poi.purchase_order_id = $3 AND poi.tenant_id::text = $4 AND poi.company_id = $5 AND poi.deleted_at IS NULL
				AND v.qty > 0 AND COALESCE(poi.received_quantity, 0) + v.qty <= poi.quantity * (1 + $6::numeric / 100)`

const returnPurchaseOrderLineSQL = `UPDATE purchase_order_items poi
			SET received_quantity = COALESCE(poi.received_quantity, 0) - v.qty, updated_at = NOW()
		FROM unnest($1::text[], $2::numeric[]) AS v(id, qty)
		WHERE poi.id = v.id AND poi.purchase_order_id = $3 AND poi.tenant_id::text = $4 AND poi.company_id = $5 AND poi.deleted_at IS NULL
				AND v.qty > 0 AND COALESCE(poi.received_quantity, 0) >= v.qty`

const applyPurchaseOrderStatusSQL = `UPDATE purchase_orders po
		SET status = CASE WHEN open.has_open THEN 'partially_received' ELSE 'received' END,
			received_at = CASE WHEN open.has_open THEN po.received_at ELSE COALESCE(po.received_at, NOW()) END,
			updated_at = NOW(), version = COALESCE(version, 0) + 1
		FROM (SELECT EXISTS (
				SELECT 1 FROM purchase_order_items poi
				WHERE poi.purchase_order_id = $1 AND poi.tenant_id::text = $2 AND poi.company_id = $3
					AND poi.deleted_at IS NULL AND COALESCE(poi.received_quantity, 0) < poi.quantity
			) AS has_open) open
		WHERE po.id = $1 AND po.tenant_id::text = $2 AND po.company_id = $3 AND po.deleted_at IS NULL
		RETURNING po.status`

type purchasingReceivePort struct{}

// NewPurchasingReceivePort locks purchase orders and applies received quantities.
func NewPurchasingReceivePort() plugincaps.PurchasingReceivePort {
	return &purchasingReceivePort{}
}

func (p *purchasingReceivePort) q(ctx context.Context) (db.DBTX, error) {
	if tx := db.TxFromContext(ctx); tx != nil {
		return tx, nil
	}
	return nil, fmt.Errorf("purchase order receiving requires an active transaction")
}

func (p *purchasingReceivePort) LockPurchaseOrder(ctx context.Context, tenantID, companyID, purchaseOrderID string) (plugincaps.PurchaseOrderReceiptHead, []plugincaps.PurchaseOrderReceiptLine, error) {
	var po plugincaps.PurchaseOrderReceiptHead
	var approvedSubtotal, approvedTax, orderDiscount float64
	q, err := p.q(ctx)
	if err != nil {
		return po, nil, err
	}
	err = q.QueryRow(ctx, lockPurchaseOrderSQL, purchaseOrderID, tenantID, companyID).
		Scan(&po.ID, &po.Status, &po.Currency, &po.SupplierID, &po.OrderNumber, &po.SupplierName, &approvedSubtotal, &po.PaymentTerms, &approvedTax, &orderDiscount, &po.WarehouseID)
	if errors.Is(err, pgx.ErrNoRows) {
		return po, nil, apperr.NotFound("purchase order", purchaseOrderID)
	}
	if err != nil {
		return po, nil, fmt.Errorf("lock purchase order: %w", err)
	}
	rows, err := q.Query(ctx, lockPurchaseOrderLinesSQL, purchaseOrderID, tenantID, companyID)
	if err != nil {
		return po, nil, fmt.Errorf("lock purchase order lines: %w", err)
	}
	defer rows.Close()
	var lines []plugincaps.PurchaseOrderReceiptLine
	var nets, taxes []float64
	for rows.Next() {
		var l plugincaps.PurchaseOrderReceiptLine
		var approvedNet, lineTax float64
		if err := rows.Scan(&l.ID, &l.ProductID, &l.VariantID, &l.Description, &l.Ordered, &l.Received, &approvedNet, &lineTax, &l.Unit, &l.UnitsPerPack); err != nil {
			return po, nil, fmt.Errorf("read purchase order line: %w", err)
		}
		net, err := purchaseOrderReceiptLineNet(l, approvedNet)
		if err != nil {
			return po, nil, err
		}
		lines = append(lines, l)
		nets = append(nets, net)
		taxes = append(taxes, lineTax)
	}
	if err := rows.Err(); err != nil {
		return po, nil, fmt.Errorf("read purchase order lines: %w", err)
	}
	if err := applyReceiptPricing(lines, nets, taxes, approvedSubtotal, approvedTax, orderDiscount, money.Decimals(po.Currency)); err != nil {
		return po, nil, err
	}
	return po, lines, nil
}

func applyReceiptPricing(lines []plugincaps.PurchaseOrderReceiptLine, nets, taxes []float64, subtotal, tax, discount float64, decimals int) error {
	if len(lines) != len(nets) || len(lines) != len(taxes) {
		return apperr.Conflict("purchase order receipt pricing is incomplete")
	}
	var total, taxTotal int64
	for i, net := range nets {
		total += money.ToMinor(net, decimals)
		taxTotal += money.ToMinor(taxes[i], decimals)
	}
	subtotalMinor, taxMinor, discountMinor := money.ToMinor(subtotal, decimals), money.ToMinor(tax, decimals), money.ToMinor(discount, decimals)
	// Inclusive orders have tax inside the discounted line amounts the supplier quoted.
	// Compare the approved amounts instead of using settings that may have changed.
	if taxMinor <= 0 || subtotalMinor+taxMinor != total-discountMinor {
		return applyPurchaseOrderLineUnitCosts(lines, nets, subtotal, decimals)
	}
	if taxTotal != taxMinor {
		return apperr.Conflict("purchase order tax does not match its approved lines")
	}
	shares := money.Allocate(discountMinor, nets)
	for i := range lines {
		gross := money.ToMinor(nets[i], decimals) - shares[i]
		lineTax := money.ToMinor(taxes[i], decimals)
		if lineTax < 0 || lineTax > gross {
			return apperr.Conflict("purchase order line tax exceeds its approved amount")
		}
		lines[i].BillUnitPrice = money.FromMinor(gross, decimals) / lines[i].Ordered
		lines[i].UnitCost = money.FromMinor(gross-lineTax, decimals) / lines[i].Ordered
	}
	return nil
}

func (p *purchasingReceivePort) ApplyPurchaseOrderReceipt(ctx context.Context, tenantID, companyID, purchaseOrderID string, received map[string]float64, overReceiptPct float64) (string, error) {
	if len(received) == 0 {
		return "", apperr.Validation("at least one received purchase order line is required")
	}
	if !(overReceiptPct >= 0 && overReceiptPct <= inventorysettings.MaxOverReceiptPct) {
		return "", apperr.Validation("the over-receipt allowance must be from 0 to 100 percent")
	}
	storable := make(map[string]float64, len(received))
	for lineID, qty := range received {
		if strings.TrimSpace(lineID) == "" {
			return "", apperr.Validation("received purchase order line ID is required")
		}
		if qty <= 0 || !validate.NumericFitsScale(qty, 10, 4) {
			return "", apperr.Validation("received quantity must be positive, have at most four decimal places, and fit numeric(14,4)")
		}
		qty = money.Round(qty, money.MaxDecimals)
		if qty <= 0 || !validate.NumericFitsScale(qty, 10, 4) {
			return "", apperr.Validation("received quantity must be positive, have at most four decimal places, and fit numeric(14,4)")
		}
		storable[lineID] = qty
	}
	q, err := p.q(ctx)
	if err != nil {
		return "", err
	}
	lineIDs := make([]string, 0, len(storable))
	qtys := make([]float64, 0, len(storable))
	for lineID, qty := range storable {
		lineIDs = append(lineIDs, lineID)
		qtys = append(qtys, qty)
	}
	tag, err := q.Exec(ctx, applyPurchaseOrderLineSQL, lineIDs, qtys, purchaseOrderID, tenantID, companyID, overReceiptPct)
	if err != nil {
		return "", fmt.Errorf("update purchase order lines: %w", err)
	}
	if tag.RowsAffected() != int64(len(lineIDs)) {
		return "", apperr.Conflict("received quantity exceeds what the purchase order line has open (with the over-receipt allowance)")
	}
	var status string
	err = q.QueryRow(ctx, applyPurchaseOrderStatusSQL, purchaseOrderID, tenantID, companyID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperr.Conflict("purchase order changed while receiving")
	}
	if err != nil {
		return "", fmt.Errorf("update purchase order receipt status: %w", err)
	}
	if err := crud.PublishStatusChange(rulehooks.Settled(ctx), "PurchaseOrder", purchaseOrderID, nil, map[string]any{
		"id": purchaseOrderID, "tenant_id": tenantID, "company_id": companyID, "status": status,
	}); err != nil {
		return "", fmt.Errorf("announce purchase order receipt: %w", err)
	}
	return status, nil
}

func (p *purchasingReceivePort) ReturnPurchaseOrderReceipt(ctx context.Context, tenantID, companyID, purchaseOrderID string, returned map[string]float64) (string, error) {
	if len(returned) == 0 {
		return "", apperr.Validation("at least one returned purchase order line is required")
	}
	q, err := p.q(ctx)
	if err != nil {
		return "", err
	}
	lineIDs := make([]string, 0, len(returned))
	qtys := make([]float64, 0, len(returned))
	for lineID, qty := range returned {
		qty = money.Round(qty, money.MaxDecimals)
		if strings.TrimSpace(lineID) == "" || qty <= 0 || !validate.NumericFitsScale(qty, 10, 4) {
			return "", apperr.Validation("returned quantity must be positive, have at most four decimal places, and fit numeric(14,4)")
		}
		lineIDs = append(lineIDs, lineID)
		qtys = append(qtys, qty)
	}
	tag, err := q.Exec(ctx, returnPurchaseOrderLineSQL, lineIDs, qtys, purchaseOrderID, tenantID, companyID)
	if err != nil {
		return "", fmt.Errorf("update purchase order lines: %w", err)
	}
	if tag.RowsAffected() != int64(len(lineIDs)) {
		return "", apperr.Conflict("returned quantity exceeds what the purchase order line has received")
	}
	var status string
	err = q.QueryRow(ctx, applyPurchaseOrderStatusSQL, purchaseOrderID, tenantID, companyID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperr.Conflict("purchase order changed while returning")
	}
	if err != nil {
		return "", fmt.Errorf("update purchase order receipt status: %w", err)
	}
	if err := crud.PublishStatusChange(rulehooks.Settled(ctx), "PurchaseOrder", purchaseOrderID, nil, map[string]any{
		"id": purchaseOrderID, "tenant_id": tenantID, "company_id": companyID, "status": status,
	}); err != nil {
		return "", fmt.Errorf("announce purchase order return: %w", err)
	}
	return status, nil
}

// purchaseOrderReceiptLineNet checks a locked line; it may already be received
// above its ordered quantity, by at most the largest over-receipt allowance.
func purchaseOrderReceiptLineNet(line plugincaps.PurchaseOrderReceiptLine, approvedNet float64) (float64, error) {
	maxReceived := line.Ordered * (1 + inventorysettings.MaxOverReceiptPct/100)
	if !validReceiptNumber(line.Ordered) || line.Ordered == 0 || !validReceiptNumber(line.Received) ||
		line.Received > maxReceived+1e-9 || !validReceiptNumber(approvedNet) {
		return 0, apperr.Conflict("purchase order line contains invalid quantity or pricing")
	}
	return approvedNet, nil
}

// applyPurchaseOrderLineUnitCosts allocates the approved subtotal over the
// approved line totals, preserving the order's currency rounding.
func applyPurchaseOrderLineUnitCosts(lines []plugincaps.PurchaseOrderReceiptLine, nets []float64, approvedSubtotal float64, decimals int) error {
	if len(lines) != len(nets) || !validReceiptNumber(approvedSubtotal) {
		return apperr.Conflict("purchase order receipt cost is invalid")
	}
	var total int64
	weights := make([]float64, len(nets))
	for i, n := range nets {
		minor, ok := money.ToMinorChecked(n, decimals)
		if !ok || minor < 0 || n < 0 || minor > math.MaxInt64-total || !validReceiptNumber(lines[i].Ordered) {
			return apperr.Conflict("purchase order receipt cost is invalid")
		}
		total += minor
		weights[i] = float64(minor)
	}
	subtotal, ok := money.ToMinorChecked(approvedSubtotal, decimals)
	if !ok {
		return apperr.Conflict("purchase order receipt cost is invalid")
	}
	if subtotal > total {
		return apperr.Conflict("purchase order subtotal exceeds its lines")
	}
	shares := money.Allocate(total-subtotal, weights)
	costs := make([]float64, len(lines))
	for i := range lines {
		if lines[i].Ordered > 0 {
			lineAmount := money.ToMinor(nets[i], decimals) - shares[i]
			costs[i] = money.FromMinor(lineAmount, decimals) / lines[i].Ordered
			if !validReceiptNumber(costs[i]) {
				return apperr.Conflict("purchase order receipt cost is invalid")
			}
		}
	}
	for i := range lines {
		lines[i].UnitCost = costs[i]
	}
	return nil
}

func validReceiptNumber(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0
}

var _ plugincaps.PurchasingReceivePort = (*purchasingReceivePort)(nil)
