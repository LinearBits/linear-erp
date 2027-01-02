package service

import (
	"context"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/orderbilling"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// An invoice of a sales order names, on each line, what it bills of goods the
// order's deliveries already sent (orderbilling.DeliveriesField, written by
// finance when it is issued). Those goods do not leave stock again: their cost
// moves from goods delivered, not invoiced to cost of goods sold, one
// delivered_goods_costs row per delivery and product.

// deliveredGoods is what an invoice bills of one product of one delivery. A
// bundle is billed by its parts, as the delivery sent them.
type deliveredGoods struct {
	deliveryID, productID, variantID string
	quantity, amount                 float64
	serials                          []string
}

// bundlePartRounding is how far the parts of fractions of a bundle, billed on
// several invoices, may add up past what the delivery sent.
const bundlePartRounding = 0.001

// itemsToShip are the invoice's lines with what its order's deliveries sent
// taken off: what the invoice itself takes out of stock.
func itemsToShip(invoice map[string]any, items []map[string]any) ([]map[string]any, error) {
	if strings.TrimSpace(conv.AsString(invoice["sales_order_id"])) == "" {
		return items, nil
	}
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		rest, err := itemToShip(item)
		if err != nil {
			return nil, err
		}
		if rest != nil {
			out = append(out, rest)
		}
	}
	return out, nil
}

// itemToShip is one line of itemsToShip, nil when deliveries sent all of it.
func itemToShip(item map[string]any) (map[string]any, error) {
	parts, err := orderbilling.LineDeliveries(item)
	if err != nil || len(parts) == 0 {
		return item, err
	}
	rest := money.Round(conv.ToFloat64(item["quantity"])-orderbilling.TotalQuantity(parts), money.MaxDecimals)
	if rest <= trackingEpsilon {
		return nil, nil
	}
	var picks struct {
		SerialNumbers []string             `json:"serial_numbers"`
		Batches       []orderbilling.Batch `json:"batches"`
	}
	if err := conv.ToStruct(item, &picks); err != nil {
		return nil, apperr.Validation("the serial numbers or batches of an invoice line cannot be read")
	}
	for _, p := range parts {
		picks.SerialNumbers = orderbilling.SerialsWithout(picks.SerialNumbers, p.SerialNumbers)
		picks.Batches = orderbilling.BatchesWithout(picks.Batches, p.Batches)
	}
	line := maps.Clone(item)
	line["quantity"], line["serial_numbers"], line["batches"] = rest, picks.SerialNumbers, picks.Batches
	return line, nil
}

// invoicedDeliveries adds up what the invoice bills of each delivery and
// product, in one order so that two invoices lock the deliveries alike.
func invoicedDeliveries(invoice map[string]any) ([]deliveredGoods, error) {
	if strings.TrimSpace(conv.AsString(invoice["sales_order_id"])) == "" {
		return nil, nil
	}
	items, err := decodeInvoiceItems(invoice["items"])
	if err != nil {
		return nil, err
	}
	var out []deliveredGoods
	for _, item := range items {
		parts, err := orderbilling.LineDeliveries(item)
		if err != nil {
			return nil, err
		}
		product := strings.TrimSpace(conv.AsString(item["product_id"]))
		variant := strings.TrimSpace(conv.AsString(conv.FirstNonNil(item["variant_id"], item["product_variant_id"])))
		for _, p := range parts {
			at := slices.IndexFunc(out, func(g deliveredGoods) bool {
				return g.deliveryID == p.DeliveryID && g.productID == product && g.variantID == variant
			})
			if at < 0 {
				at = len(out)
				out = append(out, deliveredGoods{deliveryID: p.DeliveryID, productID: product, variantID: variant})
			}
			out[at].quantity = money.Round(out[at].quantity+p.Quantity, money.MaxDecimals)
			out[at].serials = append(out[at].serials, p.SerialNumbers...)
		}
	}
	slices.SortStableFunc(out, func(a, b deliveredGoods) int { return strings.Compare(a.deliveryID, b.deliveryID) })
	return out, nil
}

// deliveredParts replaces the bundles among goods by the parts their delivery
// sent, and returns what those bundles were made of.
func deliveredParts(ctx context.Context, scope tenant.ResolvedScope, goods []deliveredGoods) ([]deliveredGoods, shippedBundles, error) {
	used := shippedBundles{}
	sent := map[string]shippedBundles{}
	out := make([]deliveredGoods, 0, len(goods))
	add := func(g deliveredGoods) {
		at := slices.IndexFunc(out, func(o deliveredGoods) bool {
			return o.deliveryID == g.deliveryID && o.productID == g.productID && o.variantID == g.variantID
		})
		if at < 0 {
			out = append(out, g)
			return
		}
		out[at].quantity = money.Round(out[at].quantity+g.quantity, money.MaxDecimals)
		out[at].serials = append(out[at].serials, g.serials...)
	}
	for _, g := range goods {
		bundles, read := sent[g.deliveryID]
		if !read {
			var err error
			if bundles, err = bundlesShippedBy(ctx, scope, invoiceStockDocDelivery, g.deliveryID); err != nil {
				return nil, nil, err
			}
			sent[g.deliveryID] = bundles
		}
		key := bundleKey(g.productID, g.variantID)
		if len(bundles[key]) == 0 {
			add(g)
			continue
		}
		parts := bundles[key][0].Parts
		used.add(key, g.quantity, parts)
		for _, part := range parts {
			add(deliveredGoods{
				deliveryID: g.deliveryID, productID: part.ProductID, variantID: part.VariantID,
				quantity: money.Round(part.Quantity*g.quantity, money.MaxDecimals),
			})
		}
	}
	return out, used, nil
}

// billDeliveredGoods records what the invoice bills of delivered goods, at the
// cost they left stock at, and names the invoice on their serial numbers. It
// returns them with what the bundles among them were made of. A retry returns
// what was recorded.
func (s *DefaultService) billDeliveredGoods(ctx context.Context, scope tenant.ResolvedScope, invoice map[string]any) ([]deliveredGoods, shippedBundles, error) {
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return nil, shippedBundles{}, nil
	}
	goods, err := invoicedDeliveries(invoice)
	if err != nil || len(goods) == 0 {
		return nil, shippedBundles{}, err
	}
	goods, bundles, err := deliveredParts(ctx, scope, goods)
	if err != nil {
		return nil, nil, err
	}
	out, err := s.billDeliveredParts(ctx, tx, scope, conv.AsString(invoice["id"]), goods)
	return out, bundles, err
}

func (s *DefaultService) billDeliveredParts(ctx context.Context, tx pgx.Tx, scope tenant.ResolvedScope, invoiceID string, goods []deliveredGoods) ([]deliveredGoods, error) {
	if billed, err := billedDeliveredGoods(ctx, scope, ofInvoice, invoiceID); err != nil || len(billed) > 0 {
		return billed, err
	}
	decimals, err := plugincaps.CompanyDecimals(ctx, s.deps.CRUD, scope.CompanyID)
	if err != nil {
		return nil, err
	}
	var out []deliveredGoods
	for _, g := range goods {
		if err := lockDeliveredGoods(ctx, scope, g.deliveryID); err != nil {
			return nil, err
		}
		sent, value, err := s.deliveredUnits(ctx, scope, g, decimals)
		if err != nil {
			return nil, err
		}
		// Not stocked when it was delivered: nothing left stock for it.
		if sent <= 0 {
			continue
		}
		var before, booked float64
		if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(quantity), 0)::float8, COALESCE(SUM(amount), 0)::float8
			FROM delivered_goods_costs WHERE tenant_id = $1::uuid AND company_id = $2
			AND delivery_id = $3 AND product_id = $4 AND product_variant_id = $5`,
			scope.TenantID, scope.CompanyID, g.deliveryID, g.productID, g.variantID).Scan(&before, &booked); err != nil {
			return nil, fmt.Errorf("read what is billed of a delivery: %w", err)
		}
		left := money.Round(sent-before, money.MaxDecimals)
		// Part of a bundle's part is rounded on each invoice that bills it.
		if over := g.quantity - left; over > 0 && over <= bundlePartRounding {
			g.quantity = left
		}
		if g.quantity > left+trackingEpsilon {
			return nil, apperr.Conflict("the delivered goods on this invoice are billed on another invoice already")
		}
		// The invoice that bills the last of it clears what is left to the cent.
		if g.amount = money.Round(value-booked, decimals); g.quantity < left-trackingEpsilon {
			g.amount = math.Min(g.amount, money.Round(value*g.quantity/sent, decimals))
		}
		if _, err := tx.Exec(ctx, `INSERT INTO delivered_goods_costs
			(tenant_id, company_id, kind, delivery_id, invoice_id, product_id, product_variant_id, quantity, amount)
			VALUES ($1::uuid, $2, 'invoiced', $3, $4, $5, $6, $7, $8)`,
			scope.TenantID, scope.CompanyID, g.deliveryID, invoiceID, g.productID, g.variantID, g.quantity, g.amount); err != nil {
			return nil, fmt.Errorf("record the cost of delivered goods: %w", err)
		}
		if err := s.moveDeliveredSerials(ctx, scope, g, "", invoiceID); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, nil
}

// unbillDeliveredGoods puts what a voided invoice billed of delivered goods
// back to delivered, not invoiced. A retry returns the same goods and writes
// nothing.
func (s *DefaultService) unbillDeliveredGoods(ctx context.Context, scope tenant.ResolvedScope, invoice map[string]any) ([]deliveredGoods, error) {
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return nil, nil
	}
	invoiceID := conv.AsString(invoice["id"])
	rows, err := tx.Query(ctx, `SELECT delivery_id, product_id, product_variant_id, quantity::float8, amount::float8
		FROM delivered_goods_costs
		WHERE tenant_id = $1::uuid AND company_id = $2 AND invoice_id = $3 AND kind = 'invoiced'
		ORDER BY delivery_id, product_id, product_variant_id`, scope.TenantID, scope.CompanyID, invoiceID)
	if err != nil {
		return nil, fmt.Errorf("read the delivered goods of an invoice: %w", err)
	}
	billed, err := scanDeliveredGoods(rows)
	if err != nil || len(billed) == 0 {
		return nil, err
	}
	named, err := invoicedDeliveries(invoice)
	if err != nil {
		return nil, err
	}
	for i := range billed {
		g := &billed[i]
		if err := lockDeliveredGoods(ctx, scope, g.deliveryID); err != nil {
			return nil, err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO delivered_goods_costs
			(tenant_id, company_id, kind, delivery_id, invoice_id, product_id, product_variant_id, quantity, amount)
			VALUES ($1::uuid, $2, 'voided', $3, $4, $5, $6, $7, $8)
			ON CONFLICT ON CONSTRAINT delivered_goods_costs_once_key DO NOTHING`,
			scope.TenantID, scope.CompanyID, g.deliveryID, invoiceID, g.productID, g.variantID, -g.quantity, -g.amount)
		if err != nil {
			return nil, fmt.Errorf("record the voided cost of delivered goods: %w", err)
		}
		if tag.RowsAffected() == 0 {
			continue
		}
		for _, n := range named {
			if n.deliveryID == g.deliveryID && n.productID == g.productID && n.variantID == g.variantID {
				g.serials = n.serials
			}
		}
		if err := s.moveDeliveredSerials(ctx, scope, *g, invoiceID, ""); err != nil {
			return nil, err
		}
	}
	return billed, nil
}

// The two sides delivered goods are billed between.
const (
	ofDelivery = "delivery_id"
	ofInvoice  = "invoice_id"
)

// billedDeliveredGoods is what live invoices bill of a delivery (ofDelivery),
// or what a live invoice bills of its deliveries (ofInvoice).
func billedDeliveredGoods(ctx context.Context, scope tenant.ResolvedScope, side, id string) ([]deliveredGoods, error) {
	tx := db.TxFromContext(ctx)
	if tx == nil || id == "" {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `SELECT delivery_id, product_id, product_variant_id, SUM(quantity)::float8, SUM(amount)::float8
		FROM delivered_goods_costs
		WHERE tenant_id = $1::uuid AND company_id = $2 AND `+side+` = $3
		GROUP BY delivery_id, product_id, product_variant_id HAVING SUM(quantity) > 0
		ORDER BY 1, 2, 3`, scope.TenantID, scope.CompanyID, id)
	if err != nil {
		return nil, fmt.Errorf("read billed delivered goods: %w", err)
	}
	return scanDeliveredGoods(rows)
}

func scanDeliveredGoods(rows pgx.Rows) ([]deliveredGoods, error) {
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (g deliveredGoods, err error) {
		err = row.Scan(&g.deliveryID, &g.productID, &g.variantID, &g.quantity, &g.amount)
		return g, err
	})
}

// deliveredUnits is how much of a product the delivery took out of stock, and
// the value it posted for it (postDeliveredGoods).
func (s *DefaultService) deliveredUnits(ctx context.Context, scope tenant.ResolvedScope, g deliveredGoods, decimals int) (quantity, value float64, err error) {
	moves, err := s.invoiceMovements(ctx, scope, deliveryStockReference, g.deliveryID)
	if err != nil {
		return 0, 0, err
	}
	for _, m := range moves {
		if conv.AsString(m["product_id"]) == g.productID && conv.AsString(m["product_variant_id"]) == g.variantID {
			quantity += math.Abs(conv.ToFloat64(m["quantity"]))
			value = money.Round(value+movementValue(m, decimals), decimals)
		}
	}
	return quantity, value, nil
}

// moveDeliveredSerials names invoice to on serial numbers a delivery sent
// that are on invoice from.
func (s *DefaultService) moveDeliveredSerials(ctx context.Context, scope tenant.ResolvedScope, g deliveredGoods, from, to string) error {
	if len(g.serials) == 0 {
		return nil
	}
	item := types.StockUpdateItem{ProductID: g.productID, VariantID: g.variantID, SerialNumbers: g.serials}
	return s.moveInvoiceSerials(ctx, scope, []types.StockUpdateItem{item}, func(sn string, row map[string]any, _ types.StockUpdateItem) (map[string]any, error) {
		var invoice any
		if to != "" {
			invoice = to
		}
		return map[string]any{"invoice_id": invoice}, checkSerialDelivered(sn, row, g.productID, g.deliveryID, from)
	})
}

// lockDeliveredGoods serializes the shipping, return and billing of one
// delivery's goods until the caller's transaction ends. The upsert of the
// delivery row in invoice_stock_documents makes a concurrent REPEATABLE READ
// transaction fail to serialize if another committed after its snapshot.
func lockDeliveredGoods(ctx context.Context, scope tenant.ResolvedScope, deliveryID string) error {
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return nil
	}
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('sales_delivery:' || $1::text || ':' || $2::text || ':' || $3::text, 0))",
		scope.TenantID, scope.CompanyID, deliveryID); err != nil {
		return fmt.Errorf("lock delivered goods: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO invoice_stock_documents (tenant_id, company_id, document_kind, document_id)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (tenant_id, company_id, document_kind, document_id) DO UPDATE SET updated_at = now()`,
		scope.TenantID, scope.CompanyID, invoiceStockDocDelivery, deliveryID); err != nil {
		return fmt.Errorf("claim delivered goods: %w", err)
	}
	return nil
}

func deliveredGoodsTotal(goods []deliveredGoods, decimals int) float64 {
	total := 0.0
	for _, g := range goods {
		total = money.Round(total+g.amount, decimals)
	}
	return total
}

// withDeliveredGoods adds what an invoice bills of delivered goods to its cost
// of goods sold journal: Dr cost of goods sold / Cr goods delivered, not
// invoiced, or the reverse for a void.
func withDeliveredGoods(lines []plugincaps.JournalLine, delivered float64, decimals int, reverse bool, desc string) []plugincaps.JournalLine {
	if delivered <= 0 {
		return lines
	}
	at := slices.IndexFunc(lines, func(l plugincaps.JournalLine) bool { return l.AccountID == invoiceCOGSAccount })
	if at < 0 {
		at = len(lines)
		lines = append(lines, plugincaps.JournalLine{AccountID: invoiceCOGSAccount, Description: desc})
	}
	sent := plugincaps.JournalLine{AccountID: plugincaps.GoodsDeliveredNotInvoicedAccount, Description: desc}
	if reverse {
		lines[at].Credit = money.Round(lines[at].Credit+delivered, decimals)
		sent.Debit = delivered
	} else {
		lines[at].Debit = money.Round(lines[at].Debit+delivered, decimals)
		sent.Credit = delivered
	}
	return append(lines, sent)
}
