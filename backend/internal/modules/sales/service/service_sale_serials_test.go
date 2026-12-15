package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestCheckLineSerials(t *testing.T) {
	cases := []struct {
		name    string
		qty     float64
		serials []string
		want    int
		wantErr bool
	}{
		{"exact", 2, []string{"A", " B "}, 2, false},
		{"too few", 2, []string{"A"}, 0, true},
		{"too many", 1, []string{"A", "B"}, 0, true},
		{"blank ignored", 1, []string{"", "A"}, 1, false},
		{"duplicate", 2, []string{"A", "A"}, 0, true},
		{"fractional qty", 1.5, []string{"A", "B"}, 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := checkLineSerials("p", tc.qty, tc.serials)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if err != nil && apperr.HTTPStatus(err) != 422 {
				t.Fatalf("status %d, want 422", apperr.HTTPStatus(err))
			}
			if !tc.wantErr && len(got) != tc.want {
				t.Fatalf("got %v", got)
			}
		})
	}
}

func TestCheckLineBatches(t *testing.T) {
	cases := []struct {
		name    string
		qty     float64
		picks   []types.SaleBatchPick
		want    []types.SaleBatchPick
		wantErr bool
	}{
		{"exact", 3, []types.SaleBatchPick{{BatchNumber: "B1", Quantity: 2}, {BatchNumber: "B2", Quantity: 1}}, []types.SaleBatchPick{{BatchNumber: "B1", Quantity: 2}, {BatchNumber: "B2", Quantity: 1}}, false},
		{"merged", 3, []types.SaleBatchPick{{BatchNumber: "B1", Quantity: 2}, {BatchNumber: " B1", Quantity: 1}}, []types.SaleBatchPick{{BatchNumber: "B1", Quantity: 3}}, false},
		{"short", 3, []types.SaleBatchPick{{BatchNumber: "B1", Quantity: 2}}, nil, true},
		{"none", 1, nil, nil, true},
		{"blank number", 1, []types.SaleBatchPick{{Quantity: 1}}, nil, true},
		{"zero qty", 1, []types.SaleBatchPick{{BatchNumber: "B1", Quantity: 1}, {BatchNumber: "B2", Quantity: 0}}, nil, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := checkLineBatches("p", tc.qty, tc.picks)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			if len(got) != len(tc.want) {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("got %+v, want %+v", got, tc.want)
				}
			}
		})
	}
}

type serialSaleHarness struct {
	repo *testutil.MockEntityRepository
	svc  *DefaultService
	ctx  context.Context
}

func newSerialSaleHarness(t *testing.T) *serialSaleHarness {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	seedTestSession(repo, "tenant-test", "company-test")
	for _, p := range []map[string]any{
		{"id": "p-serial", "track_serial_numbers": true},
		{"id": "p-batch", "track_batches": true},
		{"id": "p-plain"},
	} {
		p["tenant_id"], p["company_id"], p["name"], p["price"], p["allow_negative_stock"] = "tenant-test", "company-test", p["id"], 10.0, true
		repo.Seed("Product", p)
		repo.Seed("StockLevel", map[string]any{
			"id": "sl-" + p["id"].(string), "tenant_id": "tenant-test", "company_id": "company-test",
			"product_id": p["id"], "warehouse_id": "wh-1", "quantity_on_hand": 10.0, "quantity_available": 10.0,
		})
	}
	repo.Seed("Warehouse", map[string]any{"id": "wh-1", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Main", "status": "active"})
	for _, sn := range []map[string]any{
		{"id": "sn1", "serial": "SN-1", "product_id": "p-serial", "status": "available", "warehouse_id": "wh-1"},
		{"id": "sn2", "serial": "SN-2", "product_id": "p-serial", "status": "available"},
		{"id": "sn3", "serial": "SN-3", "product_id": "p-serial", "status": "sold", "sale_id": "other-sale"},
		{"id": "sn4", "serial": "SN-4", "product_id": "p-serial", "status": "available", "warehouse_id": "wh-2"},
		{"id": "sn5", "serial": "SN-5", "product_id": "p-plain", "status": "available"},
	} {
		sn["tenant_id"], sn["company_id"] = "tenant-test", "company-test"
		repo.Seed("SerialNumber", sn)
	}
	for _, b := range []map[string]any{
		{"id": "b1", "batch_number": "B1", "product_id": "p-batch", "quantity": 3.0, "status": "active"},
		{"id": "b2", "batch_number": "B2", "product_id": "p-batch", "quantity": 5.0, "status": "active", "expiry_date": time.Now().Add(-48 * time.Hour)},
	} {
		b["tenant_id"], b["company_id"] = "tenant-test", "company-test"
		repo.Seed("Batch", b)
	}
	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: salesTestRegistry(crud.NewCRUDPort(repo)), EventBus: events.NewBus(), TxMgr: testutil.NoOpTxManager{}}), newMockSaleStore(repo)).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-test", CompanyID: "company-test", UserID: "user-test", Role: "admin"})
	registerSaleTaxCaps(svc, crud.NewCRUDPort(repo))
	return &serialSaleHarness{repo: repo, svc: svc, ctx: ctx}
}

func (h *serialSaleHarness) sell(id string, item types.ProcessSaleItem) error {
	total := decimal.NewFromFloat(10 * item.Quantity)
	item.UnitPrice = decimal.NewFromFloat(10)
	_, err := h.svc.ProcessSaleTransaction(h.ctx, types.ProcessSaleRequest{
		SessionID:      testSessionID,
		IdempotencyKey: id, Items: []types.ProcessSaleItem{item},
		Subtotal: total, Total: total, PaymentMethod: "cash", WarehouseID: "wh-1",
	})
	return err
}

func (h *serialSaleHarness) row(t *testing.T, entity, id string) map[string]any {
	t.Helper()
	rows, _, err := h.repo.List(h.ctx, entity, map[string]any{"id": id}, 1, 0)
	if err != nil || len(rows) == 0 {
		t.Fatalf("%s %s: %v", entity, id, err)
	}
	return rows[0]
}

func TestProcessSale_SerialTrackedLineMarksSerialsSold(t *testing.T) {
	h := newSerialSaleHarness(t)
	if err := h.sell("sale-1", types.ProcessSaleItem{ProductID: "p-serial", Quantity: 2, SerialNumbers: []string{"SN-1", "SN-2"}}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"sn1", "sn2"} {
		row := h.row(t, "SerialNumber", id)
		if row["status"] != "sold" || row["sale_id"] != saleID("tenant-test", "company-test", "sale-1") {
			t.Fatalf("%s not sold to the sale: %+v", id, row)
		}
	}
	sale := h.row(t, "Sale", saleID("tenant-test", "company-test", "sale-1"))
	lines := recordedLinePicks(sale["items"])
	if len(lines) != 1 || len(lines[0].SerialNumbers) != 2 {
		t.Fatalf("sale items do not carry the serials: %+v", sale["items"])
	}
	// A replay of the same sale is answered idempotently and sells nothing again.
	if err := h.sell("sale-1", types.ProcessSaleItem{ProductID: "p-serial", Quantity: 2, SerialNumbers: []string{"SN-1", "SN-2"}}); err != nil {
		t.Fatalf("replay: %v", err)
	}
	// Another sale cannot sell the same serial.
	err := h.sell("sale-2", types.ProcessSaleItem{ProductID: "p-serial", Quantity: 1, SerialNumbers: []string{"SN-1"}})
	if apperr.HTTPStatus(err) != 422 || !strings.Contains(err.Error(), "not available") {
		t.Fatalf("second sale of SN-1: err %v", err)
	}
}

func TestProcessSale_SerialAndBatchRefusals(t *testing.T) {
	cases := []struct {
		name string
		item types.ProcessSaleItem
		want string
	}{
		{"serials missing", types.ProcessSaleItem{ProductID: "p-serial", Quantity: 1}, "are required"},
		{"serial count short", types.ProcessSaleItem{ProductID: "p-serial", Quantity: 2, SerialNumbers: []string{"SN-1"}}, "are required"},
		{"serial unregistered", types.ProcessSaleItem{ProductID: "p-serial", Quantity: 1, SerialNumbers: []string{"NOPE"}}, "not registered"},
		{"serial sold elsewhere", types.ProcessSaleItem{ProductID: "p-serial", Quantity: 1, SerialNumbers: []string{"SN-3"}}, "not available"},
		{"serial in another warehouse", types.ProcessSaleItem{ProductID: "p-serial", Quantity: 1, SerialNumbers: []string{"SN-4"}}, "another warehouse"},
		{"serial of another product", types.ProcessSaleItem{ProductID: "p-serial", Quantity: 1, SerialNumbers: []string{"SN-5"}}, "another product"},
		{"batches missing", types.ProcessSaleItem{ProductID: "p-batch", Quantity: 1}, "must add up"},
		{"batch insufficient", types.ProcessSaleItem{ProductID: "p-batch", Quantity: 4, Batches: []types.SaleBatchPick{{BatchNumber: "B1", Quantity: 4}}}, "left"},
		{"batch expired", types.ProcessSaleItem{ProductID: "p-batch", Quantity: 1, Batches: []types.SaleBatchPick{{BatchNumber: "B2", Quantity: 1}}}, "expired"},
		{"batch unknown", types.ProcessSaleItem{ProductID: "p-batch", Quantity: 1, Batches: []types.SaleBatchPick{{BatchNumber: "B9", Quantity: 1}}}, "not registered"},
		{"untracked with serials", types.ProcessSaleItem{ProductID: "p-plain", Quantity: 1, SerialNumbers: []string{"SN-5"}}, "does not track"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newSerialSaleHarness(t)
			err := h.sell("sale-x", tc.item)
			if apperr.HTTPStatus(err) != 422 || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v (status %d), want 422 %q", err, apperr.HTTPStatus(err), tc.want)
			}
		})
	}
}

func TestProcessSale_BatchTrackedLineTakesBatchQuantity(t *testing.T) {
	h := newSerialSaleHarness(t)
	if err := h.sell("sale-b", types.ProcessSaleItem{ProductID: "p-batch", Quantity: 2, Batches: []types.SaleBatchPick{{BatchNumber: "B1", Quantity: 2}}}); err != nil {
		t.Fatal(err)
	}
	b := h.row(t, "Batch", "b1")
	if conv.ToFloat64(b["quantity"]) != 1 || b["status"] != "active" {
		t.Fatalf("batch after sale: %+v", b)
	}
	if err := h.sell("sale-b", types.ProcessSaleItem{ProductID: "p-batch", Quantity: 2, Batches: []types.SaleBatchPick{{BatchNumber: "B1", Quantity: 2}}}); err != nil {
		t.Fatalf("replay: %v", err)
	}
	if conv.ToFloat64(h.row(t, "Batch", "b1")["quantity"]) != 1 {
		t.Fatal("replay took the batch quantity again")
	}
	if err := h.sell("sale-c", types.ProcessSaleItem{ProductID: "p-batch", Quantity: 1, Batches: []types.SaleBatchPick{{BatchNumber: "B1", Quantity: 1}}}); err != nil {
		t.Fatal(err)
	}
	b = h.row(t, "Batch", "b1")
	if conv.ToFloat64(b["quantity"]) != 0 || b["status"] != "depleted" {
		t.Fatalf("emptied batch: %+v", b)
	}
}

func TestRestoreVoidSerialsAndBatches(t *testing.T) {
	h := newSerialSaleHarness(t)
	if err := h.sell("sale-v", types.ProcessSaleItem{ProductID: "p-serial", Quantity: 1, SerialNumbers: []string{"SN-1"}}); err != nil {
		t.Fatal(err)
	}
	if err := h.sell("sale-w", types.ProcessSaleItem{ProductID: "p-batch", Quantity: 3, Batches: []types.SaleBatchPick{{BatchNumber: "B1", Quantity: 3}}}); err != nil {
		t.Fatal(err)
	}
	repo := crud.NewCRUDPort(h.repo)
	for _, key := range []string{"sale-v", "sale-w"} {
		id := saleID("tenant-test", "company-test", key)
		if err := h.svc.restoreVoidSerialsAndBatches(h.ctx, repo, h.row(t, "Sale", id), "tenant-test", "company-test", id, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	sn := h.row(t, "SerialNumber", "sn1")
	if sn["status"] != "available" || sn["sale_id"] != nil {
		t.Fatalf("voided serial: %+v", sn)
	}
	b := h.row(t, "Batch", "b1")
	if conv.ToFloat64(b["quantity"]) != 3 || b["status"] != "active" {
		t.Fatalf("voided batch: %+v", b)
	}
}

// A serial that moved on after the sale (written off here) cannot come back
// with a void that restores the whole quantity: the void is refused instead of
// leaving one more on hand than there are serials.
func TestRestoreVoidSerialsRefusesASerialNoLongerSoldToTheSale(t *testing.T) {
	h := newSerialSaleHarness(t)
	if err := h.sell("sale-x", types.ProcessSaleItem{ProductID: "p-serial", Quantity: 1, SerialNumbers: []string{"SN-1"}}); err != nil {
		t.Fatal(err)
	}
	repo := crud.NewCRUDPort(h.repo)
	if _, err := repo.Update(h.ctx, "SerialNumber", "sn1", map[string]any{"status": "scrapped"}); err != nil {
		t.Fatal(err)
	}
	id := saleID("tenant-test", "company-test", "sale-x")
	err := h.svc.restoreVoidSerialsAndBatches(h.ctx, repo, h.row(t, "Sale", id), "tenant-test", "company-test", id, time.Now())
	if err == nil || !strings.Contains(err.Error(), "SN-1") || !strings.Contains(err.Error(), "cannot be voided") {
		t.Fatalf("void with a serial that is no longer sold = %v, want a refusal naming the serial", err)
	}
	if sn := h.row(t, "SerialNumber", "sn1"); sn["status"] != "scrapped" {
		t.Fatalf("serial after the refused void: %+v", sn)
	}
}
