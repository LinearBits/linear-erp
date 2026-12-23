package orderbilling

import (
	"fmt"
	"math"
	"slices"

	"github.com/LinearBits/linear-erp/internal/pkg/apperr"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

// An order's goods leave stock once: on a delivery, or on the invoice that
// bills them when no delivery sent them first. An issued invoice line names
// what it bills of earlier deliveries (DeliveriesField) and ships the rest.

const (
	// DeliveredField is how much of an order line its deliveries sent, kept on
	// the order's line. On an invoice line it is how much of the line earlier
	// deliveries had sent.
	DeliveredField = "delivered_quantity"
	// DeliveredInvoicedField is how much of what an order line had delivered
	// its issued invoices bill, kept on the order's line.
	DeliveredInvoicedField = "delivered_invoiced_quantity"
	// DeliveriesField lists, on an invoice line, the delivery lines it bills.
	DeliveriesField = "deliveries"
)

// Batch is a quantity of one batch.
type Batch struct {
	BatchNumber string  `json:"batch_number"`
	Quantity    float64 `json:"quantity"`
}

// DeliveredPart is part of a line of a delivery, by the line's position on it.
type DeliveredPart struct {
	DeliveryID     string   `json:"delivery_id"`
	DeliveryNumber string   `json:"delivery_number,omitempty"`
	Line           int      `json:"line"`
	Quantity       float64  `json:"quantity"`
	SerialNumbers  []string `json:"serial_numbers,omitempty"`
	Batches        []Batch  `json:"batches,omitempty"`
	// OrderLine is the order line the goods were delivered for.
	OrderLine int `json:"-"`
	// WarehouseID is where they left from.
	WarehouseID string `json:"-"`
}

// LineDeliveries reads what an invoice line bills of earlier deliveries.
func LineDeliveries(item map[string]any) ([]DeliveredPart, error) {
	if parts, ok := item[DeliveriesField].([]DeliveredPart); ok {
		return parts, nil
	}
	raw := conv.ExtractItems(item[DeliveriesField])
	if len(raw) == 0 {
		return nil, nil
	}
	out := make([]DeliveredPart, len(raw))
	for i := range raw {
		row, ok := raw[i].(map[string]any)
		if !ok {
			return nil, apperr.Validation(DeliveriesField + " must be a list")
		}
		if err := conv.ToStruct(row, &out[i]); err != nil {
			return nil, apperr.Validation(DeliveriesField + " cannot be read")
		}
	}
	return out, nil
}

// LeftStock is how much of an order line has left stock: on its deliveries,
// and with the invoices that shipped what no delivery had sent.
func LeftStock(item map[string]any) float64 {
	return conv.ToFloat64(item[DeliveredField]) + ShippedByInvoices(item)
}

// ShippedByInvoices is how much of an order line its invoices took out of
// stock themselves.
func ShippedByInvoices(item map[string]any) float64 {
	return positive(conv.ToFloat64(item[InvoicedField]) - conv.ToFloat64(item[DeliveredInvoicedField]))
}

// DeliveredNotInvoiced is how much of an order line was delivered and is on no
// issued invoice yet.
func DeliveredNotInvoiced(item map[string]any) float64 {
	return positive(conv.ToFloat64(item[DeliveredField]) - conv.ToFloat64(item[DeliveredInvoicedField]))
}

// Unbilled is what is left of the delivered lines after the parts issued
// invoices bill, in the order given.
func Unbilled(delivered, billed []DeliveredPart) []DeliveredPart {
	out := make([]DeliveredPart, 0, len(delivered))
	for _, d := range delivered {
		for _, b := range billed {
			if b.DeliveryID == d.DeliveryID && b.Line == d.Line {
				d = without(d, b)
			}
		}
		if d.Quantity > quantityEpsilon {
			out = append(out, d)
		}
	}
	return out
}

// BillDelivered takes up to quantity units of one order line from what was
// delivered for it, oldest first, and returns the parts taken and what is left
// of all of it.
func BillDelivered(delivered []DeliveredPart, orderLine int, quantity float64) (parts, left []DeliveredPart) {
	for _, d := range delivered {
		if d.OrderLine != orderLine || quantity <= quantityEpsilon {
			left = append(left, d)
			continue
		}
		part := firstUnits(d, math.Min(quantity, d.Quantity))
		quantity = positive(quantity - part.Quantity)
		parts = append(parts, part)
		if rest := without(d, part); rest.Quantity > quantityEpsilon {
			left = append(left, rest)
		}
	}
	return parts, left
}

// firstUnits is quantity units of d, with the first of its serial numbers and
// batches.
func firstUnits(d DeliveredPart, quantity float64) DeliveredPart {
	part := d
	part.Quantity = quantity
	if n := int(math.Round(quantity)); n < len(d.SerialNumbers) {
		part.SerialNumbers = slices.Clone(d.SerialNumbers[:n])
	}
	part.Batches = nil
	need := quantity
	for _, b := range d.Batches {
		if need <= quantityEpsilon {
			break
		}
		take := math.Min(need, b.Quantity)
		part.Batches = append(part.Batches, Batch{BatchNumber: b.BatchNumber, Quantity: round(take, 4)})
		need -= take
	}
	return part
}

// without is d less part.
func without(d, part DeliveredPart) DeliveredPart {
	d.Quantity = round(d.Quantity-part.Quantity, 4)
	d.SerialNumbers = SerialsWithout(d.SerialNumbers, part.SerialNumbers)
	d.Batches = BatchesWithout(d.Batches, part.Batches)
	return d
}

// SerialsWithout is serials less the ones in taken.
func SerialsWithout(serials, taken []string) []string {
	if len(taken) == 0 {
		return serials
	}
	return slices.DeleteFunc(slices.Clone(serials), func(sn string) bool { return slices.Contains(taken, sn) })
}

// BatchesWithout is batches less the quantities in taken.
func BatchesWithout(batches, taken []Batch) []Batch {
	if len(taken) == 0 {
		return batches
	}
	gone := map[string]float64{}
	for _, t := range taken {
		gone[t.BatchNumber] += t.Quantity
	}
	var out []Batch
	for _, b := range batches {
		take := math.Min(gone[b.BatchNumber], b.Quantity)
		gone[b.BatchNumber] -= take
		if b.Quantity = round(b.Quantity-take, 4); b.Quantity > quantityEpsilon {
			out = append(out, b)
		}
	}
	return out
}

// JoinBatches adds up batches by their number, in the order they first appear.
func JoinBatches(lists ...[]Batch) []Batch {
	var out []Batch
	at := map[string]int{}
	for _, list := range lists {
		for _, b := range list {
			if i, seen := at[b.BatchNumber]; seen {
				out[i].Quantity = round(out[i].Quantity+b.Quantity, 4)
				continue
			}
			at[b.BatchNumber] = len(out)
			out = append(out, b)
		}
	}
	return out
}

// TotalQuantity adds up the parts.
func TotalQuantity(parts []DeliveredPart) float64 {
	total := 0.0
	for _, p := range parts {
		total += p.Quantity
	}
	return round(total, 4)
}

// FormatQuantity writes a quantity without trailing zeros.
func FormatQuantity(q float64) string { return formatQuantity(q) }

// LineName is how an order line is named in a message.
func LineName(item map[string]any, i int) string {
	for _, field := range []string{"product_name", "description"} {
		if name := conv.AsString(item[field]); name != "" {
			return name
		}
	}
	return fmt.Sprintf("line %d", i+1)
}

func positive(q float64) float64 {
	if q <= quantityEpsilon {
		return 0
	}
	return round(q, 4)
}
