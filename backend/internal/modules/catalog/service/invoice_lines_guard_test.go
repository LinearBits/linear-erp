package service

import (
	"context"
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type invoicedItems struct {
	plugincaps.FinanceDocumentsPort
	listed  map[string]bool
	variant []bool
}

func (f *invoicedItems) InvoicesListItem(_ context.Context, _, _, itemID string, variant bool) (bool, error) {
	f.variant = append(f.variant, variant)
	return f.listed[itemID], nil
}

// A product or variant on an invoice is neither deleted nor moved to another
// company; without finance there are no invoices to keep it.
func TestRefuseWhileOnInvoices(t *testing.T) {
	ctx := context.Background()
	reg := pluginkit.NewServiceRegistry()
	svc := &DefaultService{deps: pluginkit.ServiceDeps{Registry: reg}}
	if err := svc.refuseWhileOnInvoices(ctx, "t1", "c1", "product_id", "p1", "product"); err != nil {
		t.Fatalf("without finance = %v, want nil", err)
	}

	finance := &invoicedItems{listed: map[string]bool{"p1": true, "v1": true}}
	reg.Register(plugincaps.CapFinanceDocuments, plugincaps.FinanceDocumentsPort(finance))
	err := svc.refuseWhileOnInvoices(ctx, "t1", "c1", "product_id", "p1", "product")
	if !apperr.IsConflict(err) || !strings.Contains(err.Error(), "on invoices") {
		t.Fatalf("invoiced product = %v, want a conflict", err)
	}
	if err := svc.refuseWhileOnInvoices(ctx, "t1", "c1", "product_variant_id", "v1", "variant"); !apperr.IsConflict(err) {
		t.Fatalf("invoiced variant = %v, want a conflict", err)
	}
	if err := svc.refuseWhileOnInvoices(ctx, "t1", "c1", "product_id", "p2", "product"); err != nil {
		t.Fatalf("product on no invoice = %v, want nil", err)
	}
	if len(finance.variant) != 3 || finance.variant[0] || !finance.variant[1] || finance.variant[2] {
		t.Fatalf("variant flags passed to finance = %v", finance.variant)
	}
}
