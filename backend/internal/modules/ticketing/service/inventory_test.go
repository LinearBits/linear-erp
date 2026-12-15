package service

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type ticketTypePort struct {
	plugincaps.CRUDPort
	row     map[string]any
	locked  int
	updates []map[string]any
}

func (p *ticketTypePort) ListForUpdate(_ context.Context, entity string, filters map[string]any, _, _ int32) ([]map[string]any, int64, error) {
	if entity != "TicketType" {
		return nil, 0, errors.New("unexpected entity " + entity)
	}
	p.locked++
	if p.row == nil || p.row["id"] != filters["id"] {
		return nil, 0, nil
	}
	return []map[string]any{p.row}, 1, nil
}

func (p *ticketTypePort) Update(_ context.Context, _ string, _ string, data map[string]any) (map[string]any, error) {
	p.updates = append(p.updates, data)
	for k, v := range data {
		p.row[k] = v
	}
	return p.row, nil
}

var inventoryNow = time.Date(2026, 9, 25, 12, 0, 0, 0, time.UTC)

func TestDrawTicketInventory(t *testing.T) {
	ctx := context.Background()
	ticket := func() map[string]any {
		return map[string]any{"id": "tk-1", "ticket_type_id": "tt-1", "event_id": "ev-1"}
	}
	tests := []struct {
		name      string
		row       map[string]any
		ticket    map[string]any
		wantErr   string
		wantLeft  any
		wantWrite bool
	}{
		{"draws one unit", map[string]any{"id": "tt-1", "event_id": "ev-1", "status": "active", "quantity_available": int32(2)}, ticket(), "", int64(1), true},
		{"last unit", map[string]any{"id": "tt-1", "event_id": "ev-1", "status": "active", "quantity_available": int32(1)}, ticket(), "", int64(0), true},
		{"sold out", map[string]any{"id": "tt-1", "event_id": "ev-1", "status": "active", "quantity_available": int32(0)}, ticket(), "sold out", int32(0), false},
		{"inactive type", map[string]any{"id": "tt-1", "event_id": "ev-1", "status": "inactive", "quantity_available": int32(5)}, ticket(), "not active", int32(5), false},
		{"voided type", map[string]any{"id": "tt-1", "event_id": "ev-1", "status": "active", "voided": true, "quantity_available": int32(5)}, ticket(), "not active", int32(5), false},
		{"other event", map[string]any{"id": "tt-1", "event_id": "ev-2", "status": "active", "quantity_available": int32(5)}, ticket(), "different event", int32(5), false},
		{"missing type", nil, ticket(), "not found", nil, false},
		{"no type id", map[string]any{"id": "tt-1"}, map[string]any{"id": "tk-1"}, "ticket_type_id is required", nil, false},
		{"sales not started", map[string]any{"id": "tt-1", "event_id": "ev-1", "status": "active", "quantity_available": int32(5), "sales_start": "2026-09-26T00:00:00+00:00"}, ticket(), "not started", int32(5), false},
		{"sales end day still open", map[string]any{"id": "tt-1", "event_id": "ev-1", "status": "active", "quantity_available": int32(5), "sales_start": "2026-09-01T00:00:00+00:00", "sales_end": "2026-09-25T00:00:00+00:00"}, ticket(), "", int64(4), true},
		{"sales ended", map[string]any{"id": "tt-1", "event_id": "ev-1", "status": "active", "quantity_available": int32(5), "sales_end": "2026-09-24T00:00:00+00:00"}, ticket(), "have ended", int32(5), false},
		{"exact sales end passed", map[string]any{"id": "tt-1", "event_id": "ev-1", "status": "active", "quantity_available": int32(5), "sales_end": "2026-09-25T11:00:00+00:00"}, ticket(), "have ended", int32(5), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			port := &ticketTypePort{row: tt.row}
			_, err := drawTicketInventory(ctx, port, tt.ticket, inventoryNow, time.UTC, false)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error = %v, want %q", err, tt.wantErr)
			}
			if tt.wantWrite != (len(port.updates) == 1) {
				t.Fatalf("updates = %#v", port.updates)
			}
			if tt.row != nil && tt.wantLeft != nil && tt.row["quantity_available"] != tt.wantLeft {
				t.Fatalf("quantity_available = %#v, want %#v", tt.row["quantity_available"], tt.wantLeft)
			}
		})
	}
}

func TestRedeemArchivedTicketRejected(t *testing.T) {
	svc := New(depstest.Complete(pluginkit.ServiceDeps{}))
	err := svc.RedeemTicket(context.Background(), map[string]any{
		"ticket_type_id": "tt-1", "event_id": "ev-1", "ticket_code": "A1", "status": "issued", "archived": true,
	})
	if err == nil || !strings.Contains(err.Error(), "archived") {
		t.Fatalf("error = %v", err)
	}
}

// The sales window follows the company's calendar: in Los Angeles the
// 2026-09-25 end day is still open at 2026-09-26T05:00Z.
func TestDrawTicketInventorySalesWindowCompanyTimezone(t *testing.T) {
	la, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Skip(err)
	}
	row := func() map[string]any {
		return map[string]any{"id": "tt-1", "status": "active", "quantity_available": 3, "sales_end": "2026-09-25"}
	}
	now := time.Date(2026, 9, 26, 5, 0, 0, 0, time.UTC)
	if _, err := drawTicketInventory(context.Background(), &ticketTypePort{row: row()}, map[string]any{"ticket_type_id": "tt-1"}, now, la, false); err != nil {
		t.Fatalf("company day still open: %v", err)
	}
	if _, err := drawTicketInventory(context.Background(), &ticketTypePort{row: row()}, map[string]any{"ticket_type_id": "tt-1"}, now, time.UTC, false); err == nil {
		t.Fatal("UTC day has ended")
	}
}

// Only a scheduled, published or active event sells tickets: a draft is not
// announced, and a cancelled or completed event's ticket types stay active
// inside their sales window.
func TestLockEventForSale(t *testing.T) {
	events := testutil.NewMockEntityRepository()
	for _, status := range []string{"draft", "scheduled", "published", "active", "cancelled", "completed"} {
		events.Seed("Event", map[string]any{"id": "ev-" + status, "status": status})
	}
	port := crud.NewCRUDPort(events)
	for status, wantErr := range map[string]bool{
		"draft": true, "scheduled": false, "published": false, "active": false,
		"cancelled": true, "completed": true, "missing": true,
	} {
		if _, err := lockEventForSale(context.Background(), port, "ev-"+status, false); (err != nil) != wantErr {
			t.Fatalf("%s event: err = %v, wantErr %v", status, err, wantErr)
		}
	}
}

// An event's capacity counts the tickets that hold a seat; a voided one gave
// its seat back, and 0 means no capacity is set.
func TestLockEventForSaleCapacity(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Event",
		map[string]any{"id": "ev-full", "status": "published", "capacity": int32(2)},
		map[string]any{"id": "ev-seat", "status": "published", "capacity": int32(3)},
		map[string]any{"id": "ev-open", "status": "published", "capacity": int32(0)},
	)
	for _, ev := range []string{"ev-full", "ev-seat", "ev-open"} {
		repo.Seed("IssuedTicket",
			map[string]any{"id": ev + "-1", "event_id": ev, "status": "issued"},
			map[string]any{"id": ev + "-2", "event_id": ev, "status": "checked_in"},
			map[string]any{"id": ev + "-3", "event_id": ev, "status": "voided", "voided": true},
		)
	}
	port := crud.NewCRUDPort(repo)
	_, err := lockEventForSale(context.Background(), port, "ev-full", false)
	if err == nil || !strings.Contains(err.Error(), "sold out") {
		t.Fatalf("full event: err = %v", err)
	}
	for _, ev := range []string{"ev-seat", "ev-open"} {
		if _, err := lockEventForSale(context.Background(), port, ev, false); err != nil {
			t.Fatalf("%s: %v", ev, err)
		}
	}
}

func TestGenerateTicketCode(t *testing.T) {
	shape := regexp.MustCompile(`^[A-HJ-NP-Z2-9]{4}(-[A-HJ-NP-Z2-9]{4}){3}$`)
	seen := map[string]bool{}
	for i := 0; i < 1000; i++ {
		code, err := generateTicketCode()
		if err != nil {
			t.Fatal(err)
		}
		if !shape.MatchString(code) {
			t.Fatalf("code %q has the wrong shape", code)
		}
		if seen[code] {
			t.Fatalf("duplicate code %q", code)
		}
		seen[code] = true
	}
}

func TestTicketTypeNormalization(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name    string
		data    map[string]any
		wantErr string
	}{
		{"valid", map[string]any{"event_id": "ev-1", "name": "GA", "price": 10, "quantity_available": 100, "currency": "eur"}, ""},
		{"negative price", map[string]any{"event_id": "ev-1", "name": "GA", "price": -1}, "cannot be negative"},
		{"negative quantity", map[string]any{"event_id": "ev-1", "name": "GA", "quantity_available": -1}, "cannot be negative"},
		{"fractional quantity", map[string]any{"event_id": "ev-1", "name": "GA", "quantity_available": 1.5}, "whole number"},
		{"bad currency", map[string]any{"event_id": "ev-1", "name": "GA", "currency": "EURO"}, "currency"},
		{"bad sales date", map[string]any{"event_id": "ev-1", "name": "GA", "sales_start": "soon"}, "valid date-time"},
		{"missing event", map[string]any{"name": "GA"}, "event_id is required"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := NormalizeTicketTypeCreate(ctx, tt.data)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if tt.data["currency"] != "EUR" || tt.data["quantity_available"] != 100 {
					t.Fatalf("normalized = %#v", tt.data)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error = %v, want %q", err, tt.wantErr)
			}
		})
	}

	events := testutil.NewMockEntityRepository()
	events.Seed("Event", map[string]any{"id": "ev-1", "tenant_id": "t1", "company_id": "c1"})
	svc := New(depstest.New(crud.NewCRUDPort(events)))
	if err := svc.ValidateTicketTypeCreate(ctx, map[string]any{"event_id": "ev-1", "sales_start": "2026-10-01", "sales_end": "2026-10-01"}); err != nil {
		t.Fatalf("one-day window: %v", err)
	}
	if err := svc.ValidateTicketTypeCreate(ctx, map[string]any{"event_id": "ev-1", "sales_start": "2026-10-02", "sales_end": "2026-10-01"}); err == nil {
		t.Fatal("inverted window must fail")
	}
}

func (p *ticketTypePort) Get(_ context.Context, entity, id string) (map[string]any, error) {
	if entity == "TicketType" && p.row != nil && p.row["id"] == id {
		return p.row, nil
	}
	return nil, errors.New("not found")
}

// A stale edit form cannot overwrite availability; only an explicit signed
// adjustment, applied to the locked row, changes it.
func TestTicketTypeUpdateQuantity(t *testing.T) {
	ctx := context.Background()
	stale := map[string]any{"name": "GA", "quantity_available": 10}
	if err := NormalizeTicketTypeUpdate(ctx, stale); err != nil {
		t.Fatal(err)
	}
	if _, ok := stale["quantity_available"]; ok {
		t.Fatalf("stale quantity kept in patch: %#v", stale)
	}

	port := &ticketTypePort{row: map[string]any{"id": "tt-1", "event_id": "ev-1", "quantity_available": float64(7)}}
	reg := pluginkit.NewServiceRegistry()
	svc := New(depstest.Complete(pluginkit.ServiceDeps{CRUD: plugincaps.CRUDPort(port), Registry: reg}))
	for _, tc := range []struct {
		adjust  any
		want    any
		wantErr string
	}{
		{5, 12, ""},
		{"-7", 0, ""},
		{-8, nil, "negative"},
		{1.5, nil, "whole number"},
		{0, nil, ""},
	} {
		patch := map[string]any{"quantity_available": 99, "quantity_adjustment": tc.adjust}
		err := NormalizeTicketTypeUpdate(ctx, patch)
		if err == nil {
			merged := map[string]any{"id": "tt-1", "event_id": "ev-1"}
			for k, v := range patch {
				merged[k] = v
			}
			err = svc.ValidateTicketTypeUpdate(ctx, "tt-1", merged)
			patch = merged
		}
		if tc.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("adjust %v: error = %v, want %q", tc.adjust, err, tc.wantErr)
			}
			continue
		}
		if err != nil {
			t.Fatalf("adjust %v: %v", tc.adjust, err)
		}
		if _, leaked := patch["quantity_adjustment"]; leaked {
			t.Fatalf("adjust %v: quantity_adjustment left in patch", tc.adjust)
		}
		if got, ok := patch["quantity_available"]; tc.want == nil && ok || tc.want != nil && got != tc.want {
			t.Fatalf("adjust %v: quantity_available = %#v, want %#v", tc.adjust, got, tc.want)
		}
	}
	if port.locked == 0 {
		t.Fatal("adjustment did not lock the ticket type row")
	}
}
