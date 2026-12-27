package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestKitchenTicketLifecycle_FireBumpRecallServeAndTableChecks(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Register", map[string]any{"id": "reg-1", "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("CashierSession", map[string]any{"id": "sess-1", "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("TableLayout", map[string]any{"id": "tbl-4", "tenant_id": "t1", "company_id": "c1"})
	svc := newPOSTestService(repo).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier",
	})

	fired, err := svc.FireKitchenTicket(ctx, FireKitchenTicketRequest{
		RegisterID:    "reg-1",
		SessionID:     "sess-1",
		TableLayoutID: "tbl-4",
		TableLabel:    "Table 4",
		GuestCount:    3,
		Course:        "starter",
		Station:       "grill",
		FiredByName:   "Nadia",
		Items: []FireKitchenTicketItemInput{
			{
				ProductID:    "prod-1",
				ProductName:  "Burger",
				Quantity:     2,
				SeatNumber:   1,
				Course:       "main",
				Modifiers:    []map[string]any{{"id": "m1", "name": "Extra Cheese", "price_delta": 2.0}},
				KitchenNotes: "Medium rare",
			},
			{
				ProductID:   "prod-2",
				ProductName: "Lemonade",
				Quantity:    1,
				SeatNumber:  2,
				Course:      "drinks",
			},
		},
	})
	if err != nil {
		t.Fatalf("FireKitchenTicket: %v", err)
	}
	ticket := fired["ticket"].(map[string]any)
	ticketID := conv.AsString(ticket["id"])
	if ticketID == "" || ticket["status"] != "new" {
		t.Fatalf("unexpected fired ticket: %+v", ticket)
	}
	items := fired["items"].([]map[string]any)
	if len(items) != 2 {
		t.Fatalf("expected 2 ticket items, got %d", len(items))
	}

	checks, err := svc.ListTableChecks(ctx, struct{}{})
	if err != nil {
		t.Fatalf("ListTableChecks: %v", err)
	}
	if got := conv.AsString(checks["checks"]); got == "[]" {
		t.Fatalf("expected active table check: %+v", checks)
	}

	// Bump new -> in_prep -> ready -> served -> recall back to in_prep
	b1, err := svc.BumpKitchenTicket(ctx, KitchenTicketStatusRequest{TicketID: ticketID})
	if err != nil || b1["ticket"].(map[string]any)["status"] != "in_prep" {
		t.Fatalf("bump 1 failed: %+v, err=%v", b1, err)
	}
	b2, err := svc.BumpKitchenTicket(ctx, KitchenTicketStatusRequest{TicketID: ticketID})
	if err != nil || b2["ticket"].(map[string]any)["status"] != "ready" {
		t.Fatalf("bump 2 failed: %+v, err=%v", b2, err)
	}
	rec, err := svc.RecallKitchenTicket(ctx, KitchenTicketStatusRequest{TicketID: ticketID})
	if err != nil || rec["ticket"].(map[string]any)["status"] != "in_prep" {
		t.Fatalf("recall failed: %+v, err=%v", rec, err)
	}
	b3, err := svc.BumpKitchenTicket(ctx, KitchenTicketStatusRequest{TicketID: ticketID, Complete: true})
	if err != nil || b3["ticket"].(map[string]any)["status"] != "served" {
		t.Fatalf("complete bump failed: %+v, err=%v", b3, err)
	}

	active, err := svc.GetActiveKitchenTickets(ctx, GetActiveKitchenTicketsRequest{})
	if err != nil {
		t.Fatalf("GetActiveKitchenTickets: %v", err)
	}
	if activeTickets := active["tickets"].([]map[string]any); len(activeTickets) != 0 {
		t.Fatalf("served ticket should not appear in default active queue, got %d", len(activeTickets))
	}
}

func TestSplitCheckBySeat_AndEvenRemainder(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Register", map[string]any{"id": "reg-1", "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("CashierSession", map[string]any{"id": "sess-1", "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("TableLayout", map[string]any{"id": "tbl-4", "tenant_id": "t1", "company_id": "c1"})
	svc := newPOSTestService(repo).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier",
	})

	bySeat, err := svc.SplitCheckBySeat(ctx, SplitCheckRequest{
		Currency: "USD",
		Mode:     "by_seat",
		Items: []SplitCheckItem{
			{Name: "Steak", Quantity: 1, UnitPrice: 30, TaxRate: 10, SeatNumber: 1},
			{Name: "Salad", Quantity: 1, UnitPrice: 12, TaxRate: 10, SeatNumber: 2},
			{Name: "Juice", Quantity: 2, UnitPrice: 5, TaxRate: 10, SeatNumber: 2},
		},
	})
	if err != nil {
		t.Fatalf("SplitCheckBySeat by_seat: %v", err)
	}
	seats := bySeat["seats"].([]SeatSplit)
	if len(seats) != 2 || seats[0].Total != 33.0 || seats[1].Total != 24.2 {
		t.Fatalf("unexpected by_seat split: %+v", seats)
	}

	even, err := svc.SplitCheckBySeat(ctx, SplitCheckRequest{
		Currency: "USD",
		Mode:     "even",
		Seats:    3,
		Items: []SplitCheckItem{
			{Name: "Platter", Quantity: 1, UnitPrice: 10, TaxRate: 0, SeatNumber: 1},
		},
	})
	if err != nil {
		t.Fatalf("SplitCheckBySeat even: %v", err)
	}
	evenSeats := even["seats"].([]SeatSplit)
	if len(evenSeats) != 3 || evenSeats[0].Total != 3.34 || evenSeats[1].Total != 3.33 || evenSeats[2].Total != 3.33 {
		t.Fatalf("unexpected 3-way penny split: %+v", evenSeats)
	}

	// Tax-exclusive even split: subtotal 1.01 + tax 1.01 = 2.02 -> 1.01 per seat with subtotal+tax == total per seat.
	evenTax, err := svc.SplitCheckBySeat(ctx, SplitCheckRequest{
		Currency:         "USD",
		Mode:             "even",
		Seats:            2,
		PricesIncludeTax: false,
		Items: []SplitCheckItem{
			{Name: "Special", Quantity: 1, UnitPrice: 1.01, TaxRate: 100},
		},
	})
	if err != nil {
		t.Fatalf("SplitCheckBySeat even tax-exclusive: %v", err)
	}
	taxSeats := evenTax["seats"].([]SeatSplit)
	if len(taxSeats) != 2 {
		t.Fatalf("expected 2 seats, got %d", len(taxSeats))
	}
	for i, seat := range taxSeats {
		sum := math.Round((seat.Subtotal+seat.Tax)*100) / 100
		if sum != seat.Total {
			t.Fatalf("seat %d subtotal (%v) + tax (%v) = %v != total (%v)", i+1, seat.Subtotal, seat.Tax, sum, seat.Total)
		}
	}

	// Validation bounds on split check.
	if _, err := svc.SplitCheckBySeat(ctx, SplitCheckRequest{
		Currency: "USD", Mode: "even", Seats: 101,
		Items: []SplitCheckItem{{Name: "A", Quantity: 1, UnitPrice: 10}},
	}); err == nil {
		t.Fatal("expected seats > 100 to fail validation")
	}
	if _, err := svc.SplitCheckBySeat(ctx, SplitCheckRequest{
		Currency: "USD", Mode: "by_seat",
		Items: []SplitCheckItem{{Name: "A", Quantity: 1, UnitPrice: -5}},
	}); err == nil {
		t.Fatal("expected negative unit_price to fail validation")
	}
}

func TestHospitalityKDS_ValidationCrossTenantAndCancelledGuards(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Register", map[string]any{"id": "reg-1", "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("CashierSession", map[string]any{"id": "sess-1", "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("TableLayout", map[string]any{"id": "tbl-4", "tenant_id": "t1", "company_id": "c1"})
	svc := newPOSTestService(repo).(*DefaultService)
	ctxC1 := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier",
	})
	ctxC2 := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c2", UserID: "u2", Role: "cashier",
	})

	// FireKitchenTicket pre-validates items before creating a parent POSKitchenTicket row.
	if _, err := svc.FireKitchenTicket(ctxC1, FireKitchenTicketRequest{
		Items: []FireKitchenTicketItemInput{
			{ProductID: "p1", ProductName: "Valid", Quantity: 1},
			{ProductID: "", ProductName: "Invalid", Quantity: 1},
		},
	}); err == nil {
		t.Fatal("expected invalid second item to fail validation")
	}
	rows, _, err := repo.List(ctxC1, "POSKitchenTicket", map[string]any{"tenant_id": "t1"}, 50, 0)
	if err != nil {
		t.Fatalf("list POSKitchenTicket: %v", err)
	}
	if len(rows) != 0 {
		t.Fatalf("expected 0 orphan POSKitchenTicket rows after invalid item failure, got %d", len(rows))
	}

	// Valid fire for company c1.
	fired, err := svc.FireKitchenTicket(ctxC1, FireKitchenTicketRequest{
		Items: []FireKitchenTicketItemInput{{ProductID: "p1", ProductName: "Soup", Quantity: 1}},
	})
	if err != nil {
		t.Fatalf("FireKitchenTicket valid: %v", err)
	}
	ticketID := conv.AsString(fired["ticket"].(map[string]any)["id"])

	// Recall on status="new" fails; cross-company Bump/Recall/Update fail.
	if _, err := svc.RecallKitchenTicket(ctxC1, KitchenTicketStatusRequest{TicketID: ticketID}); err == nil {
		t.Fatal("expected Recall on 'new' ticket to fail")
	}
	if _, err := svc.BumpKitchenTicket(ctxC2, KitchenTicketStatusRequest{TicketID: ticketID}); err == nil {
		t.Fatal("expected cross-company BumpKitchenTicket to fail")
	}
	if _, err := svc.RecallKitchenTicket(ctxC2, KitchenTicketStatusRequest{TicketID: ticketID}); err == nil {
		t.Fatal("expected cross-company RecallKitchenTicket to fail")
	}
	if _, err := svc.UpdateKitchenTicketStatus(ctxC2, KitchenTicketStatusRequest{TicketID: ticketID, Status: "in_prep"}); err == nil {
		t.Fatal("expected cross-company UpdateKitchenTicketStatus to fail")
	}

	// Cancelling locks transitions out of cancelled.
	if _, err := svc.UpdateKitchenTicketStatus(ctxC1, KitchenTicketStatusRequest{TicketID: ticketID, Status: "cancelled"}); err != nil {
		t.Fatalf("cancel failed: %v", err)
	}
	if _, err := svc.BumpKitchenTicket(ctxC1, KitchenTicketStatusRequest{TicketID: ticketID}); err == nil {
		t.Fatal("expected Bump on cancelled ticket to fail")
	}
	if _, err := svc.RecallKitchenTicket(ctxC1, KitchenTicketStatusRequest{TicketID: ticketID}); err == nil {
		t.Fatal("expected Recall on cancelled ticket to fail")
	}
	if _, err := svc.UpdateKitchenTicketStatus(ctxC1, KitchenTicketStatusRequest{TicketID: ticketID, Status: "in_prep"}); err == nil {
		t.Fatal("expected reopening cancelled ticket to fail")
	}
}

func TestModifierServices_NormalizeUpdateGuards(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Register", map[string]any{"id": "reg-1", "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("CashierSession", map[string]any{"id": "sess-1", "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("TableLayout", map[string]any{"id": "tbl-4", "tenant_id": "t1", "company_id": "c1"})
	svc := newPOSTestService(repo).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin",
	})

	grp, err := svc.ModifierGroups().Create(ctx, map[string]any{
		"tenant_id": "t1", "company_id": "c1", "name": "Toppings",
	})
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	grpID := conv.AsString(grp["id"])
	if _, err := svc.ModifierGroups().Update(ctx, grpID, map[string]any{"name": "   "}); err == nil {
		t.Fatal("expected blank group name update to fail")
	}
	if _, err := svc.ModifierGroups().Update(ctx, grpID, map[string]any{"selection_mode": "invalid"}); err == nil {
		t.Fatal("expected invalid selection_mode update to fail")
	}

	opt, err := svc.ModifierOptions().Create(ctx, map[string]any{
		"tenant_id": "t1", "company_id": "c1", "group_id": grpID, "name": "Cheese", "price_delta": 1.5,
	})
	if err != nil {
		t.Fatalf("create option: %v", err)
	}
	optID := conv.AsString(opt["id"])
	if _, err := svc.ModifierOptions().Update(ctx, optID, map[string]any{"name": ""}); err == nil {
		t.Fatal("expected blank option name update to fail")
	}
	if _, err := svc.ModifierOptions().Update(ctx, optID, map[string]any{"price_delta": -2.0}); err == nil {
		t.Fatal("expected negative price_delta update to fail")
	}
}

func TestSettleKitchenTickets_LinksSaleClearsTableChecksAndIsolatesCompany(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("TableLayout", map[string]any{"id": "tbl-8", "tenant_id": "t1", "company_id": "c1"})
	svc := newPOSTestService(repo).(*DefaultService)
	ctxC1 := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier",
	})
	ctxC2 := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c2", UserID: "u2", Role: "cashier",
	})

	fired1, err := svc.FireKitchenTicket(ctxC1, FireKitchenTicketRequest{
		TableLayoutID: "tbl-8",
		TableLabel:    "Table 8",
		Station:       "grill",
		Items:         []FireKitchenTicketItemInput{{ProductID: "p1", ProductName: "Ribeye", Quantity: 1}},
	})
	if err != nil {
		t.Fatalf("fire 1: %v", err)
	}
	t1ID := conv.AsString(fired1["ticket"].(map[string]any)["id"])

	fired2, err := svc.FireKitchenTicket(ctxC1, FireKitchenTicketRequest{
		TableLayoutID: "tbl-8",
		TableLabel:    "Table 8",
		Station:       "bar",
		Items:         []FireKitchenTicketItemInput{{ProductID: "p2", ProductName: "Mocktail", Quantity: 2}},
	})
	if err != nil {
		t.Fatalf("fire 2: %v", err)
	}
	t2ID := conv.AsString(fired2["ticket"].(map[string]any)["id"])
	// Mark bar drink ready while grill steak is still in_prep.
	_, _ = svc.UpdateKitchenTicketStatus(ctxC1, KitchenTicketStatusRequest{TicketID: t1ID, Status: "in_prep"})
	_, _ = svc.UpdateKitchenTicketStatus(ctxC1, KitchenTicketStatusRequest{TicketID: t2ID, Status: "ready"})

	// Cross-company settle by explicit ticket ID must fail.
	if _, err := svc.SettleKitchenTickets(ctxC2, SettleKitchenTicketsRequest{
		SaleID: "sale-99", TicketIDs: []string{t1ID},
	}); err == nil {
		t.Fatal("expected cross-company SettleKitchenTickets to fail")
	}

	// A table leaves the open checks only against a booked sale of the company.
	repo.Seed("Sale", map[string]any{"id": "sale-voided", "tenant_id": "t1", "company_id": "c1", "status": "voided"})
	repo.Seed("Sale", map[string]any{"id": "sale-c2", "tenant_id": "t1", "company_id": "c2", "status": "completed"})
	for _, saleID := range []string{"sale-made-up", "sale-voided", "sale-c2"} {
		if _, err := svc.SettleKitchenTickets(ctxC1, SettleKitchenTicketsRequest{SaleID: saleID, TableLayoutID: "tbl-8"}); err == nil {
			t.Fatalf("settled table 8 against %s", saleID)
		}
	}
	if checks, _ := svc.ListTableChecks(ctxC1, struct{}{}); fmt.Sprintf("%v", checks["checks"]) == "[]" {
		t.Fatal("a refused settle cleared the unpaid table check")
	}
	// A small sale cannot close a large table: the kitchen sent a ribeye and two mocktails.
	repo.Seed("Sale", map[string]any{"id": "sale-coffee", "tenant_id": "t1", "company_id": "c1", "status": "completed"})
	repo.Seed("SaleItem",
		map[string]any{"id": "si-coffee", "tenant_id": "t1", "company_id": "c1", "sale_id": "sale-coffee", "product_id": "p9", "quantity": 1},
		map[string]any{"id": "si-coffee-drink", "tenant_id": "t1", "company_id": "c1", "sale_id": "sale-coffee", "product_id": "p2", "quantity": 1},
	)
	if _, err := svc.SettleKitchenTickets(ctxC1, SettleKitchenTicketsRequest{SaleID: "sale-coffee", TableLayoutID: "tbl-8"}); !apperr.IsConflict(err) {
		t.Fatalf("a sale short of the table's tickets: err = %v, want conflict", err)
	}
	repo.Seed("Sale", map[string]any{"id": "sale-100", "tenant_id": "t1", "company_id": "c1", "status": "completed"})
	repo.Seed("SaleItem",
		map[string]any{"id": "si-100-1", "tenant_id": "t1", "company_id": "c1", "sale_id": "sale-100", "product_id": "p1", "quantity": 1},
		map[string]any{"id": "si-100-2", "tenant_id": "t1", "company_id": "c1", "sale_id": "sale-100", "product_id": "p2", "quantity": 2},
	)

	// Settle without MarkServed: links sale_id on both, auto-serves ready drink (t2), keeps in_prep steak (t1) on KDS, and clears unpaid table check!
	res, err := svc.SettleKitchenTickets(ctxC1, SettleKitchenTicketsRequest{
		SaleID:        "sale-100",
		TableLayoutID: "tbl-8",
		MarkServed:    false,
	})
	if err != nil {
		t.Fatalf("SettleKitchenTickets: %v", err)
	}
	if conv.ToInt(res["settled_count"]) != 2 {
		t.Fatalf("expected settled_count=2, got %+v", res)
	}

	checks, err := svc.ListTableChecks(ctxC1, struct{}{})
	if err != nil {
		t.Fatalf("ListTableChecks after settle: %v", err)
	}
	if got := fmt.Sprintf("%v", checks["checks"]); got != "[]" {
		t.Fatalf("expected settled table check to clear from ListTableChecks, got %+v", checks)
	}

	active, err := svc.GetActiveKitchenTickets(ctxC1, GetActiveKitchenTicketsRequest{})
	if err != nil {
		t.Fatalf("GetActiveKitchenTickets: %v", err)
	}
	activeTickets := active["tickets"].([]map[string]any)
	if len(activeTickets) != 1 || conv.AsString(activeTickets[0]["id"]) != t1ID || conv.AsString(activeTickets[0]["sale_id"]) != "sale-100" {
		t.Fatalf("expected only in_prep steak to remain on KDS with sale_id=sale-100, got %+v", activeTickets)
	}

	// Explicit MarkServed=true finishes remaining ticket.
	if _, err := svc.SettleKitchenTickets(ctxC1, SettleKitchenTicketsRequest{
		SaleID: "sale-100", TicketIDs: []string{t1ID}, MarkServed: true,
	}); err != nil {
		t.Fatalf("SettleKitchenTickets MarkServed=true: %v", err)
	}
	activeAfter, _ := svc.GetActiveKitchenTickets(ctxC1, GetActiveKitchenTicketsRequest{})
	if len(activeAfter["tickets"].([]map[string]any)) != 0 {
		t.Fatalf("expected 0 active tickets after MarkServed=true, got %+v", activeAfter)
	}
}

// A kitchen's served tickets pile up: the active queue must still show an
// open ticket older than the newest 200, with every one of its items.
func TestGetActiveKitchenTickets_OpenTicketBehindServedOnes(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Register", map[string]any{"id": "reg-1", "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("CashierSession", map[string]any{"id": "sess-1", "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("TableLayout", map[string]any{"id": "tbl-4", "tenant_id": "t1", "company_id": "c1"})
	svc := newPOSTestService(repo).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier",
	})
	for i := 0; i < 200; i++ {
		repo.Seed("POSKitchenTicket", map[string]any{
			"id": fmt.Sprintf("a-%03d", i), "tenant_id": "t1", "company_id": "c1",
			"status": "served", "table_label": "Table 9",
		})
	}
	repo.Seed("POSKitchenTicket", map[string]any{
		"id": "z-open", "tenant_id": "t1", "company_id": "c1", "status": "in_prep", "table_label": "Table 4",
	})
	for i := 0; i < 150; i++ {
		repo.Seed("POSKitchenTicketItem", map[string]any{
			"id": fmt.Sprintf("item-%03d", i), "tenant_id": "t1", "company_id": "c1", "ticket_id": "z-open", "status": "in_prep",
		})
	}

	active, err := svc.GetActiveKitchenTickets(ctx, GetActiveKitchenTicketsRequest{})
	if err != nil {
		t.Fatalf("GetActiveKitchenTickets: %v", err)
	}
	tickets := active["tickets"].([]map[string]any)
	if len(tickets) != 1 || tickets[0]["id"] != "z-open" {
		t.Fatalf("active queue = %d tickets, want the open one", len(tickets))
	}
	if items := tickets[0]["items"].([]map[string]any); len(items) != 150 {
		t.Fatalf("open ticket shows %d of its 150 items", len(items))
	}

	repo.Seed("Sale", map[string]any{"id": "sale-1", "tenant_id": "t1", "company_id": "c1", "status": "completed"})
	settled, err := svc.SettleKitchenTickets(ctx, SettleKitchenTicketsRequest{SaleID: "sale-1", TableLabel: "table 4"})
	if err != nil {
		t.Fatalf("SettleKitchenTickets: %v", err)
	}
	if ids := settled["ticket_ids"].([]string); len(ids) != 1 || ids[0] != "z-open" {
		t.Fatalf("settled %v, want the table's open ticket", ids)
	}
}

type countingKDSRepo struct {
	plugincaps.CRUDPort
	itemListCalls    int
	forUpdateCalls   int
	bulkStatusCalls  int
	bulkStatusRowCnt int
}

func (r *countingKDSRepo) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if entity == "POSKitchenTicketItem" {
		r.itemListCalls++
	}
	return r.CRUDPort.List(ctx, entity, filters, limit, offset)
}

func (r *countingKDSRepo) ListForUpdate(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if entity == "POSKitchenTicket" {
		r.forUpdateCalls++
	}
	return r.CRUDPort.ListForUpdate(ctx, entity, filters, limit, offset)
}

func (r *countingKDSRepo) BulkUpdateStatus(ctx context.Context, entity, status string, ids []string, _ time.Time) (int64, error) {
	r.bulkStatusCalls++
	r.bulkStatusRowCnt += len(ids)
	for _, id := range ids {
		if _, err := r.CRUDPort.Update(ctx, entity, id, map[string]any{"status": status}); err != nil {
			return 0, err
		}
	}
	return int64(len(ids)), nil
}

var _ crud.BulkStatusRepository = (*countingKDSRepo)(nil)

func TestHospitalityKDS_ValidatesOptionalRefsLocksRowsAndBatchesItems(t *testing.T) {
	base := testutil.NewMockEntityRepository()
	svc := newPOSTestService(base).(*DefaultService)
	repo := &countingKDSRepo{CRUDPort: svc.deps.CRUD}
	svc.deps.CRUD = repo
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier",
	})

	// Seed foreign-company refs: FireKitchenTicket must reject every one.
	base.Seed("Register", map[string]any{"id": "reg-c2", "tenant_id": "t1", "company_id": "c2"})
	base.Seed("CashierSession", map[string]any{"id": "sess-c2", "tenant_id": "t1", "company_id": "c2"})
	base.Seed("Sale", map[string]any{"id": "sale-c2", "tenant_id": "t1", "company_id": "c2", "status": "completed"})
	base.Seed("TableLayout", map[string]any{"id": "tbl-c2", "tenant_id": "t1", "company_id": "c2"})

	item := []FireKitchenTicketItemInput{{ProductID: "p1", ProductName: "Pasta", Quantity: 1}}
	for name, req := range map[string]FireKitchenTicketRequest{
		"foreign register": {RegisterID: "reg-c2", Items: item},
		"missing register": {RegisterID: "reg-missing", Items: item},
		"foreign session":  {SessionID: "sess-c2", Items: item},
		"foreign sale":     {SaleID: "sale-c2", Items: item},
		"foreign table":    {TableLayoutID: "tbl-c2", Items: item},
	} {
		if _, err := svc.FireKitchenTicket(ctx, req); err == nil {
			t.Fatalf("%s: expected validation error, got nil", name)
		}
	}

	// Fire 5 tickets with 2 items each and verify GetActiveKitchenTickets loads items in 1 batch query.
	ticketIDs := make([]string, 0, 5)
	for i := 0; i < 5; i++ {
		fired, err := svc.FireKitchenTicket(ctx, FireKitchenTicketRequest{
			Items: []FireKitchenTicketItemInput{
				{ProductID: "p1", ProductName: "Dish A", Quantity: 1},
				{ProductID: "p2", ProductName: "Dish B", Quantity: 2},
			},
		})
		if err != nil {
			t.Fatalf("fire %d: %v", i, err)
		}
		ticketIDs = append(ticketIDs, conv.AsString(fired["ticket"].(map[string]any)["id"]))
	}

	repo.itemListCalls = 0
	active, err := svc.GetActiveKitchenTickets(ctx, GetActiveKitchenTicketsRequest{})
	if err != nil {
		t.Fatalf("GetActiveKitchenTickets: %v", err)
	}
	gotTickets := active["tickets"].([]map[string]any)
	if len(gotTickets) != 5 {
		t.Fatalf("got %d active tickets, want 5", len(gotTickets))
	}
	if repo.itemListCalls != 1 {
		t.Fatalf("expected 1 batched POSKitchenTicketItem query for 5 tickets, got %d", repo.itemListCalls)
	}

	// Bump, Recall, Update, and Settle must lock rows via ListForUpdate and batch-update items.
	repo.forUpdateCalls = 0
	repo.bulkStatusCalls = 0
	if _, err := svc.BumpKitchenTicket(ctx, KitchenTicketStatusRequest{TicketID: ticketIDs[0]}); err != nil {
		t.Fatalf("BumpKitchenTicket: %v", err)
	}
	if _, err := svc.RecallKitchenTicket(ctx, KitchenTicketStatusRequest{TicketID: ticketIDs[0]}); err != nil {
		t.Fatalf("RecallKitchenTicket: %v", err)
	}
	if _, err := svc.UpdateKitchenTicketStatus(ctx, KitchenTicketStatusRequest{TicketID: ticketIDs[1], Status: "ready"}); err != nil {
		t.Fatalf("UpdateKitchenTicketStatus: %v", err)
	}
	if repo.forUpdateCalls < 3 {
		t.Fatalf("expected ListForUpdate locking on bump/recall/update, got %d calls", repo.forUpdateCalls)
	}
	if repo.bulkStatusCalls < 3 {
		t.Fatalf("expected BulkUpdateStatus calls on bump/recall/update, got %d", repo.bulkStatusCalls)
	}

	base.Seed("Sale", map[string]any{"id": "sale-ok", "tenant_id": "t1", "company_id": "c1", "status": "completed"})
	base.Seed("SaleItem",
		map[string]any{"id": "si-ok-1", "tenant_id": "t1", "company_id": "c1", "sale_id": "sale-ok", "product_id": "p1", "quantity": 5},
		map[string]any{"id": "si-ok-2", "tenant_id": "t1", "company_id": "c1", "sale_id": "sale-ok", "product_id": "p2", "quantity": 10},
	)
	repo.forUpdateCalls = 0
	repo.bulkStatusCalls = 0
	repo.bulkStatusRowCnt = 0
	res, err := svc.SettleKitchenTickets(ctx, SettleKitchenTicketsRequest{
		SaleID: "sale-ok", TicketIDs: ticketIDs, MarkServed: true,
	})
	if err != nil {
		t.Fatalf("SettleKitchenTickets: %v", err)
	}
	if conv.ToInt(res["settled_count"]) != 5 {
		t.Fatalf("settled_count = %v, want 5", res["settled_count"])
	}
	if repo.forUpdateCalls == 0 {
		t.Fatal("expected SettleKitchenTickets to lock tickets with ListForUpdate")
	}
	if repo.bulkStatusCalls != 1 || repo.bulkStatusRowCnt != 10 {
		t.Fatalf("expected 1 BulkUpdateStatus call covering 10 items, got calls=%d rows=%d", repo.bulkStatusCalls, repo.bulkStatusRowCnt)
	}
}

type failingBaseCurrency struct {
	plugincaps.FinanceLookupPort
	err error
}

func (l failingBaseCurrency) GetBaseCurrency(context.Context, string) (string, error) {
	return "", l.err
}

func TestSplitCheckBySeat_WithoutACurrency(t *testing.T) {
	svc := newPOSTestService(testutil.NewMockEntityRepository()).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier"})
	req := SplitCheckRequest{Mode: "even", Seats: 2, Items: []SplitCheckItem{{Name: "A", Quantity: 1, UnitPrice: 10}}}

	svc.financeLookup = failingBaseCurrency{err: fmt.Errorf("finance: %w", plugincaps.ErrCapabilityUnavailable)}
	got, err := svc.SplitCheckBySeat(ctx, req)
	if err != nil || got["total"] != 10.0 {
		t.Fatalf("finance switched off: %v, %v, want a split of 10", got, err)
	}

	down := errors.New("connection reset")
	svc.financeLookup = failingBaseCurrency{err: down}
	if _, err := svc.SplitCheckBySeat(ctx, req); !errors.Is(err, down) {
		t.Fatalf("failed currency read: %v, want it reported", err)
	}
}
