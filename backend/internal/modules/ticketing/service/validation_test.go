package service

import (
	"context"
	"strings"
	"testing"
)

func TestNormalizeTicketTypeCreate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("requires event_id", func(t *testing.T) {
		data := map[string]any{"name": "VIP"}
		if err := NormalizeTicketTypeCreate(ctx, data); err == nil || !strings.Contains(err.Error(), "event_id") {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("defaults status active", func(t *testing.T) {
		data := map[string]any{"event_id": "evt-1", "name": "General"}
		if err := NormalizeTicketTypeCreate(ctx, data); err != nil {
			t.Fatal(err)
		}
		if data["status"] != "active" {
			t.Fatalf("status = %v", data["status"])
		}
	})
}

func TestNormalizeTicketTypeUpdate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("partial status update", func(t *testing.T) {
		data := map[string]any{"status": "Inactive"}
		if err := NormalizeTicketTypeUpdate(ctx, data); err != nil {
			t.Fatal(err)
		}
		if data["status"] != "inactive" {
			t.Fatalf("status = %v", data["status"])
		}
		if _, ok := data["event_id"]; ok {
			t.Fatal("expected event_id not to be injected")
		}
	})

	t.Run("rejects blank event_id when supplied", func(t *testing.T) {
		data := map[string]any{"event_id": " "}
		if err := NormalizeTicketTypeUpdate(ctx, data); err == nil || !strings.Contains(err.Error(), "event_id") {
			t.Fatalf("got %v", err)
		}
	})
}

func TestNormalizeIssuedTicketCreate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("requires ticket_code", func(t *testing.T) {
		data := map[string]any{"ticket_type_id": "tt-1", "event_id": "evt-1"}
		if err := NormalizeIssuedTicketCreate(ctx, data); err == nil || !strings.Contains(err.Error(), "ticket_code") {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("rejects invalid status", func(t *testing.T) {
		data := map[string]any{
			"ticket_type_id": "tt-1",
			"event_id":       "evt-1",
			"ticket_code":    "ABC123",
			"status":         "bogus",
		}
		if err := NormalizeIssuedTicketCreate(ctx, data); err == nil || !strings.Contains(err.Error(), "issued") {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("rejects a ticket created already checked in", func(t *testing.T) {
		data := map[string]any{
			"ticket_type_id": "tt-1",
			"event_id":       "evt-1",
			"ticket_code":    "ABC123",
			"status":         "checked_in",
		}
		if err := NormalizeIssuedTicketCreate(ctx, data); err == nil {
			t.Fatal("expected a ticket created as checked_in to fail")
		}
	})

	t.Run("defaults an omitted status to issued", func(t *testing.T) {
		data := map[string]any{
			"ticket_type_id": "tt-1",
			"event_id":       "evt-1",
			"ticket_code":    "ABC123",
		}
		if err := NormalizeIssuedTicketCreate(ctx, data); err != nil {
			t.Fatal(err)
		}
		if data["status"] != "issued" {
			t.Fatalf("status = %v", data["status"])
		}
	})
}

func TestNormalizeIssuedTicketUpdate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("partial status update", func(t *testing.T) {
		data := map[string]any{"status": "Checked_In"}
		if err := NormalizeIssuedTicketUpdate(ctx, data); err != nil {
			t.Fatal(err)
		}
		if data["status"] != "checked_in" {
			t.Fatalf("status = %v", data["status"])
		}
		if _, ok := data["ticket_code"]; ok {
			t.Fatal("expected ticket_code not to be injected")
		}
	})

	t.Run("rejects blank ticket code when supplied", func(t *testing.T) {
		data := map[string]any{"ticket_code": " "}
		if err := NormalizeIssuedTicketUpdate(ctx, data); err == nil || !strings.Contains(err.Error(), "ticket_code") {
			t.Fatalf("got %v", err)
		}
	})
}

func TestNormalizeTicketTypeCreateLeavesBlankCurrencyToTheCompany(t *testing.T) {
	t.Parallel()
	data := map[string]any{"event_id": "evt-1", "name": "General", "currency": " "}
	if err := NormalizeTicketTypeCreate(context.Background(), data); err != nil {
		t.Fatal(err)
	}
	if _, ok := data["currency"]; ok {
		t.Fatalf("currency = %v, want it left out so the insert trigger uses the company's", data["currency"])
	}

	data = map[string]any{"event_id": "evt-1", "name": "General", "currency": "eur"}
	if err := NormalizeTicketTypeCreate(context.Background(), data); err != nil {
		t.Fatal(err)
	}
	if data["currency"] != "EUR" {
		t.Fatalf("currency = %v, want the chosen EUR", data["currency"])
	}
}
