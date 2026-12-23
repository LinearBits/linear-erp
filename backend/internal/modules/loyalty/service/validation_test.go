package service

import (
	"context"
	"encoding/json"
	"math"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
)

func TestNormalizeLoyaltyAccountCreate(t *testing.T) {
	ctx := context.Background()

	t.Run("valid fields", func(t *testing.T) {
		data := map[string]any{
			"customer_id":    "cust-123",
			"total_points":   0,
			"total_earned":   "0",
			"total_redeemed": nil,
			"status":         "Active",
			"tier":           "Gold",
			"tier_id":        "tier-gold",
			"joined_at":      "2026-06-22T00:00:00Z",
		}
		err := NormalizeLoyaltyAccountCreate(ctx, data)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if data["customer_id"] != "cust-123" {
			t.Errorf("expected customer_id to be cust-123, got %v", data["customer_id"])
		}
		for _, field := range []string{"total_points", "total_earned", "total_redeemed"} {
			if data[field] != float64(0) {
				t.Errorf("expected %s to be 0, got %v", field, data[field])
			}
		}
		if data["status"] != "active" {
			t.Errorf("expected status to be active, got %v", data["status"])
		}
		if data["tier"] != "Gold" {
			t.Errorf("expected tier to be Gold, got %v", data["tier"])
		}
		if data["tier_id"] != "tier-gold" {
			t.Errorf("expected tier_id to be tier-gold, got %v", data["tier_id"])
		}
	})

	t.Run("defaults and empty optional normalizations", func(t *testing.T) {
		data := map[string]any{
			"customer_id": "cust-456",
			"tier_id":     "",
			"joined_at":   "   ",
		}
		err := NormalizeLoyaltyAccountCreate(ctx, data)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if data["status"] != "active" {
			t.Errorf("expected status to default to active, got %v", data["status"])
		}
		if data["total_points"] != float64(0) {
			t.Errorf("expected total_points to default to 0, got %v", data["total_points"])
		}
		if data["tier_id"] != nil {
			t.Errorf("expected empty tier_id to be normalized to nil, got %v", data["tier_id"])
		}
		if data["joined_at"] != nil {
			t.Errorf("expected empty joined_at to be normalized to nil, got %v", data["joined_at"])
		}
	})

	t.Run("missing customer_id", func(t *testing.T) {
		data := map[string]any{
			"status": "active",
		}
		err := NormalizeLoyaltyAccountCreate(ctx, data)
		if err == nil {
			t.Fatal("expected error due to missing customer_id, got none")
		}
	})

	t.Run("negative numbers check", func(t *testing.T) {
		data := map[string]any{
			"customer_id":  "cust-123",
			"total_points": -10.0,
		}
		err := NormalizeLoyaltyAccountCreate(ctx, data)
		if err == nil {
			t.Fatal("expected error due to negative total_points, got none")
		}
	})

	t.Run("invalid status check", func(t *testing.T) {
		data := map[string]any{
			"customer_id": "cust-123",
			"status":      "invalid_status",
		}
		err := NormalizeLoyaltyAccountCreate(ctx, data)
		if err == nil {
			t.Fatal("expected error due to invalid status, got none")
		}
	})
}

func TestNormalizeLoyaltyAccountUpdate(t *testing.T) {
	ctx := context.Background()

	data := map[string]any{"status": "Suspended"}
	err := NormalizeLoyaltyAccountUpdate(ctx, data)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if data["status"] != "suspended" {
		t.Fatalf("expected suspended status, got %v", data["status"])
	}
	if _, ok := data["customer_id"]; ok {
		t.Fatal("expected customer_id not to be injected")
	}

	for name, data := range map[string]map[string]any{
		"empty customer":       {"customer_id": " "},
		"balance points":       {"total_points": 25.5},
		"balance earned":       {"total_earned": 1},
		"balance redeemed":     {"total_redeemed": 1},
		"empty status":         {"status": " "},
		"unsupported status":   {"status": "closed"},
		"nullable tier fields": {"tier_id": " ", "joined_at": "2026-06-01"},
	} {
		t.Run(name, func(t *testing.T) {
			err := NormalizeLoyaltyAccountUpdate(ctx, data)
			if name == "nullable tier fields" {
				if err != nil {
					t.Fatalf("expected nil error, got %v", err)
				}
				if data["tier_id"] != nil || data["joined_at"] != "2026-06-01" {
					t.Fatalf("unexpected nullable normalization: %+v", data)
				}
				return
			}
			if err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestNormalizeLoyaltyRewardCreateAndUpdate(t *testing.T) {
	ctx := context.Background()

	create := map[string]any{"name": " Reward ", "points_cost": json.Number("12.5"), "status": "available"}
	if err := NormalizeLoyaltyRewardCreate(ctx, create); err != nil {
		t.Fatalf("create reward: %v", err)
	}
	if create["name"] != "Reward" || create["points_cost"] != 12.5 || create["status"] != "available" {
		t.Fatalf("unexpected create normalization: %+v", create)
	}
	if _, ok := create["redeemed_at"]; ok {
		t.Fatalf("a new reward must not carry redeemed_at: %+v", create)
	}

	alreadyRedeemed := map[string]any{"name": "Reward", "status": "Redeemed"}
	if err := NormalizeLoyaltyRewardCreate(ctx, alreadyRedeemed); err == nil {
		t.Fatal("a reward cannot be created already redeemed")
	}

	defaulted := map[string]any{"name": "Default"}
	if err := NormalizeLoyaltyRewardCreate(ctx, defaulted); err != nil {
		t.Fatalf("default reward: %v", err)
	}
	if defaulted["status"] != "available" {
		t.Fatalf("expected available default, got %+v", defaulted)
	}

	update := map[string]any{"name": " Updated ", "points_cost": "7", "status": "Expired"}
	if err := NormalizeLoyaltyRewardUpdate(ctx, update); err != nil {
		t.Fatalf("update reward: %v", err)
	}
	if update["name"] != "Updated" || update["points_cost"] != 7.0 || update["status"] != "expired" {
		t.Fatalf("unexpected update normalization: %+v", update)
	}
}

func TestNormalizeLoyaltyRewardErrors(t *testing.T) {
	ctx := context.Background()

	for name, tc := range map[string]struct {
		create bool
		data   map[string]any
	}{
		"create empty name":    {create: true, data: map[string]any{"name": " "}},
		"create bad cost":      {create: true, data: map[string]any{"name": "R", "points_cost": "bad"}},
		"create negative cost": {create: true, data: map[string]any{"name": "R", "points_cost": -1}},
		"create bad status":    {create: true, data: map[string]any{"name": "R", "status": "BAD"}},
		"update empty name":    {data: map[string]any{"name": " "}},
		"update bad cost":      {data: map[string]any{"points_cost": []string{"x"}}},
		"update negative cost": {data: map[string]any{"points_cost": -1}},
		"update empty status":  {data: map[string]any{"status": " "}},
		"update bad status":    {data: map[string]any{"status": "BAD"}},
	} {
		t.Run(name, func(t *testing.T) {
			var err error
			if tc.create {
				err = NormalizeLoyaltyRewardCreate(ctx, tc.data)
			} else {
				err = NormalizeLoyaltyRewardUpdate(ctx, tc.data)
			}
			if err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestGuardLoyaltyRewardUpdateKeepsRedemptionOnTheAction(t *testing.T) {
	ctx := context.Background()
	available := map[string]any{"status": "available"}
	redeem := map[string]any{"name": "Coffee", "status": "redeemed", "redeemed_at": "2026-09-29T00:00:00Z"}
	if err := GuardLoyaltyRewardUpdate(ctx, redeem, available); err == nil {
		t.Fatal("expected a generic redeem to fail")
	}

	echo := map[string]any{"name": " Coffee ", "status": "redeemed", "redeemed_at": "2026-09-29T00:00:00Z"}
	stored := map[string]any{"status": "redeemed", "redeemed_at": "2026-09-29T00:00:00Z"}
	if err := GuardLoyaltyRewardUpdate(ctx, echo, stored); err != nil {
		t.Fatalf("editing a redeemed reward: %v", err)
	}
	if echo["name"] != "Coffee" {
		t.Fatalf("expected the name to be trimmed, got %+v", echo)
	}

	expire := map[string]any{"status": "Expired"}
	if err := GuardLoyaltyRewardUpdate(ctx, expire, available); err != nil {
		t.Fatalf("expiring a reward: %v", err)
	}
	if expire["status"] != "expired" {
		t.Fatalf("expected expired, got %+v", expire)
	}

	stamp := map[string]any{"status": "available", "redeemed_at": "2026-09-29T00:00:00Z"}
	if err := GuardLoyaltyRewardUpdate(ctx, stamp, available); err == nil {
		t.Fatal("expected a generic redeemed_at stamp to fail")
	}

	viaAction := map[string]any{"status": "redeemed", "redeemed_at": "2026-09-29T00:00:00Z"}
	if err := GuardLoyaltyRewardUpdate(crud.WithLifecyclePersist(ctx), viaAction, available); err != nil {
		t.Fatalf("redeemReward persist: %v", err)
	}
}

func TestNormalizeLoyaltyAccountCreateRejectsOpeningBalances(t *testing.T) {
	for _, field := range []string{"total_points", "total_earned", "total_redeemed"} {
		t.Run(field, func(t *testing.T) {
			data := map[string]any{"customer_id": "cust-1", field: 500.0}
			if err := NormalizeLoyaltyAccountCreate(context.Background(), data); err == nil {
				t.Fatalf("expected %s=500 to be rejected", field)
			}
		})
	}
}

func TestNormalizeLoyaltyAccountUpdateAgainstStored(t *testing.T) {
	stored := map[string]any{"id": "acc-1", "customer_id": "cust-1", "total_points": "120.5000", "total_earned": 200.0, "total_redeemed": 79.5}
	load := func(context.Context) (map[string]any, error) { return stored, nil }
	tests := []struct {
		name    string
		patch   map[string]any
		wantErr bool
		wantOut map[string]any
	}{
		{"form echo of unchanged values is dropped", map[string]any{"customer_id": "cust-1", "total_points": 120.5, "total_earned": 200, "total_redeemed": "79.5", "tier": " Gold "},
			false, map[string]any{"tier": "Gold"}},
		{"balance change rejected", map[string]any{"total_points": 1000.0}, true, nil},
		{"customer change rejected", map[string]any{"customer_id": "cust-2"}, true, nil},
		{"no protected fields skips the lookup", map[string]any{"status": "inactive"}, false, map[string]any{"status": "inactive"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := NormalizeLoyaltyAccountUpdateAgainstStored(context.Background(), tt.patch, load)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if len(tt.patch) != len(tt.wantOut) {
				t.Fatalf("patch = %v, want %v", tt.patch, tt.wantOut)
			}
			for k, v := range tt.wantOut {
				if tt.patch[k] != v {
					t.Fatalf("patch[%s] = %v, want %v", k, tt.patch[k], v)
				}
			}
		})
	}
}

func TestNormalizeLoyaltyProgramCreate(t *testing.T) {
	ctx := context.Background()
	blank := map[string]any{"name": " Rewards "}
	if err := NormalizeLoyaltyProgramCreate(ctx, blank); err != nil {
		t.Fatal(err)
	}
	if blank["name"] != "Rewards" || blank["status"] != "active" || blank["is_active"] != true {
		t.Fatalf("blank create = %#v", blank)
	}
	draft := map[string]any{"name": "Soon", "status": "Draft"}
	if err := NormalizeLoyaltyProgramCreate(ctx, draft); err != nil {
		t.Fatal(err)
	}
	if draft["status"] != "draft" || draft["is_active"] != false {
		t.Fatalf("draft create = %#v", draft)
	}
	if err := NormalizeLoyaltyProgramCreate(ctx, map[string]any{"name": "Old", "status": "archived"}); err == nil {
		t.Fatal("expected archived to be rejected")
	}
	if err := NormalizeLoyaltyProgramCreate(ctx, map[string]any{"status": "active"}); err == nil {
		t.Fatal("expected a missing name to be rejected")
	}
}

func TestNormalizeLoyaltyProgramUpdate(t *testing.T) {
	ctx := context.Background()
	inactive := map[string]any{"status": "Inactive", "is_active": true}
	if err := NormalizeLoyaltyProgramUpdate(ctx, inactive); err != nil {
		t.Fatal(err)
	}
	if inactive["status"] != "inactive" || inactive["is_active"] != false {
		t.Fatalf("inactive update = %#v", inactive)
	}
	rates := map[string]any{"points_per_unit": 1.5, "is_active": false}
	if err := NormalizeLoyaltyProgramUpdate(ctx, rates); err != nil {
		t.Fatal(err)
	}
	if _, ok := rates["is_active"]; ok || rates["points_per_unit"] != 1.5 {
		t.Fatalf("status-less update = %#v", rates)
	}
	if err := NormalizeLoyaltyProgramUpdate(ctx, map[string]any{"status": "archived"}); err == nil {
		t.Fatal("expected archived to be rejected")
	}
	for _, data := range []map[string]any{
		{"points_per_unit": -1},
		{"redemption_rate": math.Inf(1)},
		{"points_per_unit": "bad"},
		{"welcome_points": -5},
	} {
		if err := NormalizeLoyaltyProgramUpdate(ctx, data); err == nil {
			t.Fatalf("expected invalid program rate to be rejected: %#v", data)
		}
	}
}
