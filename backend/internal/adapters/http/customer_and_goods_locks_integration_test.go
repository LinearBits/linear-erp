//go:build integration

package http_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	inventorymodule "github.com/LinearBits/linear-erp/internal/modules/inventory"
	inventorytypes "github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	salestypes "github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type lockStep func(context.Context) error

// meet runs first until it waits for a row that somebody else holds, then
// second until it waits too, and lets go: neither may wait for the other in a
// circle.
func (f *tradeFixture) meet(held string, id any, first, second lockStep) {
	f.t.Helper()
	pool := f.db.(*pgxpool.Pool)
	hold, err := pool.Begin(f.ctx)
	f.must("hold", err)
	defer func() { _ = hold.Rollback(context.WithoutCancel(f.ctx)) }()
	_, err = hold.Exec(f.ctx, held, id)
	f.must("hold", err)
	one := runInTx(f.scope, pool, first)
	waitForLockWaits(f.ctx, f.t, pool, one)
	two := runInTx(f.scope, pool, second)
	waitForLockWaits(f.ctx, f.t, pool, one, two)
	f.must("let go", hold.Rollback(f.ctx))
	for name, err := range map[string]error{"first": <-one, "second": <-two} {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "40P01" {
			f.t.Errorf("the %s waited in a circle: %v", name, pgErr.Detail)
		} else if err != nil {
			f.t.Errorf("the %s = %v", name, err)
		}
	}
}

const holdStock = `SELECT 1 FROM stock_levels WHERE product_id = $1 FOR UPDATE`

// inOrder names two new products in the order their stock is locked.
func (f *tradeFixture) inOrder(quantity float64) (first, last string) {
	f.t.Helper()
	first, last = f.product("first "+uuid.NewString()[:8], 2, quantity, m{"price": 25}), f.product("last "+uuid.NewString()[:8], 2, quantity, m{"price": 25})
	if first > last {
		first, last = last, first
	}
	return first, last
}

// atAnotherTill is the fixture at a second register, with a session of its own.
func (f *depositFixture) atAnotherTill() *depositFixture {
	f.t.Helper()
	g := *f
	g.register, g.session, g.cashier = uuid.NewString(), uuid.NewString(), uuid.NewString()
	f.exec(`INSERT INTO registers (id, tenant_id, company_id, warehouse_id, name, status) VALUES ($1, $2, $3, $4, 'Till 2', 'open')`, g.register, f.tenantID, f.companyID, f.warehouse)
	f.exec(`INSERT INTO employees (id, tenant_id, company_id, full_name, employment_status, hire_date) VALUES ($1, $2, $3, 'Cashier 2', 'active', '2025-01-01')`, g.cashier, f.tenantID, f.companyID)
	f.exec(`INSERT INTO cashier_sessions (id, tenant_id, company_id, register_id, cashier_id, status, opening_balance) VALUES ($1, $2, $3, $4, $5, 'open', 100)`,
		g.session, f.tenantID, f.companyID, g.register, g.cashier)
	return &g
}

func (f *depositFixture) sells(customer string, products ...string) lockStep {
	f.deps.Registry.Register(plugincaps.CapInventoryStock, inventorymodule.NewStockPort(f.inventory))
	return func(ctx context.Context) error {
		unit := decimal.NewFromInt(25)
		total := unit.Mul(decimal.NewFromInt(int64(len(products))))
		req := salestypes.ProcessSaleRequest{
			SessionID: f.session, RegisterID: f.register, WarehouseID: f.warehouse, CustomerID: customer,
			TenantID: f.tenantID, CompanyID: f.companyID, IdempotencyKey: uuid.NewString(),
			PaymentMethod: "cash", Subtotal: total, Total: total, AmountReceived: total,
		}
		for _, id := range products {
			req.Items = append(req.Items, salestypes.ProcessSaleItem{ProductID: id, Quantity: 1, UnitPrice: unit, LineTotal: unit})
		}
		_, err := f.sales.ProcessSaleTransaction(ctx, req)
		return err
	}
}

// Goods arrive at a new cost while the till sells one of them.
func TestGoodsReceivedWhileTheTillSellsThem(t *testing.T) {
	f := newDepositFixture(t, "ReceiveAndSell")
	first, last := f.inOrder(10)
	f.meet(holdStock, last, func(ctx context.Context) error {
		_, err := f.inventory.AtomicStockUpdate(ctx, inventorytypes.AtomicStockUpdateRequest{
			MovementType: "goods_receipt", ReferenceID: uuid.NewString(),
			Items: []inventorytypes.StockUpdateItem{
				{ProductID: first, WarehouseID: f.warehouse, QuantityChange: 10, UnitCost: 3},
				{ProductID: last, WarehouseID: f.warehouse, QuantityChange: 10, UnitCost: 3},
			},
		})
		return err
	}, f.sells("", first))
}

func (f *tradeFixture) invoices(order string) lockStep {
	return func(ctx context.Context) error {
		_, err := f.sales.InvoiceSalesOrder(ctx, salesservice.InvoiceSalesOrderRequest{SalesOrderID: order})
		return err
	}
}

// Two people record what one customer owes and pays.
func TestInvoiceWhileTheCustomerPays(t *testing.T) {
	f := newDepositFixture(t, "InvoiceAndPay")
	first, last := f.inOrder(50)
	lines := []any{orderLine(first, 1, 10), orderLine(last, 1, 10)}
	place := m{"warehouse_id": f.warehouse}
	for name, pay := range map[string]func() lockStep{
		"deposit": func() lockStep {
			other := f.order(true, place, orderLine(first, 1, 10))
			return func(ctx context.Context) error {
				_, err := f.sales.(*salesservice.DefaultService).TakeOrderDeposit(ctx, salestypes.TakeOrderDepositRequest{
					SalesOrderID: other, Amount: 5, PaymentMethod: "bank_transfer", IdempotencyKey: uuid.NewString(),
				})
				return err
			}
		},
		"payment": func() lockStep {
			other := f.order(true, place, orderLine(first, 1, 10))
			invoice := f.run("invoice", "invoiceSalesOrder", m{"sales_order_id": other})["invoice_id"]
			return func(ctx context.Context) error {
				_, err := f.finance.Payments().Create(ctx, m{
					"payment_type": "receipt", "customer_id": f.customer, "reference_type": "invoice", "reference_id": conv.AsString(invoice),
					"status": "completed", "amount": 5.0, "payment_method": "bank_transfer", "direction": "in", "payment_account_id": f.bank,
				})
				return err
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			f.t = t
			f.meet(holdStock, last, f.invoices(f.order(true, place, lines...)), pay())
		})
	}
}

// Goods are set aside for a customer, or a layaway of theirs is cancelled,
// while a till sells the same goods, also to that customer.
func TestLayawayWhileTheTillSells(t *testing.T) {
	f := newLayawayFixture(t, "LayawayAndSell")
	first, last := f.inOrder(50)
	ask := func() salestypes.CreateLayawayRequest {
		return salestypes.CreateLayawayRequest{
			RegisterID: f.register, SessionID: f.session, CustomerID: f.customer, Total: 50, Amount: 20, PaymentMethod: "cash",
			IdempotencyKey: uuid.NewString(),
			Lines:          []salestypes.LayawayLine{{ProductID: first, Quantity: 1}, {ProductID: last, Quantity: 1}},
		}
	}
	for name, meets := range map[string]func() lockStep{
		"set aside beside a sale": func() lockStep { return f.atAnotherTill().sells(f.customer, first) },
		"set aside beside an order": func() lockStep {
			order := f.order(false, m{"warehouse_id": f.warehouse}, orderLine(first, 1, 10))
			return func(ctx context.Context) error {
				_, err := f.sales.SalesOrders().Update(ctx, order, m{"status": "confirmed"})
				return err
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			f.t = t
			f.meet(holdStock, last, func(ctx context.Context) error {
				_, err := f.sales.(*salesservice.DefaultService).CreateLayaway(ctx, ask())
				return err
			}, meets())
		})
	}
	t.Run("cancelled", func(t *testing.T) {
		f.t = t
		made, err := f.sales.(*salesservice.DefaultService).CreateLayaway(f.scope, ask())
		f.must("set aside", err)
		other := f.create("Customer", m{"full_name": "Somebody else"})
		f.meet(holdStock, last, f.invoices(f.order(true, m{"warehouse_id": f.warehouse, "customer_id": other}, orderLine(first, 1, 10), orderLine(last, 1, 10))), func(ctx context.Context) error {
			_, err := f.sales.(*salesservice.DefaultService).CancelLayaway(ctx, salestypes.CancelLayawayRequest{
				RegisterID: f.register, SessionID: f.session, SalesOrderID: made.Order.SalesOrderID, PaymentMethod: "cash", Reason: "changed her mind", IdempotencyKey: uuid.NewString(),
			})
			return err
		})
	})
}

// The credit note of a return request is voided, which brings back what was
// scrapped, while the office sells the same goods to somebody else.
func TestReturnTakenBackWhileTheGoodsAreSold(t *testing.T) {
	f := newRmaFixture(t, "ReturnAndSell")
	first, last := f.inOrder(50)
	invoice := f.invoiceOf(false, orderLine(first, 2, 10), orderLine(last, 2, 10))
	id, items := f.approved(m{"invoice_id": invoice}, m{"line": 0, "quantity": 2}, m{"line": 1, "quantity": 2})
	clerk := f.as(f.clerk)
	clerk.run("receive", "receiveRmaRequest", m{"id": id, "lines": []any{
		arrived(items[0], rmaPart(2, "damaged", "scrap", nil)), arrived(items[1], rmaPart(2, "damaged", "scrap", nil)),
	}})
	note := clerk.run("credit it", "settleRmaRequest", m{"id": id, "outcome": "credit_note"})["request"].(map[string]any)["credit_note_id"]
	// The one that is brought back second is sold, with goods locked after it.
	second := f.text(`SELECT product_id::text FROM stock_adjustments WHERE tenant_id = $1 ORDER BY id DESC LIMIT 1`, f.tenantID)
	after := ""
	for after <= second {
		after = f.product("after "+uuid.NewString()[:8], 2, 5, nil)
	}
	other := f.create("Customer", m{"full_name": "Somebody else"})
	order := f.order(true, m{"warehouse_id": f.warehouse, "customer_id": other}, orderLine(second, 1, 10), orderLine(after, 1, 10))
	f.meet(holdStock, after, f.invoices(order), func(ctx context.Context) error {
		_, err := f.finance.Invoices().Update(ctx, conv.AsString(note), m{"status": "voided"})
		return err
	})
}
