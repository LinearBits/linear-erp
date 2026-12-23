//go:build integration

package service_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	inventoryservice "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/stockpost"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// cogsLedger is finance's journal port as inventory sees it: one entry per
// dedupe key (a repost under the same key is the same journal), each kept as
// its net debit to cost of goods sold.
type cogsLedger struct {
	plugincaps.FinancePostPort
	mu  sync.Mutex
	net map[string]float64
}

func (l *cogsLedger) PostJournalEntry(_ context.Context, req plugincaps.JournalEntryRequest) (plugincaps.JournalPostResult, error) {
	var net float64
	for _, line := range req.Lines {
		if line.AccountID == "cost_of_goods_sold" {
			net += line.Debit - line.Credit
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.net[req.DedupeKey] = net
	return plugincaps.JournalPostResult{Posted: true, EntryID: req.DedupeKey}, nil
}

func (l *cogsLedger) GetAccount(context.Context, string, string) (map[string]any, error) {
	return nil, nil
}

func (l *cogsLedger) entry(key string) (float64, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	v, ok := l.net[key]
	return v, ok
}

type invoiceStockFixture struct {
	t                   *testing.T
	ctx                 context.Context
	pool                *pgxpool.Pool
	svc                 inventoryservice.Service
	ledger              *cogsLedger
	tenantID, companyID string
	product, warehouse  string
}

func newInvoiceStockFixture(t *testing.T) *invoiceStockFixture {
	t.Helper()
	f := &invoiceStockFixture{
		t: t, tenantID: uuid.NewString(), companyID: uuid.NewString(),
		product: uuid.NewString(), warehouse: uuid.NewString(),
		ledger: &cogsLedger{net: map[string]float64{}},
	}
	ctx, cancel := context.WithTimeout(tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: f.tenantID, CompanyID: f.companyID, UserID: "invoice-stock-voids-test", Role: "tenant_admin",
	}), 60*time.Second)
	t.Cleanup(cancel)
	f.ctx = ctx
	// The platform's session defaults (REPEATABLE READ): at READ COMMITTED a
	// racing issue and void would pass on the lock alone and prove nothing.
	cfg, err := pgxpool.ParseConfig(testutil.RequireIntegrationDB(t))
	if err != nil {
		t.Fatal(err)
	}
	dbpkg.ApplyDefaultRuntimeParams(cfg.ConnConfig.RuntimeParams, 0)
	if f.pool, err = pgxpool.NewWithConfig(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(f.pool.Close)
	ensureConcurrentStockFixtures(ctx, t, f.pool, f.tenantID, f.companyID, f.product, f.warehouse)
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{"invoice_stock_documents", "stock_movements", "stock_transfer_items", "stock_transfers", "stock_adjustments", "stock_levels", "stock_reservations", "serial_numbers", "batches", "products", "warehouses", "companies"} {
			_, _ = f.pool.Exec(bg, `DELETE FROM `+table+` WHERE tenant_id = $1`, f.tenantID)
		}
		_, _ = f.pool.Exec(bg, `DELETE FROM tenants WHERE id = $1`, f.tenantID)
	})

	entityRepo := repository.NewPostgresEntityRepository(f.pool)
	registry := pluginkit.NewServiceRegistry()
	inventoryservice.RegisterInventoryTestCapabilities(registry, crud.NewCRUDPort(entityRepo))
	registry.Register(plugincaps.CapFinancePost, plugincaps.FinancePostPort(f.ledger))
	f.svc = inventoryservice.NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crud.NewCRUDPort(entityRepo), Registry: registry, DB: f.pool,
		EventBus: events.NewBus(), TxMgr: typedrepo.NewTxManager(f.pool),
	}))
	// 100 on hand at 4 each: an issue of 2 books 8 of cost of goods sold.
	if _, err := f.svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
		TenantID: f.tenantID, CompanyID: f.companyID, MovementType: "goods_receipt",
		ReferenceType: "goods_receipt", ReferenceID: uuid.NewString(),
		Items: []types.StockUpdateItem{{
			ProductID: f.product, WarehouseID: f.warehouse, QuantityChange: 100, UnitCost: 4, UnitCostProvided: true,
		}},
	}); err != nil {
		t.Fatalf("seed stock: %v", err)
	}
	return f
}

func (f *invoiceStockFixture) onHand() float64 {
	f.t.Helper()
	var q float64
	if err := f.pool.QueryRow(f.ctx, `SELECT COALESCE(SUM(quantity_on_hand), 0)::float8 FROM stock_levels
		WHERE tenant_id = $1 AND product_id = $2`, f.tenantID, f.product).Scan(&q); err != nil {
		f.t.Fatal(err)
	}
	return q
}

// document is a web sales invoice ("sales") or sales credit note of 2 units
// in status; a credit note's line is marked restock (goods returned).
func (f *invoiceStockFixture) document(kind, status string) map[string]any {
	line := map[string]any{"product_id": f.product, "quantity": 2, "unit_price": 20}
	if kind == "credit_note" {
		line["restock"] = true
	}
	id := uuid.NewString()
	return map[string]any{
		"id": id, "tenant_id": f.tenantID, "company_id": f.companyID, "invoice_type": kind, "status": status,
		"invoice_number": "DOC-" + id[:8], "warehouse_id": f.warehouse, "items": []any{line},
	}
}

// deliver applies a deferred invoice stock request the way inventory's outbox
// subscriber does.
func (f *invoiceStockFixture) deliver(op string, doc map[string]any) {
	f.t.Helper()
	ev := events.Event{
		Type: stockpost.EventInvoiceStockRequested, Version: 1, TenantID: f.tenantID, CompanyID: f.companyID,
		EntityID: doc["id"].(string), Payload: map[string]any{"op": op, "document": doc},
	}
	if err := stockpost.ApplyInvoiceStock(f.ctx, plugincaps.InvoiceStockPort(f.svc), ev); err != nil {
		f.t.Fatalf("deliver %s: %v", op, err)
	}
}

func (f *invoiceStockFixture) tombstones(kind, id string) int {
	f.t.Helper()
	var n int
	if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM invoice_stock_documents
		WHERE tenant_id = $1 AND company_id = $2 AND document_kind = $3 AND document_id = $4 AND state = 'voided'`,
		f.tenantID, f.companyID, kind, id).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func (f *invoiceStockFixture) movements(referenceType, id string) int {
	f.t.Helper()
	var n int
	if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM stock_movements
		WHERE tenant_id = $1 AND reference_type = $2 AND reference_id = $3`,
		f.tenantID, referenceType, id).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func (f *invoiceStockFixture) wantCOGS(key string, want float64) {
	f.t.Helper()
	got, ok := f.ledger.entry(key)
	if want == 0 && ok {
		f.t.Fatalf("journal %s booked %v, want none", key, got)
	}
	if want != 0 && (!ok || got != want) {
		f.t.Fatalf("journal %s = %v (posted %v), want net cost of goods sold %v", key, got, ok, want)
	}
}

// Finance can defer an invoice's stock to the outbox, which retries a failed
// delivery later, and can void the invoice directly while the issue still
// waits there. Inventory then sees the void first: it must leave a tombstone
// so the late issue ships nothing and books no cost of goods sold, and the
// same for a credit note's restock and its void.
func TestInvoiceStockVoidBeforeIssue(t *testing.T) {
	f := newInvoiceStockFixture(t)

	t.Run("an invoice voided before its issue ships nothing and books no cost of goods sold", func(t *testing.T) {
		f.t = t
		doc, before := f.document("sales", "sent"), f.onHand()
		id := doc["id"].(string)
		for range 2 {
			f.deliver(stockpost.OpRestockVoidedInvoice, doc)
		}
		if n := f.tombstones("invoice", id); n != 1 {
			t.Fatalf("tombstones = %d, want 1", n)
		}
		for range 2 {
			f.deliver(stockpost.OpIssueInvoice, doc)
		}
		if got := f.onHand(); got != before {
			t.Fatalf("on hand = %v, want %v: a cancelled invoice shipped goods", got, before)
		}
		if n := f.movements("invoice", id) + f.movements("invoice_void", id); n != 0 {
			t.Fatalf("stock movements = %d, want none", n)
		}
		f.wantCOGS("invoice-cogs:"+id, 0)
		f.wantCOGS("invoice-cogs-void:"+id, 0)
	})

	t.Run("an invoice issued then voided still comes back to stock, once per redelivery", func(t *testing.T) {
		f.t = t
		doc, before := f.document("sales", "sent"), f.onHand()
		id := doc["id"].(string)
		for range 2 {
			f.deliver(stockpost.OpIssueInvoice, doc)
		}
		if got := f.onHand(); got != before-2 {
			t.Fatalf("on hand after issue = %v, want %v", got, before-2)
		}
		f.wantCOGS("invoice-cogs:"+id, 8)
		for range 2 {
			if err := f.svc.RestockVoidedInvoice(f.ctx, doc); err != nil {
				t.Fatalf("void: %v", err)
			}
		}
		if got := f.onHand(); got != before {
			t.Fatalf("on hand after void = %v, want %v", got, before)
		}
		f.wantCOGS("invoice-cogs-void:"+id, -8)
		if n := f.tombstones("invoice", id); n != 0 {
			t.Fatalf("a void that reversed the issue left %d tombstones", n)
		}
		// A stale issue redelivered after the void finds the issue recorded.
		f.deliver(stockpost.OpIssueInvoice, doc)
		if got := f.onHand(); got != before {
			t.Fatalf("on hand after a stale redelivery = %v, want %v", got, before)
		}
	})

	t.Run("a cancelled draft leaves no tombstone, so finance can still issue it", func(t *testing.T) {
		f.t = t
		doc, before := f.document("sales", "draft"), f.onHand()
		id := doc["id"].(string)
		if err := f.svc.RestockVoidedInvoice(f.ctx, doc); err != nil {
			t.Fatalf("void draft: %v", err)
		}
		if n := f.tombstones("invoice", id); n != 0 {
			t.Fatalf("a draft's void left %d tombstones", n)
		}
		doc["status"] = "sent"
		if err := f.svc.IssueInvoiceStock(f.ctx, doc); err != nil {
			t.Fatalf("issue: %v", err)
		}
		if got := f.onHand(); got != before-2 {
			t.Fatalf("on hand after re-issue = %v, want %v", got, before-2)
		}
		f.wantCOGS("invoice-cogs:"+id, 8)
	})

	t.Run("a credit note voided before its restock puts nothing back", func(t *testing.T) {
		f.t = t
		doc, before := f.document("credit_note", "sent"), f.onHand()
		id := doc["id"].(string)
		for range 2 {
			f.deliver(stockpost.OpUnstockVoidedCreditNote, doc)
		}
		if n := f.tombstones("credit_note", id); n != 1 {
			t.Fatalf("tombstones = %d, want 1", n)
		}
		for range 2 {
			f.deliver(stockpost.OpRestockCreditNote, doc)
		}
		if got := f.onHand(); got != before {
			t.Fatalf("on hand = %v, want %v: a voided credit note restocked goods", got, before)
		}
		if n := f.movements("credit_note", id) + f.movements("credit_note_void", id); n != 0 {
			t.Fatalf("stock movements = %d, want none", n)
		}
		f.wantCOGS("credit-note-cogs:"+id, 0)
		f.wantCOGS("credit-note-cogs-void:"+id, 0)
	})

	t.Run("a credit note restocked then voided still goes back out, once per redelivery", func(t *testing.T) {
		f.t = t
		doc, before := f.document("credit_note", "sent"), f.onHand()
		id := doc["id"].(string)
		for range 2 {
			f.deliver(stockpost.OpRestockCreditNote, doc)
		}
		if got := f.onHand(); got != before+2 {
			t.Fatalf("on hand after restock = %v, want %v", got, before+2)
		}
		f.wantCOGS("credit-note-cogs:"+id, -8)
		for range 2 {
			f.deliver(stockpost.OpUnstockVoidedCreditNote, doc)
		}
		if got := f.onHand(); got != before {
			t.Fatalf("on hand after void = %v, want %v", got, before)
		}
		f.wantCOGS("credit-note-cogs-void:"+id, 8)
		if n := f.tombstones("credit_note", id); n != 0 {
			t.Fatalf("a void that reversed the restock left %d tombstones", n)
		}
	})

	// Without the per-document lock the void can read no issue while the
	// issue, not yet seeing the tombstone, ships: the goods of a cancelled
	// invoice stay out.
	t.Run("an issue racing its void never leaves a cancelled invoice's goods out", func(t *testing.T) {
		f.t = t
		before := f.onHand()
		for range 8 {
			doc := f.document("sales", "sent")
			id := doc["id"].(string)
			var wg sync.WaitGroup
			errs := make([]error, 2)
			wg.Add(2)
			go func() { defer wg.Done(); errs[0] = f.svc.IssueInvoiceStock(f.ctx, doc) }()
			go func() { defer wg.Done(); errs[1] = f.svc.RestockVoidedInvoice(f.ctx, doc) }()
			wg.Wait()
			for _, err := range errs {
				if err != nil {
					t.Fatalf("race: %v", err)
				}
			}
			if got := f.onHand(); got != before {
				t.Fatalf("on hand after a raced void = %v, want %v", got, before)
			}
			issued, _ := f.ledger.entry("invoice-cogs:" + id)
			reversed, _ := f.ledger.entry("invoice-cogs-void:" + id)
			if issued+reversed != 0 {
				t.Fatalf("net cost of goods sold of a cancelled invoice = %v, want 0", issued+reversed)
			}
		}
	})
}
