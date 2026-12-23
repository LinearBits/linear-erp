//go:build integration

package http_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	inventorytypes "github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	salestypes "github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// countedTill is a shop whose shelves are counted while its till sells.
type countedTill struct {
	*tillRma
	lamp     string
	counting context.Context
}

func newCountedTill(t *testing.T, name string) *countedTill {
	t.Helper()
	f := &countedTill{tillRma: newTillRma(t, name)}
	f.lamp = f.product("lamp", 4, 10, m{"price": 10})
	f.counting = tenant.WithScope(f.ctx, tenant.Scope{TenantID: f.tenantID, CompanyID: f.companyID, UserID: "it-counter", Role: "tenant_admin"})
	_, err := f.db.Exec(f.ctx, `UPDATE cashier_sessions SET opened_at = now() - interval '2 hours' WHERE id = $1`, f.session)
	f.must("open the till earlier", err)
	return f
}

// count counts the lamps on the shelf and leaves the sheet open.
func (f *countedTill) count(quantity float64) string {
	f.t.Helper()
	id := uuid.NewString()
	_, err := f.inventory.StartStockCount(f.counting, inventorytypes.StartStockCountRequest{ID: id, WarehouseID: f.warehouse, CountType: "full_count"})
	f.must("start the count", err)
	out, err := f.inventory.SaveStockCountLines(f.counting, inventorytypes.SaveStockCountLinesRequest{
		StockCountID: id, Lines: []inventorytypes.StockCountEntry{{ProductID: f.lamp, CountedQuantity: &quantity}},
	})
	f.must("count the lamps", err)
	if out.Lines[0].Status != inventorytypes.CountLineSaved {
		f.t.Fatalf("count the lamps = %+v", out.Lines[0])
	}
	return id
}

func (f *countedTill) finish(id string) {
	f.t.Helper()
	_, err := f.inventory.CompleteStockCount(f.counting, inventorytypes.CompleteStockCountRequest{StockCountID: id})
	f.must("finish the count", err)
}

func (f *countedTill) approveCount(id string) error {
	_, err := f.inventory.ApproveStockCount(f.counting, inventorytypes.ApproveStockCountRequest{StockCountID: id})
	return err
}

// arrives is a sale of lamps made at soldAt without a connection, sent now.
func (f *countedTill) arrives(quantity int64, soldAt time.Time) string {
	f.t.Helper()
	total := decimal.NewFromInt(quantity * 10)
	sale, err := f.sales.ProcessSaleTransaction(f.scope, salestypes.ProcessSaleRequest{
		SessionID: f.session, RegisterID: f.register, WarehouseID: f.warehouse, CustomerID: f.customer,
		TenantID: f.tenantID, CompanyID: f.companyID, IdempotencyKey: uuid.NewString(), QueuedAt: &soldAt,
		Items:         []salestypes.ProcessSaleItem{{ProductID: f.lamp, Quantity: float64(quantity), UnitPrice: decimal.NewFromInt(10), LineTotal: total}},
		PaymentMethod: "cash", Subtotal: total, Total: total, AmountReceived: total,
	})
	f.must("send the sale made without a connection", err)
	return sale.SaleID
}

// A sale made without a connection before the shelf was counted reaches the
// books after it: the counter saw the shelf without those goods, so they are
// no shortage of their own.
func TestSaleWithoutAConnectionBeforeTheShelfWasCounted(t *testing.T) {
	f := newCountedTill(t, "CountLateSale")
	soldAt := time.Now()
	time.Sleep(5 * time.Millisecond)
	id := f.count(8)
	sale := f.arrives(2, soldAt)
	f.finish(id)
	f.must("approve", f.approveCount(id))
	f.wantStock("counted", f.lamp, 8, 0)

	// The same for goods taken back without a connection.
	backAt := time.Now()
	time.Sleep(5 * time.Millisecond)
	id = f.count(9)
	line := 0
	_, err := f.sales.(*salesservice.DefaultService).ProcessReturn(f.scope, salesservice.ProcessReturnRequest{
		SaleID: sale, IdempotencyKey: uuid.NewString(), RefundMethod: "cash", Reason: "too bright", RegisterID: f.register, SessionID: f.session, QueuedAt: &backAt,
		Items: []salesservice.ProcessReturnItem{{ProductID: f.lamp, Quantity: 1, SaleLineIndex: &line, Condition: "new"}},
	})
	f.must("send the return made without a connection", err)
	f.finish(id)
	f.must("approve", f.approveCount(id))
	f.wantStock("counted again", f.lamp, 9, 0)
}

// The sale arrives when the count is finished and waits for approval: its
// difference no longer holds, and finishing it again works it out anew.
func TestSaleWithoutAConnectionAfterTheCountWasFinished(t *testing.T) {
	f := newCountedTill(t, "CountLaterSale")
	soldAt := time.Now()
	time.Sleep(5 * time.Millisecond)
	id := f.count(8)
	f.finish(id)
	f.arrives(2, soldAt)
	if err := f.approveCount(id); err == nil || !strings.Contains(err.Error(), "lamp") {
		t.Fatalf("approve = %v, want a refusal naming the lamp", err)
	}
	f.wantStock("refused", f.lamp, 8, 0)
	_, err := f.inventory.ReopenStockCount(f.counting, inventorytypes.ReopenStockCountRequest{StockCountID: id})
	f.must("send it back", err)
	f.finish(id)
	f.arrives(1, time.Now())
	f.must("approve", f.approveCount(id))
	f.wantStock("counted", f.lamp, 7, 0)
}
