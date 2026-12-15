package service

import (
	"context"
	"encoding/json"
	"testing"
)

func TestNormalizeMemberCreate(t *testing.T) {
	ctx := context.Background()

	t.Run("nil payload", func(t *testing.T) {
		if err := NormalizeMemberCreate(ctx, nil); err == nil {
			t.Error("expected error for nil payload")
		}
	})

	t.Run("missing customer_id", func(t *testing.T) {
		data := map[string]any{
			"customer_id": "  ",
		}
		err := NormalizeMemberCreate(ctx, data)
		if err == nil {
			t.Error("expected error for missing customer_id, got nil")
		}
	})

	t.Run("valid payload with normalization", func(t *testing.T) {
		data := map[string]any{
			"customer_id":        "cust_123",
			"membership_tier_id": "   ",
			"member_number":      "   ",
			"joined_at":          "",
			"expires_at":         "  ",
			"email":              " Test@Domain.Com  ",
			"phone":              " +123456 ",
			"name":               " John Doe ",
			"status":             " ACTIVE ",
		}

		err := NormalizeMemberCreate(ctx, data)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if data["customer_id"] != "cust_123" {
			t.Errorf("expected customer_id 'cust_123', got '%v'", data["customer_id"])
		}
		if data["membership_tier_id"] != nil {
			t.Errorf("expected membership_tier_id nil, got '%v'", data["membership_tier_id"])
		}
		if data["member_number"] != nil {
			t.Errorf("expected member_number nil, got '%v'", data["member_number"])
		}
		if data["joined_at"] != nil {
			t.Errorf("expected joined_at nil, got '%v'", data["joined_at"])
		}
		if data["expires_at"] != nil {
			t.Errorf("expected expires_at nil, got '%v'", data["expires_at"])
		}
		if data["email"] != "test@domain.com" {
			t.Errorf("expected email 'test@domain.com', got '%v'", data["email"])
		}
		if data["phone"] != "+123456" {
			t.Errorf("expected phone '+123456', got '%v'", data["phone"])
		}
		if data["name"] != "John Doe" {
			t.Errorf("expected name 'John Doe', got '%v'", data["name"])
		}
		if data["status"] != "active" {
			t.Errorf("expected status 'active', got '%v'", data["status"])
		}
	})

	t.Run("cannot start pending", func(t *testing.T) {
		if err := NormalizeMemberCreate(ctx, map[string]any{"customer_id": "cust_123", "status": "pending"}); err == nil {
			t.Fatal("expected a member created as pending to fail")
		}
	})

	t.Run("invalid status", func(t *testing.T) {
		data := map[string]any{
			"customer_id": "cust_123",
			"status":      "deleted",
		}
		err := NormalizeMemberCreate(ctx, data)
		if err == nil {
			t.Error("expected error for invalid status, got nil")
		}
	})

	t.Run("defaults and non-empty optional fields", func(t *testing.T) {
		data := map[string]any{
			"customer_id":        " cust ",
			"membership_tier_id": " tier ",
			"member_number":      " M-1 ",
			"joined_at":          " 2026-06-01 ",
			"expires_at":         " 2027-06-01 ",
		}
		if err := NormalizeMemberCreate(ctx, data); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if data["customer_id"] != "cust" || data["membership_tier_id"] != "tier" || data["member_number"] != "M-1" || data["joined_at"] != "2026-06-01" || data["expires_at"] != "2027-06-01" || data["status"] != "active" {
			t.Fatalf("unexpected normalization: %+v", data)
		}
	})
}

func TestNormalizeMemberUpdate(t *testing.T) {
	ctx := context.Background()

	t.Run("nil payload", func(t *testing.T) {
		if err := NormalizeMemberUpdate(ctx, nil); err == nil {
			t.Error("expected error for nil payload")
		}
	})

	data := map[string]any{"status": "Suspended", "email": " Member@Example.COM "}
	err := NormalizeMemberUpdate(ctx, data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if data["status"] != "suspended" {
		t.Fatalf("expected suspended status, got %v", data["status"])
	}
	if data["email"] != "member@example.com" {
		t.Fatalf("expected email normalized, got %v", data["email"])
	}
	if _, ok := data["customer_id"]; ok {
		t.Fatal("expected customer_id not to be injected")
	}

	for name, tc := range map[string]struct {
		data    map[string]any
		wantErr bool
		check   func(t *testing.T, data map[string]any)
	}{
		"trim customer": {data: map[string]any{"customer_id": " cust "}, check: func(t *testing.T, data map[string]any) {
			if data["customer_id"] != "cust" {
				t.Fatalf("unexpected customer: %+v", data)
			}
		}},
		"empty customer": {data: map[string]any{"customer_id": " "}, wantErr: true},
		"empty status":   {data: map[string]any{"status": " "}, wantErr: true},
		"bad status":     {data: map[string]any{"status": "deleted"}, wantErr: true},
		"nullable fields": {data: map[string]any{
			"membership_tier_id": " ",
			"joined_at":          " 2026-06-01 ",
			"expires_at":         "",
			"member_number":      " M-2 ",
			"phone":              " +123 ",
			"name":               " Jane ",
		}, check: func(t *testing.T, data map[string]any) {
			if data["membership_tier_id"] != nil || data["joined_at"] != "2026-06-01" || data["expires_at"] != nil || data["member_number"] != "M-2" || data["phone"] != "+123" || data["name"] != "Jane" {
				t.Fatalf("unexpected nullable fields: %+v", data)
			}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			err := NormalizeMemberUpdate(ctx, tc.data)
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
			if tc.check != nil {
				tc.check(t, tc.data)
			}
		})
	}
}

func TestNormalizeMembershipTierCreate(t *testing.T) {
	ctx := context.Background()

	t.Run("nil payload", func(t *testing.T) {
		if err := NormalizeMembershipTierCreate(ctx, nil); err == nil {
			t.Error("expected error for nil payload")
		}
	})

	t.Run("missing name", func(t *testing.T) {
		data := map[string]any{
			"name": "",
		}
		err := NormalizeMembershipTierCreate(ctx, data)
		if err == nil {
			t.Error("expected error for missing name, got nil")
		}
	})

	t.Run("valid tier with normalization", func(t *testing.T) {
		data := map[string]any{
			"name":             " Gold Tier ",
			"tier_code":        " GOLD ",
			"points_required":  1000,
			"discount_percent": 15.5,
			"description":      " Gold member benefits ",
			"status":           "",
		}

		err := NormalizeMembershipTierCreate(ctx, data)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if data["name"] != "Gold Tier" {
			t.Errorf("expected name 'Gold Tier', got '%v'", data["name"])
		}
		if data["tier_code"] != "GOLD" {
			t.Errorf("expected tier_code 'GOLD', got '%v'", data["tier_code"])
		}
		if data["points_required"] != float64(1000) {
			t.Errorf("expected points_required 1000, got '%v'", data["points_required"])
		}
		if data["discount_percent"] != 15.5 {
			t.Errorf("expected discount_percent 15.5, got '%v'", data["discount_percent"])
		}
		if data["description"] != "Gold member benefits" {
			t.Errorf("expected description 'Gold member benefits', got '%v'", data["description"])
		}
		if data["status"] != "active" {
			t.Errorf("expected status 'active', got '%v'", data["status"])
		}
	})

	t.Run("negative points_required", func(t *testing.T) {
		data := map[string]any{
			"name":            "Gold",
			"points_required": -10,
		}
		err := NormalizeMembershipTierCreate(ctx, data)
		if err == nil {
			t.Error("expected error for negative points_required, got nil")
		}
	})

	t.Run("invalid discount_percent bounds", func(t *testing.T) {
		t.Run("negative", func(t *testing.T) {
			data := map[string]any{
				"name":             "Gold",
				"discount_percent": -1.5,
			}
			err := NormalizeMembershipTierCreate(ctx, data)
			if err == nil {
				t.Error("expected error for negative discount_percent, got nil")
			}
		})

		t.Run("above 100", func(t *testing.T) {
			data := map[string]any{
				"name":             "Gold",
				"discount_percent": 101,
			}
			err := NormalizeMembershipTierCreate(ctx, data)
			if err == nil {
				t.Error("expected error for discount_percent > 100, got nil")
			}
		})
	})

	t.Run("numeric strings and inactive status", func(t *testing.T) {
		data := map[string]any{
			"name":             " Silver ",
			"points_required":  json.Number("250"),
			"discount_percent": "5.5",
			"status":           "Inactive",
		}
		if err := NormalizeMembershipTierCreate(ctx, data); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if data["name"] != "Silver" || data["points_required"] != 250.0 || data["discount_percent"] != 5.5 || data["status"] != "inactive" {
			t.Fatalf("unexpected normalization: %+v", data)
		}
	})

	for name, data := range map[string]map[string]any{
		"bad points":   {"name": "Gold", "points_required": []string{"x"}},
		"bad discount": {"name": "Gold", "discount_percent": []string{"x"}},
		"bad status":   {"name": "Gold", "status": "deleted"},
	} {
		t.Run(name, func(t *testing.T) {
			if err := NormalizeMembershipTierCreate(ctx, data); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestNormalizeMembershipTierUpdate(t *testing.T) {
	ctx := context.Background()

	t.Run("nil payload", func(t *testing.T) {
		if err := NormalizeMembershipTierUpdate(ctx, nil); err == nil {
			t.Error("expected error for nil payload")
		}
	})

	data := map[string]any{"status": "Inactive", "discount_percent": "12.5"}
	err := NormalizeMembershipTierUpdate(ctx, data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if data["status"] != "inactive" {
		t.Fatalf("expected inactive status, got %v", data["status"])
	}
	if data["discount_percent"] != 12.5 {
		t.Fatalf("expected discount normalized, got %T:%v", data["discount_percent"], data["discount_percent"])
	}
	if _, ok := data["name"]; ok {
		t.Fatal("expected name not to be injected")
	}

	for name, tc := range map[string]struct {
		data    map[string]any
		wantErr bool
		check   func(t *testing.T, data map[string]any)
	}{
		"trim fields": {data: map[string]any{"name": " Tier ", "tier_code": " T ", "description": " Desc "}, check: func(t *testing.T, data map[string]any) {
			if data["name"] != "Tier" || data["tier_code"] != "T" || data["description"] != "Desc" {
				t.Fatalf("unexpected normalization: %+v", data)
			}
		}},
		"empty name":        {data: map[string]any{"name": " "}, wantErr: true},
		"bad points":        {data: map[string]any{"points_required": []string{"x"}}, wantErr: true},
		"negative points":   {data: map[string]any{"points_required": -1}, wantErr: true},
		"bad discount":      {data: map[string]any{"discount_percent": []string{"x"}}, wantErr: true},
		"negative discount": {data: map[string]any{"discount_percent": -1}, wantErr: true},
		"high discount":     {data: map[string]any{"discount_percent": 101}, wantErr: true},
		"empty status":      {data: map[string]any{"status": " "}, wantErr: true},
		"bad status":        {data: map[string]any{"status": "deleted"}, wantErr: true},
		"nullable strings": {data: map[string]any{"tier_code": " ", "description": ""}, check: func(t *testing.T, data map[string]any) {
			if data["tier_code"] != nil || data["description"] != nil {
				t.Fatalf("unexpected null normalization: %+v", data)
			}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			err := NormalizeMembershipTierUpdate(ctx, tc.data)
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
			if tc.check != nil {
				tc.check(t, tc.data)
			}
		})
	}
}
