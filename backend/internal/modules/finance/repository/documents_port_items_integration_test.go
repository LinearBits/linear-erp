//go:build integration

package repository

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

// An invoice of any status names the product or variant on its lines;
// deleted invoices and other companies' invoices do not count.
func TestDocumentsPortInvoicesListItem(t *testing.T) {
	f := newDocumentsFixture(t)
	product, variant, other := uuid.NewString(), uuid.NewString(), uuid.NewString()
	invoice := `INSERT INTO invoices (id, tenant_id, company_id, currency, invoice_type, status, total, amount_paid, balance_due, customer_id, items, deleted_at, invoice_number)
		VALUES ($1, $2::uuid, $3, 'USD', 'sales', $4, 10, 0, 10, $5, $6::jsonb, $7, 'INV-' || $1)`
	f.execRaw(invoice, uuid.NewString(), f.tn, f.co, "voided", f.customer,
		`[{"product_id":"`+product+`","variant_id":"`+variant+`","quantity":1}]`, nil)
	f.execRaw(invoice, uuid.NewString(), f.tn, f.co, "draft", f.customer,
		`[{"product_id":"`+other+`","quantity":1}]`, time.Now())

	for _, c := range []struct {
		name    string
		item    string
		variant bool
		want    bool
	}{
		{"product on a voided invoice", product, false, true},
		{"variant on a voided invoice", variant, true, true},
		{"product only on a deleted invoice", other, false, false},
		{"a variant id is not a product line", variant, false, false},
	} {
		got, err := f.documents.InvoicesListItem(f.ctx, f.tn, f.co, c.item, c.variant)
		if err != nil || got != c.want {
			t.Fatalf("%s: InvoicesListItem = %v, %v; want %v", c.name, got, err, c.want)
		}
	}
	if got, err := f.documents.InvoicesListItem(f.ctx, f.tn, "co-"+uuid.NewString(), product, false); err != nil || got {
		t.Fatalf("another company's invoices = %v, %v; want none", got, err)
	}
}
