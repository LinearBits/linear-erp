package service

import (
	"context"
	"testing"
)

func TestNormalizeVendorCreate(t *testing.T) {
	ctx := context.Background()

	t.Run("valid vendor fields", func(t *testing.T) {
		data := map[string]any{
			"name":          "Acme Supplies",
			"status":        "Active",
			"tax_id":        "12-3456789",
			"email":         " AP@Example.COM ",
			"currency":      "usd",
			"payment_terms": " Net 30 ",
			"vendor_code":   " SUP-1 ",
			"phone":         "  ",
		}
		if err := NormalizeVendorCreate(ctx, data); err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if data["status"] != "active" {
			t.Errorf("expected status active, got %v", data["status"])
		}
		if data["email"] != "ap@example.com" || data["currency"] != "USD" || data["payment_terms"] != "Net 30" ||
			data["vendor_code"] != "SUP-1" || data["phone"] != nil {
			t.Fatalf("expected normalized contact fields, got %#v", data)
		}
	})

	t.Run("missing name", func(t *testing.T) {
		if err := NormalizeVendorCreate(ctx, map[string]any{}); err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("invalid tax_id", func(t *testing.T) {
		data := map[string]any{"name": "Vendor", "tax_id": "!!"}
		if err := NormalizeVendorCreate(ctx, data); err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("cannot start suspended", func(t *testing.T) {
		if err := NormalizeVendorCreate(ctx, map[string]any{"name": "Vendor", "status": "suspended"}); err == nil {
			t.Fatal("expected a vendor created as suspended to fail")
		}
	})

	t.Run("invalid status", func(t *testing.T) {
		data := map[string]any{"name": "Vendor", "status": "unknown"}
		if err := NormalizeVendorCreate(ctx, data); err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("invalid email", func(t *testing.T) {
		data := map[string]any{"name": "Vendor", "email": "not an email"}
		if err := NormalizeVendorCreate(ctx, data); err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("invalid currency", func(t *testing.T) {
		data := map[string]any{"name": "Vendor", "currency": "US"}
		if err := NormalizeVendorCreate(ctx, data); err == nil {
			t.Fatal("expected error, got nil")
		}
	})
}

func TestNormalizeVendorUpdate_AllowsPartialStatus(t *testing.T) {
	data := map[string]any{"status": "Pending"}
	if err := NormalizeVendorUpdate(context.Background(), data); err != nil {
		t.Fatalf("expected partial update to pass, got %v", err)
	}
	if data["status"] != "pending" {
		t.Fatalf("status = %v", data["status"])
	}
}

func TestNormalizeVendorContract(t *testing.T) {
	ctx := context.Background()
	t.Run("form payload without name is named after its contract number", func(t *testing.T) {
		data := map[string]any{
			"contract_number": " VC-001 ", "vendor_id": "v1", "status": "terminated",
			"start_date": "2026-01-01", "end_date": "2026-12-31", "minimum_order_amount": 250, "currency": "eur",
		}
		if err := NormalizeVendorContractCreate(ctx, data); err != nil {
			t.Fatalf("create: %v", err)
		}
		if data["name"] != "VC-001" || data["contract_number"] != "VC-001" || data["currency"] != "EUR" || data["status"] != "terminated" {
			t.Fatalf("unexpected normalized contract: %#v", data)
		}
	})
	t.Run("update without a name key keeps the stored name", func(t *testing.T) {
		data := map[string]any{"contract_number": "VC-002"}
		if err := NormalizeVendorContractUpdate(ctx, data); err != nil {
			t.Fatalf("update: %v", err)
		}
		if _, ok := data["name"]; ok {
			t.Fatalf("partial update must not overwrite name: %#v", data)
		}
		blank := map[string]any{"name": " ", "contract_number": "VC-002"}
		if err := NormalizeVendorContractUpdate(ctx, blank); err != nil || blank["name"] != "VC-002" {
			t.Fatalf("err=%v name=%#v", err, blank["name"])
		}
	})
	t.Run("a blank status becomes draft", func(t *testing.T) {
		data := map[string]any{"name": "C"}
		if err := NormalizeVendorContractCreate(ctx, data); err != nil || data["status"] != "draft" {
			t.Fatalf("err=%v status=%#v", err, data["status"])
		}
	})
	t.Run("blank currency is stored as null", func(t *testing.T) {
		data := map[string]any{"name": "C", "currency": ""}
		if err := NormalizeVendorContractCreate(ctx, data); err != nil || data["currency"] != nil {
			t.Fatalf("err=%v currency=%#v", err, data["currency"])
		}
	})
	for name, data := range map[string]map[string]any{
		"missing name and number": {"vendor_id": "v1"},
		"end before start":        {"name": "C", "start_date": "2026-06-01", "end_date": "2026-01-01"},
		"negative minimum":        {"name": "C", "minimum_order_amount": -1},
		"bad currency":            {"name": "C", "currency": "EURO"},
		"unknown status":          {"name": "C", "status": "void"},
		"archived is a flag":      {"name": "C", "status": "archived"},
		"cancelled is not stored": {"name": "C", "status": "cancelled"},
	} {
		t.Run(name, func(t *testing.T) {
			if err := NormalizeVendorContractCreate(ctx, data); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}
