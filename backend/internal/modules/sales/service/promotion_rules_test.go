package service

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// promotionRuleFixture is a shop with a 10% promotion for everybody, a 5 off
// promotion behind the code VIP5, and a customer in the group VIP.
func promotionRuleFixture(t *testing.T) (*DefaultService, context.Context, *testutil.MockEntityRepository) {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "name": "Desk lamp", "sku": "LAMP", "price": 50.0})
	repo.Seed("CustomerGroup", map[string]any{"id": "g1", "tenant_id": "t1", "company_id": "c1", "name": "VIP"})
	repo.Seed("Customer", map[string]any{"id": "cust-1", "tenant_id": "t1", "company_id": "c1", "customer_group_id": "g1"})
	for _, promotion := range []map[string]any{
		{"id": "auto", "name": "Spring", "promotion_type": "percentage", "discount_value": 10.0, "stackable": true},
		{"id": "coded", "name": "Members", "promotion_type": "fixed_amount", "discount_value": 5.0, "stackable": true, "requires_coupon_code": true, "coupon_code": "VIP5"},
	} {
		promotion["tenant_id"], promotion["company_id"], promotion["status"], promotion["applies_to"] = "t1", "c1", "active", "all"
		repo.Seed("Promotion", promotion)
	}
	svc := &DefaultService{promos: newTestPromotionEngine(repo)}
	return svc, tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"}), repo
}

func (s *DefaultService) previewLamps(t *testing.T, ctx context.Context, channel string, codes ...string) *types.ApplyPromotionsResponse {
	t.Helper()
	out, err := s.promos.ApplyPromotions(ctx, types.ApplyPromotionsRequest{
		CustomerID: "cust-1", Channel: channel, Coupons: codes, Items: []types.LineItemDTO{{ProductID: "p1", Quantity: 2}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func (s *DefaultService) claimOnLamps(ctx context.Context, repo *testutil.MockEntityRepository, p saleParams, claims string) (float64, error) {
	p.TenantID, p.CompanyID, p.Currency, p.CustomerID, p.AppliedPromos = "t1", "c1", "USD", "cust-1", []byte(claims)
	total, _, _, err := s.verifySaleAppliedPromotions(ctx, crud.NewCRUDPort(repo), p, []types.SaleItem{{ProductID: "p1", UnitPrice: 50, Quantity: 2}})
	return total, err
}

func appliedIDs(out *types.ApplyPromotionsResponse) string {
	var ids []string
	for _, p := range out.AppliedPromotions {
		ids = append(ids, p.PromotionID)
	}
	return strings.Join(ids, " ")
}

// wantRule checks which rule of the company a refusal names, "" for none.
func wantRule(t *testing.T, err error, want string) {
	t.Helper()
	var refusal *apperr.AppError
	if !errors.As(err, &refusal) {
		t.Fatalf("error = %v, want a refusal", err)
	}
	details, _ := refusal.Details.(map[string]any)
	if got, _ := details["rule"].(string); got != want {
		t.Fatalf("%q names the rule %q, want %q", err, got, want)
	}
}

func TestPromotionRule_IsToldAboutTheCart(t *testing.T) {
	svc, ctx, repo := promotionRuleFixture(t)
	yes := map[string]func(map[string]any) map[string]any{
		promotionsApplyLogicKey: always(map[string]any{"max_total_discount_pct": 50.0, "auto_apply": true}),
	}
	lamps := []any{map[string]any{"product_id": "p1", "variant_id": "", "quantity": 2.0, "unit_price": 50.0, "sku": "LAMP", "name": "Desk lamp"}}

	rules := publish(t, "company", yes)
	svc.previewLamps(t, ctx, "web", " vip5 ", "VIP5")
	want := map[string]any{
		"cart_total": 100.0, "channel": "web", "customer_group_id": "g1", "item_count": 1.0,
		"items": lamps, "coupons": []any{"VIP5"}, "customer_id": "cust-1", "customer_group": "VIP",
	}
	if got := rules.last(t, promotionsApplyLogicKey); !reflect.DeepEqual(got, want) {
		t.Fatalf("the preview told the rule %v, want %v", got, want)
	}

	// Checkout tells it the same, with the sale's own coupon and where the
	// sale was ordered.
	for channel, p := range map[string]saleParams{
		"pos": {CouponCode: "spring"},
		"web": {CouponCode: "spring", OnlineOrderID: "order-1"},
	} {
		if _, err := svc.claimOnLamps(ctx, repo, p, `[{"promotion_id":"coded","coupon_code":"VIP5"}]`); err != nil {
			t.Fatal(err)
		}
		want["channel"], want["coupons"] = channel, []any{"VIP5", "SPRING"}
		if got := rules.last(t, promotionsApplyLogicKey); !reflect.DeepEqual(got, want) {
			t.Fatalf("checkout told the rule %v, want %v", got, want)
		}
	}

	// The platform's table is asked what it always was: its row for the VIP
	// group would lower what such a group gets today.
	rules = publish(t, "platform", yes)
	svc.previewLamps(t, ctx, "", "VIP5")
	want = map[string]any{"cart_total": 100.0, "channel": "pos", "customer_group_id": "g1", "item_count": 1.0}
	if got := rules.last(t, promotionsApplyLogicKey); !reflect.DeepEqual(got, want) {
		t.Fatalf("the platform's table was told %v, want %v", got, want)
	}
}

func TestPromotionRule_LeavesTheCouponThatWasEntered(t *testing.T) {
	const notAutomatic = "not applied automatically"
	svc, ctx, repo := promotionRuleFixture(t)
	if got := appliedIDs(svc.previewLamps(t, ctx, "pos", "VIP5")); got != "auto coded" && got != "coded auto" {
		t.Fatalf("without a rule the cart gets %q, want both", got)
	}

	publish(t, "company", map[string]func(map[string]any) map[string]any{
		promotionsApplyLogicKey: always(map[string]any{"max_total_discount_pct": 4.0, "auto_apply": false}),
	})
	out := svc.previewLamps(t, ctx, "pos", "VIP5")
	if appliedIDs(out) != "coded" || out.TotalDiscount.InexactFloat64() != 4 || !strings.Contains(out.Rejected["auto"], notAutomatic) {
		t.Fatalf("with the coupon the cart gets %q, %v off, and %v", appliedIDs(out), out.TotalDiscount, out.Rejected)
	}
	if out = svc.previewLamps(t, ctx, "pos"); appliedIDs(out) != "" || out.Rejected["coded"] != "promotion requires its coupon code" {
		t.Fatalf("without a coupon the cart gets %q and %v", appliedIDs(out), out.Rejected)
	}

	if off, err := svc.claimOnLamps(ctx, repo, saleParams{}, `[{"promotion_id":"coded","coupon_code":"vip5"}]`); err != nil || off != 4 {
		t.Fatalf("checkout took %v off, %v", off, err)
	}
	for _, claim := range []string{`[{"promotion_id":"auto"}]`, `[{"promotion_id":"auto","coupon_code":"MADE-UP"}]`} {
		_, err := svc.claimOnLamps(ctx, repo, saleParams{}, claim)
		wantRefusal(t, err, `promotion "Spring" cannot be applied: promotions are `+notAutomatic)
		wantRule(t, err, promotionsApplyLogicKey)
	}

	// The platform's table turns promotions off for a cart too small for any:
	// a code still comes to nothing there, without stopping the sale.
	publish(t, "platform", map[string]func(map[string]any) map[string]any{
		promotionsApplyLogicKey: always(map[string]any{"max_total_discount_pct": 0.0, "auto_apply": false}),
	})
	if out = svc.previewLamps(t, ctx, "pos", "VIP5"); appliedIDs(out) != "" {
		t.Fatalf("the platform's table gives %q", appliedIDs(out))
	}
	if off, err := svc.claimOnLamps(ctx, repo, saleParams{}, `[{"promotion_id":"auto","coupon_code":"MADE-UP"}]`); err != nil || off != 0 {
		t.Fatalf("checkout took %v off, %v", off, err)
	}
}

func TestStackingRule_KnowsWhatMayBeCombinedAndSaysWhy(t *testing.T) {
	const both = `[{"promotion_id":"auto"},{"promotion_id":"coded","coupon_code":"VIP5"}]`
	const generic = "promotion cannot be combined with the other promotions on this cart"
	answer := func(allowed bool, reason string) map[string]func(map[string]any) map[string]any {
		return map[string]func(map[string]any) map[string]any{
			promotionsStackPolicyLogicKey: always(map[string]any{"allowed": allowed, "rejection_reason": reason}),
		}
	}
	t.Run("a cart that may be combined", func(t *testing.T) {
		svc, ctx, repo := promotionRuleFixture(t)
		rules := publish(t, "company", answer(false, "One offer at a time."))
		out := svc.previewLamps(t, ctx, "pos", "VIP5")
		left := []types.PromotionLeftOut{{PromotionID: "coded", PromotionName: "Members", Reason: "One offer at a time"}}
		if appliedIDs(out) != "auto" || out.Rejected["coded"] != "One offer at a time" || !reflect.DeepEqual(out.LeftOut, left) {
			t.Fatalf("the cart gets %q, %v, left out %v", appliedIDs(out), out.Rejected, out.LeftOut)
		}
		if got := rules.last(t, promotionsStackPolicyLogicKey)["combination"]; got != promotionsCombinable {
			t.Fatalf("combination = %v", got)
		}
		_, err := svc.claimOnLamps(ctx, repo, saleParams{}, both)
		wantRefusal(t, err, `promotion "Members" cannot be applied: One offer at a time; remove it`)
		wantRule(t, err, promotionsStackPolicyLogicKey)
	})

	t.Run("a cart with one that stands alone", func(t *testing.T) {
		svc, ctx, repo := promotionRuleFixture(t)
		if _, err := repo.Update(ctx, "Promotion", "coded", map[string]any{"stackable": false}); err != nil {
			t.Fatal(err)
		}
		// Without a rule the best one is kept, and nobody is told more.
		out := svc.previewLamps(t, ctx, "pos", "VIP5")
		if appliedIDs(out) != "auto" || out.Rejected["coded"] != generic || out.LeftOut != nil {
			t.Fatalf("without a rule the cart gets %q, %v, left out %v", appliedIDs(out), out.Rejected, out.LeftOut)
		}
		_, err := svc.claimOnLamps(ctx, repo, saleParams{}, both)
		wantRefusal(t, err, generic)
		wantRule(t, err, "")

		// A rule that does not speak of it is not asked, as before.
		rules := publish(t, "company", answer(true, ""))
		if out = svc.previewLamps(t, ctx, "pos", "VIP5"); appliedIDs(out) != "auto" || len(rules.asked[promotionsStackPolicyLogicKey]) != 0 {
			t.Fatalf("the cart gets %q, asked %v", appliedIDs(out), rules.asked)
		}
		// One that names it decides, both ways.
		rules.texts = map[string][]string{promotionsStackPolicyLogicKey: {promotionsNotCombinable}}
		if out = svc.previewLamps(t, ctx, "pos", "VIP5"); len(out.AppliedPromotions) != 2 || out.TotalDiscount.InexactFloat64() != 15 {
			t.Fatalf("allowed, the cart gets %q", appliedIDs(out))
		}
		if got := rules.last(t, promotionsStackPolicyLogicKey)["combination"]; got != promotionsNotCombinable {
			t.Fatalf("combination = %v", got)
		}
		rules.rules = answer(false, "")
		out = svc.previewLamps(t, ctx, "pos", "VIP5")
		if appliedIDs(out) != "auto" || len(out.LeftOut) != 1 || out.LeftOut[0].Reason != generic {
			t.Fatalf("refused, the cart gets %q, left out %v", appliedIDs(out), out.LeftOut)
		}
		// A rule that cannot run combines nothing.
		rules.rules = map[string]func(map[string]any) map[string]any{promotionsStackPolicyLogicKey: always(nil)}
		if out = svc.previewLamps(t, ctx, "pos", "VIP5"); appliedIDs(out) != "auto" {
			t.Fatalf("with a rule that fails the cart gets %q", appliedIDs(out))
		}
	})
}
