package service

import (
	"fmt"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
)

// grossOf is what qty of the line comes to at its unit price, before its
// own discount.
func (l creditLine) grossOf(qty float64, d int) int64 {
	return money.ToMinor(money.Round(qty*l.unitPrice, d), d)
}

// creditUnitPrice is the unit price a credit note line of qty gives back
// amount (minor units) at: the invoice's, less a discount, or, when amount
// is more than qty comes to at it (what a price reduction on part of the
// line left), the lowest price in minor units that comes to amount, so the
// note keeps the quantity it credits.
func (l creditLine) creditUnitPrice(qty float64, amount int64, d int) float64 {
	if amount <= l.grossOf(qty, d) {
		return l.unitPrice
	}
	unit := int64(math.Ceil(float64(amount)/qty - 1e-6))
	for money.ToMinor(money.Round(qty*money.FromMinor(unit, d), d), d) < amount {
		unit++
	}
	return money.FromMinor(unit, d)
}

// creditNoteDiscount is the credit note's part of the invoice's own discount:
// in proportion to the lines it credits, and the rest of it on the note that
// credits the last of the invoice.
func creditNoteDiscount(invoiceDiscount int64, lines []creditLine, planned []plannedCredit, notes []map[string]any, d int) int64 {
	if invoiceDiscount <= 0 {
		return 0
	}
	var prior int64
	for _, note := range notes {
		prior += money.ToMinor(conv.ToFloat64(note["discount"]), d)
	}
	left := invoiceDiscount - prior
	if left <= 0 {
		return 0
	}
	var invoiceNet, this int64
	for _, l := range lines {
		invoiceNet += l.net
	}
	taken := map[int]int64{}
	for _, p := range planned {
		this += p.amount
		taken[p.line] += p.amount
	}
	if invoiceNet <= 0 || this <= 0 {
		return 0
	}
	share := left
	for i, l := range lines {
		if l.leftNet()-taken[i] > 0 {
			share = int64(math.Round(float64(invoiceDiscount) * float64(this) / float64(invoiceNet)))
			break
		}
	}
	return max(0, min(share, left, this))
}

// creditNotePayload is the credit note the invoice service issues: the
// invoice's customer and currency, each credited line at its invoice price
// less what is not given back (creditUnitPrice), naming the invoice line so
// it carries that line's tax, and its share of the invoice discount.
func creditNotePayload(invoice map[string]any, lines []creditLine, planned []plannedCredit, discount int64, d int, reason string) map[string]any {
	items := make([]map[string]any, 0, len(planned))
	for _, p := range planned {
		l := lines[p.line]
		unit := l.creditUnitPrice(p.quantity, p.amount, d)
		item := map[string]any{"quantity": p.quantity, "unit_price": unit, "credited_invoice_line": p.line}
		for _, key := range []string{"product_id", "product_name", "description", "sku"} {
			if v := strings.TrimSpace(crud.Stringify(l.item[key])); v != "" {
				item[key] = v
			}
		}
		if variant := strings.TrimSpace(crud.Stringify(conv.FirstNonNil(l.item["variant_id"], l.item["product_variant_id"]))); variant != "" {
			item["variant_id"] = variant
		}
		packs.Carry(l.item, item, p.quantity)
		if item[packs.FieldQuantity] != nil {
			item[packs.FieldPrice] = unit * conv.ToFloat64(item[packs.FieldSize])
		}
		if off := money.ToMinor(money.Round(packs.Gross(item), d), d) - p.amount; off > 0 {
			item["discount"] = money.FromMinor(off, d)
		}
		if p.restock {
			item["restock"] = true
			if warehouse := strings.TrimSpace(crud.Stringify(l.item["warehouse_id"])); warehouse != "" {
				item["warehouse_id"] = warehouse
			}
			if len(p.picks.serials) > 0 {
				item["serial_numbers"] = p.picks.serials
			}
			if len(p.picks.batches) > 0 {
				item["batches"] = p.picks.batches
			}
		}
		items = append(items, item)
	}
	payload := map[string]any{
		"invoice_type":        invoicekind.TypeCreditNote,
		"status":              "sent",
		"credited_invoice_id": crud.Stringify(invoice["id"]),
		"customer_id":         invoice["customer_id"],
		"items":               items,
		"notes":               reason,
	}
	for _, key := range []string{"customer_name", "customer_email", "customer_phone", "customer_address", "currency", "warehouse_id"} {
		if v := strings.TrimSpace(crud.Stringify(invoice[key])); v != "" {
			payload[key] = v
		}
	}
	if number := strings.TrimSpace(crud.Stringify(invoice["invoice_number"])); number != "" {
		payload["reference"] = number
	}
	if discount > 0 {
		payload["discount"] = money.FromMinor(discount, d)
	}
	return payload
}

func formatQty(q float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.4f", q), "0"), ".")
}

func firstNonBlankString(values ...string) string {
	return conv.FirstNonBlank(values...)
}
