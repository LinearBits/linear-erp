package loyalty

import (
	"context"
	"maps"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type stubInvoiceCRUD struct {
	plugincaps.CRUDPort
	rows map[string]map[string]any
}

func (s stubInvoiceCRUD) List(_ context.Context, _ string, filter map[string]any, _, _ int32) ([]map[string]any, int64, error) {
	id, _ := filter["id"].(string)
	row, ok := s.rows[id]
	if !ok {
		return nil, 0, nil
	}
	// Like the database: a list has a few fields, or those that are named.
	named, ok := filter["__fields"].([]string)
	if !ok {
		named = []string{"id", "customer_id", "status", "total"}
	}
	out := map[string]any{}
	for _, field := range named {
		if value, stored := row[field]; stored {
			out[field] = value
		}
	}
	return []map[string]any{out}, 1, nil
}

// An invoice of the till or of an opening balance earns nothing: the module has
// no service here, so it would panic if one were taken for a sale.
func TestOnInvoicePaidLeavesOtherInvoicesAlone(t *testing.T) {
	for name, fields := range map[string]map[string]any{
		"an opening balance": {"invoice_type": "sales", "is_opening": true},
		"a sale at the till": {"invoice_type": "sales", "sale_id": "sale-1"},
		"a supplier's bill":  {"invoice_type": "purchase"},
	} {
		t.Run(name, func(t *testing.T) {
			invoice := map[string]any{"id": "inv-1", "customer_id": "c-1", "status": "paid", "total": 100.0}
			maps.Copy(invoice, fields)
			mod := &Module{deps: pluginkit.ServiceDeps{CRUD: stubInvoiceCRUD{rows: map[string]map[string]any{"inv-1": invoice}}}}
			if err := mod.onInvoicePaid(t.Context(), events.Event{TenantID: "t1", CompanyID: "c1", EntityID: "inv-1"}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestOnCreditNoteIssuedSkipsInactiveStatuses(t *testing.T) {
	for _, status := range []string{"draft", "voided", "cancelled"} {
		t.Run(status, func(t *testing.T) {
			mod := &Module{deps: pluginkit.ServiceDeps{CRUD: stubInvoiceCRUD{rows: map[string]map[string]any{
				"cn-1": {
					"id": "cn-1", "invoice_type": "credit_note", "status": status,
					"credited_invoice_id": "inv-1", "total": 50.0,
				},
			}}}}
			// If status filtering were missing, ReverseDocumentReturn would panic on nil m.svc.
			err := mod.onCreditNoteIssued(context.Background(), events.Event{
				TenantID: "t1", EntityID: "cn-1", Payload: map[string]any{"company_id": "c1"},
			})
			if err != nil {
				t.Fatalf("status %q returned err = %v, want nil", status, err)
			}
		})
	}
}

func TestIsEligibleLoyaltyInvoice(t *testing.T) {
	for _, tc := range []struct {
		name string
		inv  map[string]any
		want bool
	}{
		{"nil invoice", nil, false},
		{"standard sales invoice", map[string]any{"invoice_type": "sales", "customer_id": "c1"}, true},
		{"layaway sales invoice with sales_order_id", map[string]any{"invoice_type": "sales", "customer_id": "c1", "sales_order_id": "so-1"}, true},
		{"pos sale invoice skipped", map[string]any{"invoice_type": "sales", "customer_id": "c1", "sale_id": "sale-1"}, false},
		{"opening balance invoice skipped", map[string]any{"invoice_type": "sales", "customer_id": "c1", "is_opening": true}, false},
		{"purchase bill skipped", map[string]any{"invoice_type": "purchase", "customer_id": "c1"}, false},
		{"credit note skipped", map[string]any{"invoice_type": "credit_note", "customer_id": "c1"}, false},
		{"missing customer skipped", map[string]any{"invoice_type": "sales"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := isEligibleLoyaltyInvoice(tc.inv); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCreditNoteShare(t *testing.T) {
	inv := map[string]any{"total": 115.0, "tax": 15.0}
	if got := creditNoteShare(map[string]any{"total": 57.5, "tax": 7.5}, inv); got != 0.5 {
		t.Fatalf("partial credit share = %v, want 0.5", got)
	}
	if got := creditNoteShare(map[string]any{"total": 200.0, "tax": 0.0}, inv); got != 1 {
		t.Fatalf("over-credit share = %v, want 1", got)
	}
	if got := creditNoteShare(map[string]any{"total": 0.0}, inv); got != 0 {
		t.Fatalf("zero credit share = %v, want 0", got)
	}
}
