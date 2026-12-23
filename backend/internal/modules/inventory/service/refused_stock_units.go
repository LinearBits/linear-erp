package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/orderbilling"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/stockpost"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// RefusedStockLine is a line of a refused posting whose product is tracked by
// serial number or batch: a retry can name the units it moves.
type RefusedStockLine struct {
	// Line is the line's place on the document, counted from 0.
	Line        int    `json:"line"`
	ProductID   string `json:"product_id"`
	VariantID   string `json:"variant_id,omitempty"`
	ProductName string `json:"product_name"`
	// Quantity is what the document itself moves: not what a delivery sent.
	Quantity float64 `json:"quantity"`
	// TrackedBy is serial or batch.
	TrackedBy string `json:"tracked_by"`
	// WarehouseID is where the units leave or come back to; empty when the
	// document names none and the company has several.
	WarehouseID string `json:"warehouse_id,omitempty"`
	// SerialNumbers and Batches are the units the document names so far.
	SerialNumbers []string                `json:"serial_numbers,omitempty"`
	Batches       []plugincaps.StockBatch `json:"batches,omitempty"`
	// Shipped is what the credited invoice billed, for goods that come back:
	// a credit note takes back only those. Goods that leave have none, their
	// units are what the warehouse can sell (getSellableTracking).
	Shipped *ShippedUnits `json:"shipped,omitempty"`
}

// ShippedUnits are the serials still with an invoice's customer and the
// batches the invoice shipped.
type ShippedUnits struct {
	SerialNumbers []string                `json:"serial_numbers"`
	Batches       []plugincaps.StockBatch `json:"batches"`
}

func namesUnits(operation string) bool {
	return operation == stockpost.OpIssueInvoice || operation == stockpost.OpRestockCreditNote
}

// addTrackedLines puts on each posting the lines that name units.
func (s *DefaultService) addTrackedLines(ctx context.Context, scope tenant.Scope, postings []RefusedStockPosting, documents []map[string]any) error {
	itemsOf := make([][]map[string]any, len(postings))
	var refs []plugincaps.EntityRef
	for i, posting := range postings {
		if !namesUnits(posting.Operation) {
			continue
		}
		items, err := decodeInvoiceItems(documents[i]["items"])
		if err != nil {
			continue // a retry says what is wrong with the lines
		}
		itemsOf[i] = items
		for _, item := range items {
			product, variant := itemRefs(item)
			refs = append(refs, product, variant)
		}
	}
	rows, err := plugincaps.GetEach(ctx, s.Repo(), refs)
	if err != nil {
		return fmt.Errorf("load the products of refused stock postings: %w", err)
	}
	onlyWarehouse := ""
	if len(refs) > 0 {
		if onlyWarehouse, err = s.invoiceDefaultWarehouse(ctx, tenant.ResolvedScope{Scope: scope}); err != nil && !apperr.IsBadRequest(err) {
			return err
		}
	}
	for i := range postings {
		var shipped map[string]*ShippedUnits
		for n, item := range itemsOf[i] {
			product, variant := itemRefs(item)
			serial := tracks(rows[product], rows[variant], "track_serial_numbers")
			batch := !serial && tracks(rows[product], rows[variant], "track_batches")
			restocks := postings[i].Operation == stockpost.OpRestockCreditNote
			if !restocks {
				if item, err = itemToShip(item); err != nil || item == nil {
					continue // sent by deliveries already, or a retry says what is wrong
				}
			}
			quantity, _ := conv.AsFloat64(item["quantity"])
			if (!serial && !batch) || quantity <= 0 || (restocks && !conv.ToBool(item["restock"])) {
				continue
			}
			line := RefusedStockLine{
				Line: n, ProductID: product.ID, VariantID: variant.ID, Quantity: quantity, TrackedBy: "batch",
				ProductName: firstText(item["product_name"], item["description"], rows[product]["name"], product.ID),
				WarehouseID: firstText(item["warehouse_id"], documents[i]["warehouse_id"], onlyWarehouse),
			}
			if serial {
				line.TrackedBy = "serial"
			}
			var picks documentPicks
			if err := conv.ToStruct(item, &picks); err == nil {
				line.SerialNumbers, line.Batches = picks.SerialNumbers, picks.Batches
			}
			if restocks {
				if shipped == nil {
					if shipped, err = s.shippedUnits(ctx, scope, creditedInvoiceID(documents[i])); err != nil {
						return err
					}
				}
				if line.Shipped = shipped[product.ID+"|"+variant.ID]; line.Shipped == nil {
					line.Shipped = &ShippedUnits{SerialNumbers: []string{}, Batches: []plugincaps.StockBatch{}}
				}
			}
			postings[i].Lines = append(postings[i].Lines, line)
		}
	}
	return nil
}

func itemRefs(item map[string]any) (product, variant plugincaps.EntityRef) {
	return plugincaps.EntityRef{Entity: "Product", ID: firstText(item["product_id"])},
		plugincaps.EntityRef{Entity: "ProductVariant", ID: firstText(item["variant_id"], item["product_variant_id"])}
}

func tracks(product, variant map[string]any, flag string) bool {
	return conv.ToBool(product[flag]) || conv.ToBool(variant[flag])
}

func firstText(values ...any) string {
	for _, v := range values {
		if t := strings.TrimSpace(conv.AsString(v)); t != "" {
			return t
		}
	}
	return ""
}

const shippedUnitsSQL = `
	SELECT product_id, COALESCE(product_variant_id, ''), serial, '', 1
	FROM serial_numbers
	WHERE tenant_id = $1::uuid AND company_id = $2 AND invoice_id = $3 AND status = 'sold' AND deleted_at IS NULL
	UNION ALL
	SELECT m.product_id, COALESCE(m.product_variant_id, ''), '', b.batch_number, SUM(ABS(c.quantity))
	FROM stock_movements m
	JOIN stock_movement_batches c ON c.stock_movement_id = m.id
	JOIN batches b ON b.id = c.batch_id
	WHERE m.tenant_id = $1::uuid AND m.company_id = $2 AND ((m.reference_type = 'invoice' AND m.reference_id = $3)
		OR (m.reference_type = 'sales_delivery' AND m.reference_id IN (
			SELECT delivery_id FROM delivered_goods_costs
			WHERE tenant_id = $1::uuid AND company_id = $2 AND invoice_id = $3
			GROUP BY delivery_id HAVING SUM(quantity) > 0)))
	GROUP BY 1, 2, 4
	ORDER BY 3, 4`

// shippedUnits is what left with the invoice or the deliveries it bills, by
// product and variant.
func (s *DefaultService) shippedUnits(ctx context.Context, scope tenant.Scope, invoiceID string) (map[string]*ShippedUnits, error) {
	out := map[string]*ShippedUnits{}
	q := s.querier(ctx)
	if q == nil || invoiceID == "" {
		return out, nil
	}
	rows, err := q.Query(ctx, shippedUnitsSQL, scope.TenantID, scope.CompanyID, invoiceID)
	if err != nil {
		return nil, fmt.Errorf("read what an invoice shipped: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var product, variant, serial, batch string
		var quantity float64
		if err := rows.Scan(&product, &variant, &serial, &batch, &quantity); err != nil {
			return nil, fmt.Errorf("read what an invoice shipped: %w", err)
		}
		key := product + "|" + variant
		if out[key] == nil {
			out[key] = &ShippedUnits{SerialNumbers: []string{}, Batches: []plugincaps.StockBatch{}}
		}
		if serial != "" {
			out[key].SerialNumbers = append(out[key].SerialNumbers, serial)
		} else {
			out[key].Batches = append(out[key].Batches, plugincaps.StockBatch{BatchNumber: batch, Quantity: quantity})
		}
	}
	return out, rows.Err()
}

// nameRefusedUnits puts the units a person chose on the posting's document and
// on the invoice itself, where a later credit note reads them.
func (s *DefaultService) nameRefusedUnits(ctx context.Context, scope tenant.Scope, posting RefusedStockPosting, payload map[string]any, req types.RefusedStockPostingRequest) error {
	warehouse := strings.TrimSpace(req.WarehouseID)
	if len(req.Lines) == 0 && warehouse == "" {
		return nil
	}
	if !namesUnits(posting.Operation) {
		return apperr.Validation("these goods move back as they came; retry without choosing units")
	}
	document, _ := payload["document"].(map[string]any)
	if document == nil {
		return apperr.Validation("the refused posting has no document")
	}
	if firstText(document["warehouse_id"]) == "" && warehouse != "" {
		document["warehouse_id"] = warehouse
	}
	if len(req.Lines) == 0 {
		return nil
	}
	items, err := decodeInvoiceItems(document["items"])
	if err != nil {
		return err
	}
	named := make([]plugincaps.InvoiceLineUnits, 0, len(req.Lines))
	for _, l := range req.Lines {
		if l.Line < 0 || l.Line >= len(items) {
			return apperr.Validation(fmt.Sprintf("the document has no line %d", l.Line+1))
		}
		serials, err := cleanSerials(l.SerialNumbers)
		if err != nil {
			return err
		}
		item, batches := items[l.Line], l.Batches
		if posting.Operation == stockpost.OpIssueInvoice {
			if serials, batches, err = withDeliveredUnits(item, serials, batches); err != nil {
				return err
			}
		}
		item["serial_numbers"], item["batches"] = serials, batches
		named = append(named, plugincaps.InvoiceLineUnits{
			Line: l.Line, ProductID: firstText(item["product_id"]), SerialNumbers: serials, Batches: batches,
		})
	}
	document["items"] = items
	return pluginkit.InvoiceUnitsFromRegistry(s.deps.Registry).NameInvoiceUnits(ctx, scope.TenantID, scope.CompanyID, posting.InvoiceID, named)
}

// withDeliveredUnits adds the units deliveries sent of an invoice line to the
// ones chosen for the rest: the invoice names all it bills.
func withDeliveredUnits(item map[string]any, serials []string, batches []plugincaps.StockBatch) ([]string, []plugincaps.StockBatch, error) {
	parts, err := orderbilling.LineDeliveries(item)
	if err != nil || len(parts) == 0 {
		return serials, batches, err
	}
	var sent []string
	var lists [][]orderbilling.Batch
	for _, p := range parts {
		sent, lists = append(sent, p.SerialNumbers...), append(lists, p.Batches)
	}
	chosen := make([]orderbilling.Batch, len(batches))
	for i, b := range batches {
		chosen[i] = orderbilling.Batch{BatchNumber: b.BatchNumber, Quantity: b.Quantity}
	}
	var all []plugincaps.StockBatch
	for _, b := range orderbilling.JoinBatches(append(lists, chosen)...) {
		all = append(all, plugincaps.StockBatch{BatchNumber: b.BatchNumber, Quantity: b.Quantity})
	}
	return append(sent, serials...), all, nil
}
