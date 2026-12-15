package service

import (
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// newTrackedReturnHarness is the return harness with p1 serial- or
// batch-tracked and sale s1 carrying the serials/batches it sold.
func newTrackedReturnHarness(t *testing.T, tracking string, saleLine map[string]any) *returnHarness {
	t.Helper()
	h := newReturnHarness(t, permissiveAuthPort{})
	h.seedSale(map[string]any{"payment_method": "cash", "amount": 110.0})
	h.returns.resp = oneLineValidation(55, 5)
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	repo := crud.NewCRUDPort(h.repo)
	if _, err := repo.Update(ctx, "Product", "p1", map[string]any{tracking: true}); err != nil {
		t.Fatal(err)
	}
	line := map[string]any{"product_id": "p1", "quantity": 2.0, "unit_price": 50.0, "line_total": 100.0, "tax_total": 10.0, "warehouse_id": "w1"}
	for k, v := range saleLine {
		line[k] = v
	}
	if _, err := repo.Update(ctx, "Sale", "s1", map[string]any{"items": []any{line}}); err != nil {
		t.Fatal(err)
	}
	return h
}

func (h *returnHarness) processTrackedReturn(t *testing.T, key string, item ProcessReturnItem) error {
	t.Helper()
	item.ProductID, item.Quantity = "p1", 1
	_, err := h.svc.ProcessReturn(testutil.ScopedContext(t, "t1", "c1", "u1", "admin"), ProcessReturnRequest{
		SaleID: "s1", IdempotencyKey: key, RegisterID: "reg-1", SessionID: "sess-1",
		Items: []ProcessReturnItem{item},
	})
	return err
}

func seedSoldSerials(h *returnHarness, saleID string, serials ...string) {
	for _, sn := range serials {
		h.repo.Seed("SerialNumber", map[string]any{
			"id": "row-" + sn, "tenant_id": "t1", "company_id": "c1", "product_id": "p1",
			"serial": sn, "status": "sold", "sale_id": saleID, "warehouse_id": "w-old",
		})
	}
}

func TestProcessReturn_RestockedSerialBecomesAvailable(t *testing.T) {
	h := newTrackedReturnHarness(t, "track_serial_numbers", map[string]any{"serial_numbers": []any{"SN-A", "SN-B"}})
	seedSoldSerials(h, "s1", "SN-A", "SN-B")
	if err := h.processTrackedReturn(t, "k1", ProcessReturnItem{SerialNumbers: []string{"SN-A"}}); err != nil {
		t.Fatal(err)
	}
	a := listRows(t, h, "SerialNumber", map[string]any{"id": "row-SN-A"})[0]
	if a["status"] != "available" || a["sale_id"] != nil || a["warehouse_id"] != "w1" {
		t.Fatalf("restocked serial: %+v", a)
	}
	if b := listRows(t, h, "SerialNumber", map[string]any{"id": "row-SN-B"})[0]; b["status"] != "sold" {
		t.Fatalf("unreturned serial changed: %+v", b)
	}
	// Returning the same serial again is refused.
	if err := h.processTrackedReturn(t, "k2", ProcessReturnItem{SerialNumbers: []string{"SN-A"}}); apperr.HTTPStatus(err) != 422 || !strings.Contains(err.Error(), "is not out on this sale") {
		t.Fatalf("second return of SN-A: %v", err)
	}
}

func TestProcessReturn_DamagedSerialIsMarkedReturned(t *testing.T) {
	h := newTrackedReturnHarness(t, "track_serial_numbers", map[string]any{"serial_numbers": []any{"SN-A", "SN-B"}})
	seedSoldSerials(h, "s1", "SN-A", "SN-B")
	no := false
	if err := h.processTrackedReturn(t, "k1", ProcessReturnItem{SerialNumbers: []string{"SN-A"}, Restock: &no}); err != nil {
		t.Fatal(err)
	}
	a := listRows(t, h, "SerialNumber", map[string]any{"id": "row-SN-A"})[0]
	if a["status"] != "returned" || a["warehouse_id"] != "w-old" {
		t.Fatalf("damaged serial: %+v", a)
	}
}

func TestProcessReturn_SerialRefusals(t *testing.T) {
	cases := []struct {
		name string
		item ProcessReturnItem
		want string
	}{
		{"no serial", ProcessReturnItem{}, "serial number(s) are required"},
		{"serial not on the sale", ProcessReturnItem{SerialNumbers: []string{"SN-X"}}, "was not sold on this sale line"},
		{"serial sold to another sale", ProcessReturnItem{SerialNumbers: []string{"SN-B"}}, "is not out on this sale"},
		{"batches instead of serials", ProcessReturnItem{Batches: []types.SaleBatchPick{{BatchNumber: "B1", Quantity: 1}}}, "send serial_numbers"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newTrackedReturnHarness(t, "track_serial_numbers", map[string]any{"serial_numbers": []any{"SN-A", "SN-B"}})
			seedSoldSerials(h, "s1", "SN-A")
			seedSoldSerials(h, "other-sale", "SN-B")
			if err := h.processTrackedReturn(t, "k1", tc.item); apperr.HTTPStatus(err) != 422 || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want 422 %q", err, tc.want)
			}
			if rets := listRows(t, h, "Return", map[string]any{"sale_id": "s1"}); len(rets) != 0 {
				t.Fatalf("refused return was recorded: %+v", rets)
			}
		})
	}
}

func TestProcessReturn_BatchReturnsLimitedToWhatTheSaleTook(t *testing.T) {
	setup := func(t *testing.T) *returnHarness {
		h := newTrackedReturnHarness(t, "track_batches", map[string]any{
			"batches": []any{map[string]any{"batch_number": "B1", "quantity": 2.0}},
		})
		h.repo.Seed("Batch", map[string]any{"id": "b1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "batch_number": "B1", "quantity": 0.0, "status": "depleted"})
		h.repo.Seed("Return", map[string]any{
			"id": "ret-0", "tenant_id": "t1", "company_id": "c1", "sale_id": "s1", "status": "completed", "total": 0.0,
			"items": []any{map[string]any{"product_id": "p1", "quantity_returned": 1.0, "batches": []any{map[string]any{"batch_number": "B1", "quantity": 1.0}}}},
		})
		return h
	}

	t.Run("restocked", func(t *testing.T) {
		h := setup(t)
		if err := h.processTrackedReturn(t, "k1", ProcessReturnItem{Batches: []types.SaleBatchPick{{BatchNumber: "B1", Quantity: 1}}}); err != nil {
			t.Fatal(err)
		}
		b := listRows(t, h, "Batch", map[string]any{"id": "b1"})[0]
		if conv.ToFloat64(b["quantity"]) != 1 || b["status"] != "active" {
			t.Fatalf("batch after restock: %+v", b)
		}
		// Both units B1 gave the sale are back now.
		if err := h.processTrackedReturn(t, "k2", ProcessReturnItem{Batches: []types.SaleBatchPick{{BatchNumber: "B1", Quantity: 1}}}); apperr.HTTPStatus(err) != 422 || !strings.Contains(err.Error(), "already returned") {
			t.Fatalf("over-return of B1: %v", err)
		}
	})
	t.Run("not restocked", func(t *testing.T) {
		h := setup(t)
		no := false
		if err := h.processTrackedReturn(t, "k1", ProcessReturnItem{Restock: &no, Batches: []types.SaleBatchPick{{BatchNumber: "B1", Quantity: 1}}}); err != nil {
			t.Fatal(err)
		}
		if b := listRows(t, h, "Batch", map[string]any{"id": "b1"})[0]; conv.ToFloat64(b["quantity"]) != 0 {
			t.Fatalf("damaged units went back onto the batch: %+v", b)
		}
	})
	t.Run("batch not on the sale", func(t *testing.T) {
		h := setup(t)
		if err := h.processTrackedReturn(t, "k1", ProcessReturnItem{Batches: []types.SaleBatchPick{{BatchNumber: "B7", Quantity: 1}}}); apperr.HTTPStatus(err) != 422 || !strings.Contains(err.Error(), "was not sold") {
			t.Fatalf("foreign batch: %v", err)
		}
	})
}
