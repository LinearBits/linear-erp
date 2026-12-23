//go:build integration

package http_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	inventoryservice "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	inventorytypes "github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// openWorkshop is a parts shop that also makes things ahead.
func openWorkshop(t *testing.T) *partsShop {
	t.Helper()
	s := openPartsShop(t)
	inventoryservice.RegisterFunctions(s.functions, s.inventory)
	return s
}

func (s *partsShop) call(ctx context.Context, name string, req, out any) error {
	s.t.Helper()
	body, err := json.Marshal(req)
	s.must("encode "+name, err)
	got, err := s.functions.Dispatch(ctx, name, body)
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(got)
	s.must("encode the answer of "+name, err)
	s.must("decode "+name, json.Unmarshal(encoded, out))
	return nil
}

func (s *partsShop) make(product string, quantity float64) (inventorytypes.MadeItems, error) {
	var made inventorytypes.MadeItems
	return made, s.call(s.ctx, "makeItems", inventorytypes.MakeItemsRequest{ID: uuid.NewString(), ProductID: product, WarehouseID: s.shelf, Quantity: quantity}, &made)
}

func (s *partsShop) undo(id string) (inventorytypes.MadeItems, error) {
	var undone inventorytypes.MadeItems
	return undone, s.call(s.ctx, "undoMadeItems", inventorytypes.UndoMadeItemsRequest{ID: id, WarehouseID: s.shelf, Reason: "wrong product"}, &undone)
}

// holds fails unless the shop has this many of the product at this average
// cost, and the inventory account is worth what all the stock is.
func (s *partsShop) holds(step, product string, onHand, cost float64) {
	s.t.Helper()
	var gotOnHand, gotCost, value float64
	s.must(step, s.db.QueryRow(s.ctx, `SELECT
		COALESCE((SELECT quantity_on_hand FROM stock_levels WHERE product_id = $1 AND warehouse_id = $2), 0)::float8,
		COALESCE((SELECT cost_price FROM products WHERE id = $1), 0)::float8,
		(SELECT SUM(l.quantity_on_hand * p.cost_price) FROM stock_levels l JOIN products p ON p.id = l.product_id WHERE l.company_id = $3)::float8`,
		product, s.shelf, s.companyID).Scan(&gotOnHand, &gotCost, &value))
	if gotOnHand != onHand || gotCost != cost {
		s.t.Fatalf("%s: %v on hand at %v, want %v at %v", step, gotOnHand, gotCost, onHand, cost)
	}
	if booked := s.ledger(step, "1200"); math.Abs(booked-value) > 0.02 {
		s.t.Fatalf("%s: the inventory account holds %v and the stock is worth %v", step, booked, value)
	}
}

// book enters goods the test received, which came without a document of their
// own, so the inventory account is worth what the stock is.
func (s *partsShop) book(value float64) {
	s.t.Helper()
	posted, err := pluginkit.FinancePostFromRegistry(s.deps.Registry).PostJournalEntry(s.ctx, plugincaps.JournalEntryRequest{
		CompanyID: s.companyID, Description: "Goods received", DedupeKey: uuid.NewString(),
		Lines: []plugincaps.JournalLine{{AccountID: plugincaps.InventoryAccount, Debit: value}, {AccountID: plugincaps.OpeningBalanceEquityAccount, Credit: value}},
	})
	if err != nil || !posted.Posted {
		s.t.Fatalf("book goods received = %+v, %v", posted, err)
	}
}

// Making gift sets takes their parts from stock and puts the sets there at
// what the parts cost, once however often it is sent. Undoing gives it all
// back at the cost it had.
func TestMakeItemsAndUndoIntegration(t *testing.T) {
	s := openWorkshop(t)
	s.book(46)
	set := s.product("Gift set", 5, false)
	s.must("what a set is made of", s.madeOf(set, part(s.tea, 2), part(s.mug, 1), part(s.honey, 1.5)))

	var can inventorytypes.ListMakeableItemsResponse
	s.must("what can be made", s.call(s.ctx, "listMakeableItems", inventorytypes.ListMakeableItemsRequest{WarehouseID: s.shelf}, &can))
	if len(can.Items) != 1 || can.Items[0].ProductID != set || can.Items[0].CanMake != 5 || can.Items[0].LimitedBy != "Tea" || can.Items[0].OnHand != 0 {
		t.Fatalf("what can be made = %+v, want 5 sets limited by tea", can.Items)
	}
	preview := inventorytypes.PreviewMakeItemsRequest{ProductID: set, WarehouseID: s.shelf, Quantity: 6}
	var plan inventorytypes.PreviewMakeItemsResponse
	s.must("preview", s.call(s.ctx, "previewMakeItems", preview, &plan))
	if len(plan.Parts) != 3 || plan.Parts[0].Quantity != 12 || plan.Parts[0].Short != 2 || plan.Parts[1].Short != 0 || *plan.UnitCost != 8.5 || *plan.TotalCost != 51 {
		t.Fatalf("preview of six = %+v", plan)
	}

	req := inventorytypes.MakeItemsRequest{ID: uuid.NewString(), ProductID: set, WarehouseID: s.shelf, Quantity: 2, Notes: "for the weekend"}
	var made, again inventorytypes.MadeItems
	s.must("make two", s.call(s.ctx, "makeItems", req, &made))
	s.must("the same again", s.call(s.ctx, "makeItems", req, &again))
	if made.Number != "MAKE-000001" || again.Number != made.Number || *made.TotalCost != 17 || *again.UnitCost != 8.5 || again.Notes != "for the weekend" ||
		len(again.Parts) != 3 || *again.Parts[1].UnitCost != 3 || len(again.Parts[2].Batches) != 1 || again.Parts[2].Batches[0].BatchNumber != "H1" {
		t.Fatalf("made %+v, then %+v", made, again)
	}
	s.stock("two sets made", 6, 4, 5, 0, 5)
	s.holds("two sets made", set, 2, 8.5)
	if net := saleJournalNet(s.ctx, t, s.db, s.tenantID, s.companyID, "stock-assembly:"+made.ID); net["1200"] != 0 {
		t.Fatalf("the journal nets to %v on inventory, want 0", net)
	}

	// A set made out of stock that came in dearer goes back at that cost.
	extra := inventorytypes.StockUpdateItem{ProductID: s.mug, QuantityChange: 4, UnitCost: 5}
	s.receive(extra)
	s.book(20)
	second, err := s.make(set, 1)
	s.must("make one more", err)
	if *second.UnitCost != 9.5 {
		t.Fatalf("one more costs %v, want 2×2 + 4 + 1.5×1", *second.UnitCost)
	}
	s.holds("three sets", set, 3, 8.8333)

	stranger := tenant.WithScope(context.Background(), tenant.Scope{TenantID: uuid.NewString(), CompanyID: "another-shop", UserID: "x", Role: "tenant_admin", BaseRoleType: "tenant_admin"})
	var theirs, ours inventorytypes.ListMadeItemsResponse
	s.must("another tenant's list", s.call(stranger, "listMadeItems", inventorytypes.ListMadeItemsRequest{}, &theirs))
	s.must("our list", s.call(s.ctx, "listMadeItems", inventorytypes.ListMadeItemsRequest{WarehouseID: s.shelf, Limit: 1}, &ours))
	if theirs.Total != 0 || len(theirs.Items) != 0 || ours.Total != 2 || len(ours.Items) != 1 || ours.Items[0].ID != second.ID || ours.Items[0].WarehouseName != "Shop" {
		t.Fatalf("lists: theirs %+v, ours %+v", theirs, ours)
	}
	undo := inventorytypes.UndoMadeItemsRequest{ID: made.ID, WarehouseID: s.shelf, Reason: "wrong product"}
	s.refused("another tenant undoing it", s.call(stranger, "undoMadeItems", undo, nil), "not found")
	s.refused("undoing it in another warehouse", s.call(s.ctx, "undoMadeItems", inventorytypes.UndoMadeItemsRequest{ID: made.ID, WarehouseID: uuid.NewString(), Reason: "x"}, nil), "not found")
	s.refused("undoing without a reason", s.call(s.ctx, "undoMadeItems", inventorytypes.UndoMadeItemsRequest{ID: made.ID, WarehouseID: s.shelf}, nil), "why")

	for range 2 {
		undone, err := s.undo(second.ID)
		s.must("undo the last", err)
		if undone.Status != "undone" || undone.UndoReason != "wrong product" || undone.UndoneAt == nil {
			t.Fatalf("undone = %+v", undone)
		}
	}
	s.holds("the last undone", set, 2, 8.5)
	s.stock("the last undone", 6, 8, 5, 0, 5)
	_, err = s.undo(made.ID)
	s.must("undo the first", err)
	s.holds("both undone", set, 0, 5)
	s.stock("both undone", 10, 10, 8, 3, 5)
	s.holds("mugs", s.mug, 10, 3.8)
	if diff := s.ledger("adjustments", "5200"); math.Abs(diff) > 0.02 {
		t.Fatalf("undoing left %v in inventory adjustments", diff)
	}
	var audits, movements int
	s.must("records", s.db.QueryRow(s.ctx, `SELECT (SELECT COUNT(*) FROM audit_logs WHERE tenant_id = $1::uuid AND entity_type = 'StockAssembly'),
		(SELECT COUNT(*) FROM stock_movements WHERE reference_type IN ('stock_assembly', 'stock_assembly_undo') AND company_id = $2)`, s.tenantID, s.companyID).Scan(&audits, &movements))
	if audits != 4 || movements != 16 {
		t.Fatalf("%d audit rows and %d movements, want 4 and 16", audits, movements)
	}
}

// Sets that were sold cannot be undone; when units have left at a blended
// cost, what is undone leaves at that cost and the difference is an
// adjustment, so the books keep agreeing with the stock.
func TestUndoMadeItemsAfterSalesIntegration(t *testing.T) {
	s := openWorkshop(t)
	s.book(46)
	set := s.product("Gift set", 0, false)
	_, err := s.catalog.Update(s.ctx, set, map[string]any{"price": 20})
	s.must("price", err)
	s.must("what a set is made of", s.madeOf(set, part(s.tea, 2), part(s.mug, 1), part(s.honey, 1.5)))
	s.receive(inventorytypes.StockUpdateItem{ProductID: set, QuantityChange: 4, UnitCost: 2})
	s.book(8)
	branch := uuid.NewString()
	_, err = s.db.Exec(s.ctx, `WITH center AS (INSERT INTO cost_centers (id, tenant_id, company_id, code, name, kind, status) VALUES ($1, $2, $3, 'BR', 'Branch', 'branch', 'active') RETURNING id)
		INSERT INTO cost_center_defaults (tenant_id, company_id, source_type, source_id, cost_center_id) SELECT $2, $3, 'warehouse', $4, id FROM center`,
		branch, s.tenantID, s.companyID, s.shelf)
	s.must("the shop's own cost center", err)
	made, err := s.make(set, 2)
	s.must("make two", err)
	s.holds("four bought, two made", set, 6, 4.1667)

	_, err = s.sales.ProcessSaleTransaction(s.ctx, s.ring(set, 3))
	s.must("sell three", err)
	s.holds("three sold", set, 3, 4.1667)
	_, err = s.undo(made.ID)
	s.must("undo", err)
	s.holds("undone", set, 1, 4.1667)
	s.stock("undone", 10, 6, 8, 3, 5)
	if gain := s.ledger("adjustments", "5200"); gain != -8.67 {
		t.Fatalf("inventory adjustments = %v, want the 17 the parts cost less 2 × 4.1667", gain)
	}
	var center string
	s.must("cost center of the adjustment", s.db.QueryRow(s.ctx, `SELECT COALESCE(l.cost_center_id, '') FROM transaction_ledgers l
		JOIN chart_of_accounts a ON a.id = l.account_id WHERE l.company_id = $1 AND a.account_code = '5200'`, s.companyID).Scan(&center))
	if center != branch {
		t.Fatalf("the adjustment is booked to cost center %q, want the warehouse's", center)
	}

	made, err = s.make(set, 1)
	s.must("make another", err)
	_, err = s.sales.ProcessSaleTransaction(s.ctx, s.ring(set, 2))
	s.must("sell the rest", err)
	_, err = s.undo(made.ID)
	s.refused("undoing what was sold", err, "Only 0 of the 1")
	s.stock("nothing moved", 8, 5, 6.5, 1.5, 5)
}

// costBlind is a role that hides what products cost and may not adjust stock.
type costBlind struct{ plugincaps.AuthorizationPort }

func (costBlind) StripReadRestrictedFields(_ context.Context, _ string, row map[string]any) map[string]any {
	delete(row, "cost_price")
	return row
}

func (costBlind) CheckPermissionWithLimits(context.Context, string, string) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{}, nil
}

type blindRegistry struct{ pluginkit.ServiceRegistry }

func (r blindRegistry) Get(ctx context.Context, capability string) (any, error) {
	if capability == plugincaps.CapAuthorization {
		return costBlind{pluginkit.AuthorizationFromRegistry(r.ServiceRegistry)}, nil
	}
	return r.ServiceRegistry.Get(ctx, capability)
}

// One set too many, two people at once, and what cannot be made at all.
func TestMakeItemsRefusalsIntegration(t *testing.T) {
	s := openWorkshop(t)
	set := s.product("Gift set", 0, false)
	_, err := s.make(set, 1)
	s.refused("a set of nothing", err, "no parts yet")
	s.must("what a set is made of", s.madeOf(set, part(s.tea, 2), part(s.mug, 1)))
	_, err = s.make(set, 6)
	s.refused("too many", err, "Tea: 12 needed, 10 there")
	_, err = s.make(set, 0)
	s.refused("none", err, "how many")
	box := s.bundle("Gift box", 20)
	s.must("what a box is made of", s.madeOf(box, part(s.tea, 1)))
	_, err = s.make(box, 1)
	s.refused("a bundle", err, "is a bundle")
	_, err = s.db.Exec(s.ctx, `UPDATE products SET allow_negative_stock = true WHERE id = $1`, s.tea)
	s.must("let tea go below zero", err)
	_, err = s.make(set, 6)
	s.refused("too many of a part that may be sold below zero", err, "Tea: 12 needed, 10 there")

	var wg sync.WaitGroup
	results := make([]error, 2)
	for i := range results {
		wg.Go(func() { _, results[i] = s.make(set, 3) })
	}
	wg.Wait()
	if (results[0] == nil) == (results[1] == nil) {
		t.Fatalf("parts for five, two people making three each: %v / %v", results[0], results[1])
	}
	s.stock("one of them made three", 4, 3, 8, 3, 5)

	req := inventorytypes.MakeItemsRequest{ID: uuid.NewString(), ProductID: set, WarehouseID: s.shelf, Quantity: 1}
	for i := range results {
		wg.Go(func() {
			var made inventorytypes.MadeItems
			results[i] = s.call(s.ctx, "makeItems", req, &made)
		})
	}
	wg.Wait()
	if results[0] != nil || results[1] != nil {
		t.Fatalf("the same request twice at once: %v / %v", results[0], results[1])
	}
	s.stock("made once", 2, 2, 8, 3, 5)

	deps := s.deps
	deps.Registry = blindRegistry{s.deps.Registry}
	blind := inventoryservice.NewService(deps)
	_, err = blind.MakeItems(s.ctx, inventorytypes.MakeItemsRequest{ProductID: set, WarehouseID: s.shelf, Quantity: 1})
	s.refused("a role that may not change stock", err, "does not let you change stock")
	hidden, err := blind.PreviewMakeItems(s.ctx, inventorytypes.PreviewMakeItemsRequest{ProductID: set, WarehouseID: s.shelf, Quantity: 1})
	s.must("a preview without costs", err)
	list, err := blind.ListMadeItems(s.ctx, inventorytypes.ListMadeItemsRequest{})
	s.must("a list without costs", err)
	if hidden.UnitCost != nil || hidden.TotalCost != nil || hidden.Parts[0].UnitCost != nil || list.Items[0].TotalCost != nil || list.Items[0].Parts[0].UnitCost != nil {
		t.Fatalf("a role that hides costs sees them: %+v, %+v", hidden, list.Items[0])
	}

	// Tea kept as raw material has an inventory account of its own, so making
	// a set out of it moves value in the books.
	_, err = s.db.Exec(s.ctx, `UPDATE products SET inventory_account = 'raw_materials_inventory' WHERE id = $1`, s.tea)
	s.must("tea is a raw material", err)
	last, err := s.make(set, 1)
	s.must("make one from raw material", err)
	if net := saleJournalNet(s.ctx, t, s.db, s.tenantID, s.companyID, "stock-assembly:"+last.ID); net["1210"] != -4 || net["1200"]+net["1220"] != 4 {
		t.Fatalf("the journal of a set made from raw material nets to %v", net)
	}
	s.receive(inventorytypes.StockUpdateItem{ProductID: s.tea, QuantityChange: 2, UnitCost: 2})
	_, err = s.db.Exec(s.ctx, `INSERT INTO fiscal_periods (id, tenant_id, company_id, name, start_date, end_date, status)
		VALUES ($1, $2::uuid, $3, 'Locked', CURRENT_DATE - 1, CURRENT_DATE + 1, 'locked')`, uuid.NewString(), s.tenantID, s.companyID)
	s.must("lock the period", err)
	_, err = s.make(set, 1)
	s.refused("making in a locked period", err, "period")
	_, err = s.undo(last.ID)
	s.refused("undoing in a locked period", err, "period")
	s.stock("nothing moved", 2, 1, 8, 3, 5)
}

// A computer is built from disks with serial numbers and has one itself; jam
// is made in batches.
func TestMakeTrackedItemsIntegration(t *testing.T) {
	s := openWorkshop(t)
	tracked := func(name, field string) string {
		t.Helper()
		row, err := s.catalog.Create(s.ctx, map[string]any{"name": name, "product_type": "standard", "price": 100, "cost_price": 30, "track_inventory": true, field: true})
		s.must(name, err)
		return conv.AsString(row["id"])
	}
	disk, computer := tracked("Disk", "track_serial_numbers"), tracked("Computer", "track_serial_numbers")
	_, err := s.inventory.AdjustStock(s.ctx, inventorytypes.AdjustStockRequest{ProductID: disk, WarehouseID: s.shelf, AdjustmentType: "found", Quantity: 3,
		Reason: "count", SerialNumbers: []string{"D1", "D2", "D3"}})
	s.must("disks", err)
	s.must("a computer", s.madeOf(computer, part(disk, 2)))
	status := func(want string) {
		t.Helper()
		var got string
		s.must("serials", s.db.QueryRow(s.ctx, `SELECT string_agg(serial || ' ' || status, ', ' ORDER BY serial) FROM serial_numbers WHERE company_id = $1`, s.companyID).Scan(&got))
		if got != want {
			t.Fatalf("serial numbers are %q, want %q", got, want)
		}
	}
	build := func(serials ...string) (inventorytypes.MadeItems, error) {
		var made inventorytypes.MadeItems
		return made, s.call(s.ctx, "makeItems", inventorytypes.MakeItemsRequest{ID: uuid.NewString(), ProductID: computer, WarehouseID: s.shelf, Quantity: 1,
			SerialNumbers: []string{"PC1"}, Parts: []inventorytypes.MakeItemsPart{{ProductID: disk, SerialNumbers: serials}}}, &made)
	}
	_, err = build("D1")
	s.refused("one disk of two", err, "Disk is serial-tracked: enter 2")
	_, err = build("D1", "D9")
	s.refused("a disk nobody has", err, "D9")
	status("D1 available, D2 available, D3 available")
	for range 2 {
		made, err := build("D1", "D3")
		s.must("build", err)
		status("D1 retired, D2 available, D3 retired, PC1 available")
		_, err = s.inventory.AdjustStock(s.ctx, inventorytypes.AdjustStockRequest{ProductID: disk, WarehouseID: s.shelf, AdjustmentType: "found", Quantity: 1, Reason: "x", SerialNumbers: []string{"D1"}})
		s.refused("finding a disk that is in a computer", err, "D1")
		_, err = s.undo(made.ID)
		s.must("take it apart", err)
		status("D1 available, D2 available, D3 available, PC1 written_off")
	}

	jam := tracked("Jam", "track_batches")
	s.must("jam", s.madeOf(jam, part(s.honey, 1), part(s.tea, 0.5)))
	expiry := time.Now().AddDate(0, 6, 0).Format(time.DateOnly)
	cook := inventorytypes.MakeItemsRequest{ID: uuid.NewString(), ProductID: jam, WarehouseID: s.shelf, Quantity: 4, ExpiryDate: expiry}
	s.refused("jam with no batch", s.call(s.ctx, "makeItems", cook, nil), "batch")
	cook.BatchNumber = "J1"
	var made inventorytypes.MadeItems
	s.must("cook", s.call(s.ctx, "makeItems", cook, &made))
	if got := fmt.Sprint(made.Parts[0].Batches); !strings.Contains(got, "H1 3") || !strings.Contains(got, "H2 1") {
		t.Fatalf("the honey came from %v, want all of H1 and one of H2", got)
	}
	s.stock("jam cooked", 8, 6, 4, 0, 4)
	batch := func(want float64, expires string) {
		t.Helper()
		var units float64
		var day string
		s.must("batch", s.db.QueryRow(s.ctx, `SELECT quantity::float8, expiry_date::text FROM batches WHERE product_id = $1 AND batch_number = 'J1'`, jam).Scan(&units, &day))
		if units != want || !strings.HasPrefix(day, expires) {
			t.Fatalf("batch J1 holds %v and expires %s, want %v and %s", units, day, want, expires)
		}
	}
	batch(4, expiry)
	_, err = s.undo(made.ID)
	s.must("undo the jam", err)
	batch(0, expiry)
	s.stock("jam undone", 10, 6, 8, 3, 5)
}

// A sale locks its serial numbers and then its stock. Making or undoing an item
// whose part is being sold waits for the serial number and leaves the stock to
// the sale, or the two would each wait for the other.
func TestMakingItemsLocksSerialsBeforeStockIntegration(t *testing.T) {
	s := openWorkshop(t)
	row, err := s.catalog.Create(s.ctx, map[string]any{"name": "Disk", "product_type": "standard", "price": 100, "cost_price": 30, "track_inventory": true, "track_serial_numbers": true})
	s.must("disk", err)
	disk, box := conv.AsString(row["id"]), s.product("Box", 5, false)
	_, err = s.inventory.AdjustStock(s.ctx, inventorytypes.AdjustStockRequest{ProductID: disk, WarehouseID: s.shelf, AdjustmentType: "found", Quantity: 1, Reason: "count", SerialNumbers: []string{"D1"}})
	s.must("a disk", err)
	s.must("a box of a disk", s.madeOf(box, part(disk, 1)))
	whileSold := func(step string, run func() error) {
		t.Helper()
		sale, err := s.db.Begin(s.ctx)
		s.must(step, err)
		defer func() { _ = sale.Rollback(s.ctx) }()
		_, err = sale.Exec(s.ctx, `SELECT 1 FROM serial_numbers WHERE company_id = $1 AND serial = 'D1' FOR UPDATE`, s.companyID)
		s.must(step, err)
		done := make(chan error, 1)
		go func() { done <- run() }()
		deadline := time.Now().Add(10 * time.Second)
		for waiting := 0; waiting == 0; {
			s.must(step, s.db.QueryRow(s.ctx, `SELECT COUNT(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting))
			if time.Now().After(deadline) {
				t.Fatalf("%s did not wait for the serial number", step)
			}
		}
		if _, err := sale.Exec(s.ctx, `SELECT 1 FROM stock_levels WHERE product_id = $1 FOR UPDATE NOWAIT`, disk); err != nil {
			t.Errorf("%s holds the stock while it waits for the serial number: %v", step, err)
		}
		s.must(step, sale.Rollback(s.ctx))
		s.must(step, <-done)
	}
	var made inventorytypes.MadeItems
	whileSold("making", func() error {
		return s.call(s.ctx, "makeItems", inventorytypes.MakeItemsRequest{ID: uuid.NewString(), ProductID: box, WarehouseID: s.shelf, Quantity: 1,
			Parts: []inventorytypes.MakeItemsPart{{ProductID: disk, SerialNumbers: []string{"D1"}}}}, &made)
	})
	whileSold("undoing", func() error {
		_, err := s.undo(made.ID)
		return err
	})
}
