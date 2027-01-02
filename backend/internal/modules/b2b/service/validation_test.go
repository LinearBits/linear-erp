package service

import (
	"context"
	"testing"
)

func TestNormalizeB2bContractCreate(t *testing.T) {
	ctx := context.Background()

	t.Run("valid contract number and customer", func(t *testing.T) {
		data := map[string]any{
			"contract_number": "CTR-100",
			"customer_id":     "cust-123",
			"contract_value":  float64(5000),
		}
		err := NormalizeB2bContractCreate(ctx, data)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if data["status"] != "draft" {
			t.Errorf("expected status to be draft, got %v", data["status"])
		}
	})

	t.Run("rejects a contract created already active", func(t *testing.T) {
		data := map[string]any{
			"contract_number": "CTR-100",
			"customer_id":     "cust-123",
			"status":          "Active",
		}
		if err := NormalizeB2bContractCreate(ctx, data); err == nil {
			t.Fatal("expected a contract created as active to fail")
		}
	})

	t.Run("missing contract number", func(t *testing.T) {
		data := map[string]any{
			"customer_id": "cust-123",
		}
		err := NormalizeB2bContractCreate(ctx, data)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("negative contract value", func(t *testing.T) {
		data := map[string]any{
			"contract_number": "CTR-100",
			"customer_id":     "cust-123",
			"contract_value":  float64(-50),
		}
		err := NormalizeB2bContractCreate(ctx, data)
		if err == nil {
			t.Fatal("expected error for negative contract value, got nil")
		}
	})
}

func TestNormalizeB2bContractRejectsBadValues(t *testing.T) {
	ctx := context.Background()
	cases := map[string]map[string]any{
		"non-numeric value": {"contract_number": "C", "customer_id": "c", "contract_value": "abc"},
		"end before start":  {"contract_number": "C", "customer_id": "c", "start_date": "2026-05-01", "end_date": "2026-04-01"},
		"bad date":          {"contract_number": "C", "customer_id": "c", "start_date": "05/01/2026"},
	}
	for name, data := range cases {
		if err := NormalizeB2bContractCreate(ctx, data); err == nil {
			t.Errorf("%s: expected validation error", name)
		}
	}
	if err := NormalizeB2bContractUpdate(ctx, map[string]any{"contract_value": nil}); err != nil {
		t.Fatalf("clearing contract_value should pass, got %v", err)
	}
}

func TestNormalizeB2bContractUpdate(t *testing.T) {
	ctx := context.Background()

	t.Run("partial status update", func(t *testing.T) {
		data := map[string]any{"status": "Terminated"}
		err := NormalizeB2bContractUpdate(ctx, data)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if data["status"] != "terminated" {
			t.Fatalf("expected status terminated, got %v", data["status"])
		}
		if _, ok := data["contract_number"]; ok {
			t.Fatal("expected contract_number not to be injected")
		}
	})

	t.Run("invalid supplied customer", func(t *testing.T) {
		data := map[string]any{"customer_id": " "}
		err := NormalizeB2bContractUpdate(ctx, data)
		if err == nil {
			t.Fatal("expected blank customer_id to fail")
		}
	})
}

func TestNormalizeB2bTierCreate(t *testing.T) {
	ctx := context.Background()

	t.Run("valid tier fields", func(t *testing.T) {
		data := map[string]any{
			"tier_code":        "GOLD",
			"name":             "Gold Tier",
			"discount_percent": float64(15.5),
			"min_order_amount": float64(250),
			"status":           "active",
		}
		err := NormalizeB2bTierCreate(ctx, data)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
	})

	t.Run("invalid discount percent upper bound", func(t *testing.T) {
		data := map[string]any{
			"tier_code":        "GOLD",
			"discount_percent": float64(105),
		}
		err := NormalizeB2bTierCreate(ctx, data)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("invalid discount percent lower bound", func(t *testing.T) {
		data := map[string]any{
			"tier_code":        "GOLD",
			"discount_percent": float64(-5),
		}
		err := NormalizeB2bTierCreate(ctx, data)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("negative min order amount", func(t *testing.T) {
		data := map[string]any{
			"tier_code":        "GOLD",
			"min_order_amount": float64(-10),
		}
		err := NormalizeB2bTierCreate(ctx, data)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})
}

func TestNormalizeB2bTierUpdate(t *testing.T) {
	ctx := context.Background()

	t.Run("partial discount update", func(t *testing.T) {
		data := map[string]any{"discount_percent": "12.5"}
		err := NormalizeB2bTierUpdate(ctx, data)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if data["discount_percent"] != 12.5 {
			t.Fatalf("expected discount normalized, got %T:%v", data["discount_percent"], data["discount_percent"])
		}
		if _, ok := data["status"]; ok {
			t.Fatal("expected status not to be injected")
		}
	})

	t.Run("non-numeric discount", func(t *testing.T) {
		if err := NormalizeB2bTierUpdate(ctx, map[string]any{"discount_percent": "ten"}); err == nil {
			t.Fatal("expected non-numeric discount to fail")
		}
	})

	t.Run("invalid supplied status", func(t *testing.T) {
		data := map[string]any{"status": "paused"}
		err := NormalizeB2bTierUpdate(ctx, data)
		if err == nil {
			t.Fatal("expected invalid status to fail")
		}
	})
}

func TestNormalizeB2bCurrencyIsAnISOCode(t *testing.T) {
	contract := map[string]any{"contract_number": "C-1", "customer_id": "cust-1", "currency": " egp "}
	if err := NormalizeB2bContractCreate(context.Background(), contract); err != nil {
		t.Fatalf("contract: %v", err)
	}
	if contract["currency"] != "EGP" {
		t.Fatalf("contract currency = %v, want EGP", contract["currency"])
	}
	tier := map[string]any{"tier_code": "T-1", "currency": "egp"}
	if err := NormalizeB2bTierCreate(context.Background(), tier); err != nil || tier["currency"] != "EGP" {
		t.Fatalf("tier currency = %v, err %v", tier["currency"], err)
	}
	if err := NormalizeB2bTierUpdate(context.Background(), map[string]any{"currency": "XYZ1"}); err == nil {
		t.Fatal("expected XYZ1 to be refused")
	}
	if err := NormalizeB2bContractUpdate(context.Background(), map[string]any{"currency": ""}); err == nil {
		t.Fatal("expected a blank currency to be refused")
	}
	for _, blank := range []any{nil, "", " "} {
		tier := map[string]any{"name": "Hotels", "currency": blank}
		if err := NormalizeB2bTierCreate(context.Background(), tier); err != nil {
			t.Fatalf("new tier with blank currency %q: %v", blank, err)
		}
		contract := map[string]any{"contract_number": "C-2", "customer_id": "cust-1", "currency": blank}
		if err := NormalizeB2bContractCreate(context.Background(), contract); err != nil {
			t.Fatalf("new contract with blank currency %q: %v", blank, err)
		}
		if _, kept := tier["currency"]; kept {
			t.Fatalf("blank tier currency %q kept, want the company currency", blank)
		}
		if _, kept := contract["currency"]; kept {
			t.Fatalf("blank contract currency %q kept, want the company currency", blank)
		}
	}
}

func TestNormalizeB2bContractBlankTierIDBecomesNil(t *testing.T) {
	ctx := context.Background()
	for _, blank := range []any{"", "  "} {
		create := map[string]any{"contract_number": "C-3", "customer_id": "cust-1", "tier_id": blank}
		if err := NormalizeB2bContractCreate(ctx, create); err != nil {
			t.Fatalf("create with blank tier_id %#v: %v", blank, err)
		}
		if val, present := create["tier_id"]; !present || val != nil {
			t.Fatalf("create tier_id = (%v, %v), want (nil, true)", val, present)
		}
		update := map[string]any{"tier_id": blank}
		if err := NormalizeB2bContractUpdate(ctx, update); err != nil {
			t.Fatalf("update with blank tier_id %#v: %v", blank, err)
		}
		if val, present := update["tier_id"]; !present || val != nil {
			t.Fatalf("update tier_id = (%v, %v), want (nil, true)", val, present)
		}
	}
	trimmed := map[string]any{"tier_id": "  tier-1  "}
	if err := NormalizeB2bContractUpdate(ctx, trimmed); err != nil {
		t.Fatalf("trimmed tier_id update: %v", err)
	}
	if trimmed["tier_id"] != "tier-1" {
		t.Fatalf("trimmed tier_id = %#v, want tier-1", trimmed["tier_id"])
	}
}
