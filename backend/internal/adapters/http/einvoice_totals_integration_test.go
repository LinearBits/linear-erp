//go:build integration

package http_test

import (
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"math"
	"math/rand"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

type electronicTotals struct {
	Off []float64 `xml:"AllowanceCharge>Amount"`
	Tax []struct {
		Amount float64   `xml:"TaxAmount"`
		Parts  []float64 `xml:"TaxSubtotal>TaxAmount"`
	} `xml:"TaxTotal"`
	Lines []struct {
		Net      float64 `xml:"LineExtensionAmount"`
		Quantity float64 `xml:"InvoicedQuantity"`
		Price    float64 `xml:"Price>PriceAmount"`
		Per      float64 `xml:"Price>BaseQuantity"`
		Off      float64 `xml:"AllowanceCharge>Amount"`
	} `xml:"InvoiceLine"`
	Net       float64 `xml:"LegalMonetaryTotal>LineExtensionAmount"`
	BeforeTax float64 `xml:"LegalMonetaryTotal>TaxExclusiveAmount"`
	Payable   float64 `xml:"LegalMonetaryTotal>PayableAmount"`
}

func (b *financeBooks) electronic(invoice any) electronicTotals {
	b.t.Helper()
	b.mustCall("makeEInvoice", map[string]any{"invoice_id": invoice})
	content, err := base64.StdEncoding.DecodeString(b.mustCall("getEInvoiceFile", map[string]any{"invoice_id": invoice})["content"].(string))
	require.NoError(b.t, err)
	var out electronicTotals
	require.NoError(b.t, xml.Unmarshal(content, &out), string(content))
	return out
}

// Whatever the prices, discounts, rates and currency of an invoice, its
// electronic form can be made and adds up to what was billed.
func TestEInvoice_AddsUpForAnyInvoice(t *testing.T) {
	r := rand.New(rand.NewSource(7)) //nolint:gosec // the same invoices each time
	for _, tc := range []struct {
		currency        string
		decimals        int
		inclusive, levy bool
	}{{"USD", 2, false, false}, {"USD", 2, true, true}, {"KWD", 3, false, true}, {"JPY", 0, true, false}} {
		t.Run(fmt.Sprintf("%s inclusive=%v levy=%v", tc.currency, tc.inclusive, tc.levy), func(t *testing.T) {
			b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
			b.exec(b.ctx, `UPDATE companies SET address = '1 River Street', city = 'Cairo', country = 'Egypt', tax_id = 'TAX-9', prices_include_tax = $2, currency = $3 WHERE id = $1`,
				b.companyID, tc.inclusive, tc.currency)
			if tc.levy {
				b.exec(b.ctx, `INSERT INTO tax_rules (id, tenant_id, company_id, tax_zone_id, name, rate, priority, is_compound)
					SELECT gen_random_uuid()::text, tenant_id, company_id, tax_zone_id, 'City levy', 2.5, 2, true FROM tax_rules WHERE company_id = $1`, b.companyID)
			}
			customer := b.create("Customer", map[string]any{"full_name": "Ada", "billing_country": "Kenya"})
			products := []string{"", ""}
			for i, tax := range []map[string]any{{}, {"tax_category": "exempt"}, {"tax_rate": 5}, {"tax_rate": 8.25}, {"tax_rate": 0}} {
				row := map[string]any{"name": "Service", "sku": fmt.Sprint("S-", i), "price": 1, "product_type": "service", "track_inventory": false}
				for k, v := range tax {
					row[k] = v
				}
				products = append(products, b.create("Product", row))
			}
			unit := math.Pow10(-tc.decimals)
			for range 30 {
				var items []any
				var sum float64
				for range 1 + r.Intn(4) {
					quantity := []float64{1, 2, 3, 0.75, 12, 1.333}[r.Intn(6)]
					price := math.Round(r.Float64()*[]float64{5, 50, 900}[r.Intn(3)]/unit+1) * unit
					line := map[string]any{"description": "Line & <x>", "quantity": quantity, "unit_price": price}
					if product := products[r.Intn(len(products))]; product != "" {
						line["product_id"] = product
					}
					amount := quantity * price
					switch r.Intn(4) {
					case 0:
						line["discount"], line["discount_type"] = float64(r.Intn(30)), "percent"
						amount *= 0.7
					case 1:
						line["discount"] = math.Floor(amount*0.1/unit) * unit
						amount *= 0.9
					}
					sum, items = sum+amount, append(items, line)
				}
				row := map[string]any{"customer_id": customer, "customer_name": "Ada", "status": "sent", "invoice_date": "2025-02-01", "items": items}
				if r.Intn(2) == 0 {
					row["discount"] = math.Max(0, math.Floor(sum*0.1/unit)-2) * unit
				}
				invoice, err := b.fin.Invoices().Create(b.ctx, row)
				require.NoError(t, err, items)
				made := b.electronic(invoice["id"])
				var net, off, tax float64
				for _, l := range made.Lines {
					net += l.Net
					per := l.Per
					if per == 0 {
						per = 1
					}
					require.InDelta(t, l.Net, l.Quantity/per*l.Price-l.Off, 0.6*unit, "%+v", l)
				}
				for _, amount := range made.Off {
					off += amount
				}
				for _, total := range made.Tax {
					tax += total.Amount
					for _, part := range total.Parts {
						total.Amount -= part
					}
					require.InDelta(t, 0, total.Amount, 1e-6)
				}
				require.InDelta(t, made.Net, net, 1e-6)
				require.InDelta(t, made.BeforeTax, net-off, 1e-6)
				require.InDelta(t, conv.ToFloat64(invoice["tax"]), tax, 1e-6)
				require.InDelta(t, conv.ToFloat64(invoice["total"]), made.Payable, 1e-6)
				require.InDelta(t, made.Payable, net-off+tax, 1e-6)
			}
		})
	}
}

// The other company is billed the tax that was charged, for a product with a
// rate of its own and for a tax levied on another, less a discount on the whole.
func TestIntercompany_TheBillCarriesTheTaxCharged(t *testing.T) {
	s := newSisterBooks(t, "USD")
	s.ours.exec(s.ours.ctx, `INSERT INTO tax_rules (id, tenant_id, company_id, tax_zone_id, name, rate, priority, is_compound)
		SELECT gen_random_uuid()::text, tenant_id, company_id, tax_zone_id, 'City levy', 10, 2, true FROM tax_rules WHERE company_id = $1`, s.ours.companyID)
	product := s.ours.create("Product", map[string]any{"name": "Service", "sku": "S-1", "price": 1000, "product_type": "service", "track_inventory": false, "tax_rate": 8.25})
	for name, line := range map[string]map[string]any{
		"own rate": {"product_id": product, "quantity": 1, "unit_price": 1000},
		"levy":     {"description": "Work", "quantity": 1, "unit_price": 1000},
	} {
		invoice, err := s.ours.fin.Invoices().Create(s.usCtx, map[string]any{
			"customer_id": s.customer, "status": "sent", "invoice_date": "2025-02-01", "items": []any{line}, "discount": 100,
		})
		require.NoError(t, err)
		bill := s.ok(t, s.usCtx, "draftSisterBill", map[string]any{"invoice_id": invoice["id"]})
		require.Equal(t, conv.ToFloat64(invoice["total"]), object(bill["bill"])["total"], "%s: %v", name, bill)
		require.NotEqual(t, true, bill["differs"], name)
	}
}

// Crediting a discounted invoice in full gives back all the tax it charged when
// one of its taxes is levied on another.
func TestCreditNote_GivesBackATaxOnATax(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	b.exec(b.ctx, `UPDATE companies SET address = '1 River Street', city = 'Cairo', country = 'Egypt', tax_id = 'TAX-9' WHERE id = $1`, b.companyID)
	b.exec(b.ctx, `INSERT INTO tax_rules (id, tenant_id, company_id, tax_zone_id, name, rate, priority, is_compound)
		SELECT gen_random_uuid()::text, tenant_id, company_id, tax_zone_id, 'City levy', 10, 2, true FROM tax_rules WHERE company_id = $1`, b.companyID)
	customer := b.create("Customer", map[string]any{"full_name": "Ada", "billing_country": "Kenya"})
	paper := func(extra map[string]any) map[string]any {
		row := map[string]any{"customer_id": customer, "customer_name": "Ada", "status": "sent", "invoice_date": "2025-02-01", "discount": 100}
		for k, v := range extra {
			row[k] = v
		}
		made, err := b.fin.Invoices().Create(b.ctx, row)
		require.NoError(t, err)
		return made
	}
	invoice := paper(map[string]any{"items": []any{map[string]any{"description": "Work", "quantity": 1, "unit_price": 1000}}})
	require.InDelta(t, 228.6, conv.ToFloat64(invoice["tax"]), 0.001, "14 percent of 900, and 10 percent of that and the 900")
	note := paper(map[string]any{"invoice_type": "credit_note", "credited_invoice_id": invoice["id"],
		"items": []any{map[string]any{"description": "Work", "quantity": 1, "unit_price": 1000, "credited_invoice_line": 0}}})
	require.InDelta(t, 228.6, conv.ToFloat64(note["tax"]), 0.001)
	require.InDelta(t, conv.ToFloat64(invoice["total"]), b.electronic(note["id"]).Payable, 0.001)
}
