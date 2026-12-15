package loyalty_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

func TestGenericWriteKeepsRewardRedemptionOnTheAction(t *testing.T) {
	if err := entitypolicy.PrepareGenericCreate("LoyaltyReward", map[string]any{"name": "Coffee"}); err != nil {
		t.Fatalf("creating a reward without a status: %v", err)
	}
	if err := entitypolicy.PrepareGenericCreate("LoyaltyReward", map[string]any{"status": "available"}); err != nil {
		t.Fatalf("creating an available reward: %v", err)
	}
	for _, status := range []string{"redeemed", "expired", "cancelled", "active", "used"} {
		if err := entitypolicy.PrepareGenericCreate("LoyaltyReward", map[string]any{"status": status}); err == nil {
			t.Fatalf("expected a reward created as %s to fail", status)
		}
	}
	available := map[string]any{"status": "available"}
	for _, status := range []string{"expired", "cancelled"} {
		if err := entitypolicy.PrepareGenericUpdate("LoyaltyReward", available, map[string]any{"status": status}); err != nil {
			t.Fatalf("expiring or cancelling a reward as %s: %v", status, err)
		}
	}
	if err := entitypolicy.PrepareGenericUpdate("LoyaltyReward", available, map[string]any{"status": "redeemed"}); err == nil {
		t.Fatal("expected redeeming by a direct update to fail")
	}
	redeemed := map[string]any{"status": "redeemed"}
	if err := entitypolicy.PrepareGenericUpdate("LoyaltyReward", redeemed, map[string]any{"status": "redeemed", "description": "note"}); err != nil {
		t.Fatalf("keeping a redeemed reward: %v", err)
	}
	if err := entitypolicy.PrepareGenericUpdate("LoyaltyReward", redeemed, map[string]any{"status": "available"}); err == nil {
		t.Fatal("expected a redeemed reward to stay redeemed")
	}
}
