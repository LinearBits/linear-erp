package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// shippedPart is a component of a bundle as an invoice shipped it, per unit of
// the bundle.
type shippedPart struct {
	ProductID string  `json:"product_id"`
	VariantID string  `json:"variant_id,omitempty"`
	Quantity  float64 `json:"quantity"`
}

// shippedBundles is what each bundle of a document was made of, by
// bundleKey.
type shippedBundles map[string][]shippedPart

func bundleKey(productID, variantID string) string { return productID + "|" + variantID }

// expandBundles replaces the lines of bundles by their parts, summed with the
// other lines of the same item and warehouse, and returns what the bundles
// were made of. shipped is what they were made of when the credited invoice
// shipped them; a bundle it does not have is taken as it is now. Goods coming
// back (inbound) are not refused for what has become of a part.
func (s *DefaultService) expandBundles(ctx context.Context, scope tenant.ResolvedScope, lines []invoiceStockLine, shipped shippedBundles, inbound bool) ([]invoiceStockLine, shippedBundles, error) {
	if len(lines) == 0 {
		return lines, nil, nil
	}
	ids := make([]string, 0, len(lines))
	for _, line := range lines {
		ids = append(ids, line.ProductID)
	}
	made, err := s.productParts(ctx, scope.TenantID, scope.CompanyID, ids)
	if err != nil {
		return nil, nil, err
	}
	used := shippedBundles{}
	out := make([]invoiceStockLine, 0, len(lines))
	index := map[string]int{}
	add := func(line invoiceStockLine) {
		key := bundleKey(line.ProductID, line.VariantID) + "|" + line.WarehouseID
		if i, found := index[key]; found {
			out[i].Quantity = money.Round(out[i].Quantity+line.Quantity, money.MaxDecimals)
			out[i].SerialNumbers = append(out[i].SerialNumbers, line.SerialNumbers...)
			out[i].Batches = append(out[i].Batches, line.Batches...)
			out[i].bundled += line.bundled
			return
		}
		index[key] = len(out)
		out = append(out, line)
	}
	for _, line := range lines {
		key := bundleKey(line.ProductID, line.VariantID)
		parts, past := shipped[key]
		if !past {
			bundle, known := made.Of(line.ProductID, line.VariantID)
			if !known || !bundle.Bundle {
				add(line)
				continue
			}
			if err := bundle.CheckBundle(); err != nil && !inbound {
				return nil, nil, err
			}
			for _, part := range bundle.Parts {
				parts = append(parts, shippedPart{ProductID: part.ProductID, VariantID: part.VariantID, Quantity: part.Quantity})
			}
		}
		used[key] = parts
		for _, part := range parts {
			quantity := money.Round(part.Quantity*line.Quantity, money.MaxDecimals)
			add(invoiceStockLine{
				ProductID: part.ProductID, VariantID: part.VariantID, WarehouseID: line.WarehouseID,
				Quantity: quantity, bundled: quantity,
			})
		}
	}
	return out, used, nil
}

// pickBundledBatches takes the batches of the units that leave inside bundles,
// earliest expiry first: the document names only what it lists itself.
func (s *DefaultService) pickBundledBatches(ctx context.Context, lines []invoiceStockLine, items []types.StockUpdateItem) error {
	asked := make([]types.StockUpdateItem, 0, len(items))
	var into []int
	for i, item := range items {
		if len(item.Batches) > 0 {
			asked = append(asked, item)
			into = append(into, -1)
		}
		if lines[i].bundled > 0 {
			item.QuantityChange, item.Batches = -lines[i].bundled, nil
			asked = append(asked, item)
			into = append(into, i)
		}
	}
	picked, err := s.PickBatches(ctx, asked)
	if err != nil {
		return err
	}
	for n, i := range into {
		if i >= 0 {
			items[i].Batches = append(items[i].Batches, picked[n]...)
		}
	}
	return nil
}

// returnBundledBatches names the batches the parts of returned bundles go back
// to: what the invoice, or a delivery it bills, shipped of each, less what its
// other credit notes and this note's own lines already name.
func (s *DefaultService) returnBundledBatches(ctx context.Context, scope tenant.ResolvedScope, invoiceID string, lines []invoiceStockLine, items []types.StockUpdateItem) error {
	bundled := false
	for _, line := range lines {
		bundled = bundled || line.bundled > 0
	}
	tx := db.TxFromContext(ctx)
	if !bundled || tx == nil || invoiceID == "" {
		return nil
	}
	rows, err := tx.Query(ctx, `SELECT m.product_id, COALESCE(m.product_variant_id, ''), b.batch_number, -SUM(c.quantity)::float8
		FROM stock_movements m
		JOIN stock_movement_batches c ON c.stock_movement_id = m.id
		JOIN batches b ON b.id = c.batch_id
		WHERE m.tenant_id = $1::uuid AND m.company_id = $2
			AND ((m.reference_type = $3 AND m.reference_id = $4)
				OR (m.reference_type = $6 AND m.reference_id IN (
					SELECT delivery_id FROM delivered_goods_costs
					WHERE tenant_id = $1::uuid AND company_id = $2 AND invoice_id = $4
					GROUP BY delivery_id HAVING SUM(quantity) > 0))
				OR (m.reference_type = ANY($5) AND m.reference_id IN (
					SELECT document_id FROM invoice_stock_documents
					WHERE tenant_id = $1::uuid AND company_id = $2 AND credited_document_id = $4)))
		GROUP BY 1, 2, 3
		HAVING SUM(c.quantity) < 0
		ORDER BY MIN(b.expiry_date) NULLS LAST, 3`,
		scope.TenantID, scope.CompanyID, invoiceStockReference, invoiceID,
		[]string{creditNoteStockReference, creditNoteVoidStockReference}, deliveryStockReference)
	if err != nil {
		return fmt.Errorf("read the batches the invoice shipped: %w", err)
	}
	type outBatch struct {
		number string
		left   float64
	}
	shipped := map[string][]*outBatch{}
	var productID, variantID, number string
	var left float64
	if _, err := pgx.ForEachRow(rows, []any{&productID, &variantID, &number, &left}, func() error {
		key := bundleKey(productID, variantID)
		shipped[key] = append(shipped[key], &outBatch{number, left})
		return nil
	}); err != nil {
		return fmt.Errorf("read the batches the invoice shipped: %w", err)
	}
	for _, item := range items {
		for _, named := range item.Batches {
			for _, b := range shipped[bundleKey(item.ProductID, item.VariantID)] {
				if b.number == named.BatchNumber {
					b.left -= named.Quantity
				}
			}
		}
	}
	for i := range items {
		need := lines[i].bundled
		for _, b := range shipped[bundleKey(items[i].ProductID, items[i].VariantID)] {
			take := money.Round(min(need, b.left), money.MaxDecimals)
			if take <= trackingEpsilon {
				continue
			}
			items[i].Batches = append(items[i].Batches, plugincaps.StockBatch{BatchNumber: b.number, Quantity: take})
			b.left -= take
			need = money.Round(need-take, money.MaxDecimals)
		}
	}
	return nil
}

// recordShippedBundles keeps what the bundles of an issued invoice or a sent
// delivery were made of, for the credit notes that bring them back and the
// invoices that bill them.
func recordShippedBundles(ctx context.Context, scope tenant.ResolvedScope, kind, documentID string, bundles shippedBundles) error {
	tx := db.TxFromContext(ctx)
	if tx == nil || len(bundles) == 0 {
		return nil
	}
	encoded, err := json.Marshal(bundles)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE invoice_stock_documents SET components = $5, updated_at = now()
		WHERE tenant_id = $1 AND company_id = $2 AND document_kind = $3 AND document_id = $4`,
		scope.TenantID, scope.CompanyID, kind, documentID, encoded); err != nil {
		return fmt.Errorf("record the bundles a document shipped: %w", err)
	}
	return nil
}

// recordCreditedInvoice says which invoice a credit note brings goods back from.
func recordCreditedInvoice(ctx context.Context, scope tenant.ResolvedScope, noteID, invoiceID string) error {
	tx := db.TxFromContext(ctx)
	if tx == nil || invoiceID == "" {
		return nil
	}
	if _, err := tx.Exec(ctx, `UPDATE invoice_stock_documents SET credited_document_id = $5, updated_at = now()
		WHERE tenant_id = $1 AND company_id = $2 AND document_kind = $3 AND document_id = $4`,
		scope.TenantID, scope.CompanyID, invoiceStockDocCreditNote, noteID, invoiceID); err != nil {
		return fmt.Errorf("record the credited invoice: %w", err)
	}
	return nil
}

func bundlesShippedBy(ctx context.Context, scope tenant.ResolvedScope, kind, documentID string) (shippedBundles, error) {
	tx := db.TxFromContext(ctx)
	if tx == nil || documentID == "" {
		return nil, nil
	}
	var encoded []byte
	err := tx.QueryRow(ctx, `SELECT components FROM invoice_stock_documents
		WHERE tenant_id = $1 AND company_id = $2 AND document_kind = $3 AND document_id = $4`,
		scope.TenantID, scope.CompanyID, kind, documentID).Scan(&encoded)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && len(encoded) == 0) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the bundles a document shipped: %w", err)
	}
	var bundles shippedBundles
	if err := json.Unmarshal(encoded, &bundles); err != nil {
		return nil, apperr.Internal("what the bundles were made of cannot be read", err)
	}
	return bundles, nil
}
