//go:build integration

package service_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
)

// Whatever changes the stock of an order or a transfer locks the rows in the
// same order as a sale at the till, however its lines are listed. Each step
// meets such a sale with one row in the middle held by a third person.
func TestOrdersAndTransfersLockStockInOneOrder(t *testing.T) {
	type goods struct {
		*invoiceStockFixture
		order, delivery map[string]any
		products        []string
		transfer        string
	}
	lines := func(products []string, quantity float64) []any {
		out := make([]any, 0, len(products))
		for i := len(products) - 1; i >= 0; i-- {
			out = append(out, map[string]any{"product_id": products[i], "quantity": quantity, "unit_price": 20})
		}
		return out
	}
	hold := func(ctx context.Context, g *goods) error { return g.svc.HoldSalesOrderStock(ctx, g.order, g.warehouse) }
	ship := func(ctx context.Context, g *goods) error {
		return g.svc.ShipSalesDelivery(ctx, g.delivery, g.order)
	}
	create := func(ctx context.Context, g *goods) error {
		req := types.CreateStockTransferRequest{ID: g.transfer, FromWarehouseID: g.warehouse, ToWarehouseID: uuid.NewString()}
		g.exec(`INSERT INTO warehouses (id, tenant_id, company_id, name) VALUES ($1, $2, $3, 'Shop')`, req.ToWarehouseID, g.tenantID, g.companyID)
		for i := len(g.products) - 1; i >= 0; i-- {
			req.Items = append(req.Items, types.CreateStockTransferLine{ProductID: g.products[i], Quantity: 2})
		}
		_, err := g.svc.CreateStockTransfer(ctx, req)
		return err
	}
	steps := []struct {
		name          string
		before, meets func(context.Context, *goods) error
	}{
		{"an order is confirmed", nil, hold},
		{"an order is cancelled", hold, func(ctx context.Context, g *goods) error {
			return g.svc.ReleaseSalesOrderStock(ctx, g.order["id"].(string))
		}},
		{"an order holds less", hold, func(ctx context.Context, g *goods) error {
			g.order["items"] = lines(g.products, 1)
			return g.svc.TrimSalesOrderStock(ctx, g.order)
		}},
		{"a delivery is sent", hold, func(ctx context.Context, g *goods) error {
			g.order["items"] = lines(g.products[:2], 1)
			return ship(ctx, g)
		}},
		{"a delivery comes back", ship, func(ctx context.Context, g *goods) error {
			if err := g.svc.LockSalesOrderStock(ctx, g.order, g.warehouse, g.delivery["id"].(string)); err != nil {
				return err
			}
			if err := g.svc.ReturnSalesDelivery(ctx, g.delivery); err != nil {
				return err
			}
			return g.svc.HoldAvailableSalesOrderStock(ctx, g.order, g.warehouse)
		}},
		{"an invoice is issued", hold, func(ctx context.Context, g *goods) error {
			invoice := g.document("sales", "sent")
			invoice["sales_order_id"], invoice["items"] = g.order["id"], lines(g.products[2:], 2)
			if err := g.svc.IssueInvoiceStock(ctx, invoice); err != nil {
				return err
			}
			return g.svc.ReleaseSalesOrderStock(ctx, g.order["id"].(string))
		}},
		{"a transfer is drafted", nil, create},
		{"a transfer is cancelled", create, func(ctx context.Context, g *goods) error {
			_, err := g.svc.CancelStockTransfer(ctx, types.StockTransferActionRequest{TransferID: g.transfer})
			return err
		}},
	}
	for _, step := range steps {
		t.Run(step.name, func(t *testing.T) {
			g := &goods{invoiceStockFixture: newInvoiceStockFixture(t), transfer: uuid.NewString()}
			prefix := uuid.NewString()[:8]
			sale := types.AtomicStockUpdateRequest{MovementType: "sale", ReferenceType: "sale", ReferenceID: uuid.NewString()}
			for n := 1; n <= 3; n++ {
				id := fmt.Sprintf("%s-%d", prefix, n)
				g.products = append(g.products, id)
				g.exec(`INSERT INTO products (id, tenant_id, company_id, name) VALUES ($1::text, $2, $3, $1::text)`, id, g.tenantID, g.companyID)
				if _, err := g.svc.AtomicStockUpdate(g.ctx, types.AtomicStockUpdateRequest{
					MovementType: "goods_receipt", ReferenceType: "goods_receipt", ReferenceID: uuid.NewString(),
					Items: []types.StockUpdateItem{{ProductID: id, WarehouseID: g.warehouse, QuantityChange: 50, UnitCost: 4, UnitCostProvided: true}},
				}); err != nil {
					t.Fatal(err)
				}
				sale.Items = append(sale.Items, types.StockUpdateItem{ProductID: id, WarehouseID: g.warehouse, QuantityChange: -1})
			}
			g.order = g.invoiceStockFixture.order(2)
			g.order["items"] = lines(g.products, 2)
			g.delivery = map[string]any{
				"id": uuid.NewString(), "tenant_id": g.tenantID, "company_id": g.companyID, "delivery_number": "DN-1",
				"warehouse_id": g.warehouse, "items": lines(g.products[2:], 2),
			}
			if step.before != nil {
				if err := step.before(g.ctx, g); err != nil {
					t.Fatalf("before: %v", err)
				}
				// Holds and transfer lines are read by id: the last product's first.
				for _, table := range []string{"stock_reservations", "stock_transfer_items"} {
					g.exec(`UPDATE `+table+` SET id = (4 - right(product_id, 1)::int)::text || '-' || id WHERE tenant_id = $1`, g.tenantID)
				}
			}

			third, err := g.pool.Begin(g.ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = third.Rollback(context.WithoutCancel(g.ctx)) }()
			if _, err := third.Exec(g.ctx, `SELECT 1 FROM stock_levels WHERE product_id = $1 FOR UPDATE`, g.products[1]); err != nil {
				t.Fatal(err)
			}
			met := g.inTx(func(ctx context.Context) error { return step.meets(ctx, g) })
			g.waitForLockWaits(1)
			sold := g.inTx(func(ctx context.Context) error { _, err := g.svc.AtomicStockUpdate(ctx, sale); return err })
			g.waitForLockWaits(2)
			if err := third.Rollback(g.ctx); err != nil {
				t.Fatal(err)
			}
			for who, done := range map[string]<-chan error{step.name: met, "a sale at the till": sold} {
				err := <-done
				var pgErr *pgconn.PgError
				if errors.As(err, &pgErr) {
					t.Errorf("%s: %s", who, pgErr.Message)
				} else if err != nil {
					t.Errorf("%s: %v", who, err)
				}
			}
		})
	}
}
