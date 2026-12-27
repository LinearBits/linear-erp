package service

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func (c *readCountingCRUD) total() int {
	n := 0
	for _, counts := range []map[string]int{c.gets, c.lists} {
		for _, count := range counts {
			n += count
		}
	}
	return n
}

// promotionPreviewFixture is a cart of n products for a customer with a B2B
// contract and one with a membership, previewed by an engine that prices lines
// as checkout does.
func promotionPreviewFixture(lines int) (*readCountingCRUD, *PromotionEngine, []types.LineItemDTO) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "EGP", "timezone": "Africa/Cairo"})
	repo.Seed("Customer",
		map[string]any{"id": "cust-b2b", "tenant_id": "t1", "company_id": "c1", "full_name": "Trade"},
		map[string]any{"id": "cust-member", "tenant_id": "t1", "company_id": "c1", "full_name": "Member"})
	repo.Seed("B2bContract", map[string]any{"id": "k1", "customer_id": "cust-b2b", "tier_id": "b2b-gold", "status": "active", "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("B2bTier", map[string]any{"id": "b2b-gold", "discount_percent": 20.0, "status": "active", "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("Member", map[string]any{"id": "m1", "customer_id": "cust-member", "membership_tier_id": "tier-gold", "status": "active", "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("MembershipTier", map[string]any{"id": "tier-gold", "discount_percent": 10.0, "status": "active", "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("Promotion", map[string]any{
		"id": "promo", "tenant_id": "t1", "company_id": "c1", "status": "active", "name": "Ten off spices",
		"promotion_type": "percentage", "discount_value": 10.0, "applies_to": "categories", "target_ids": []any{"spices"}, "category_ids": []any{"spices"},
	})
	items := make([]types.LineItemDTO, lines)
	for i := range items {
		id := fmt.Sprintf("p%d", i)
		repo.Seed("Product", map[string]any{"id": id, "tenant_id": "t1", "company_id": "c1", "price": 100.0, "category_id": "spices"})
		items[i] = types.LineItemDTO{ProductID: id, Quantity: 1}
	}
	counting := &readCountingCRUD{CRUDPort: crud.NewCRUDPort(repo), gets: map[string]int{}, lists: map[string]int{}}
	engine := NewPromotionEngine(counting, testPromotionsLookup{repo: counting}, plugincaps.NewCRUDCustomerLookup(counting))
	pricing := testPricingEngine(counting)
	engine.linePrice = func(ctx context.Context, req types.ResolvePriceRequest) (float64, error) {
		out, err := pricing.ResolvePrice(ctx, req)
		if err != nil {
			return 0, err
		}
		return out.FinalPrice.InexactFloat64(), nil
	}
	return counting, engine, items
}

// The till previews promotions after every change of the cart: the reads must
// not grow with its lines, and the price must stay the customer's.
func TestApplyPromotions_ReadsDoNotGrowWithTheCart(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	for _, tc := range []struct {
		customer string
		unit     float64
	}{{"", 100}, {"cust-b2b", 80}, {"cust-member", 90}} {
		var reads []int
		for _, lines := range []int{1, 20} {
			counting, engine, items := promotionPreviewFixture(lines)
			out, err := engine.ApplyPromotions(ctx, types.ApplyPromotionsRequest{Items: items, CustomerID: tc.customer, Channel: "pos"})
			if err != nil {
				t.Fatal(err)
			}
			if got, want := out.CartTotal.InexactFloat64(), tc.unit*float64(lines); got != want {
				t.Fatalf("customer %q, %d lines: cart total %v, want %v", tc.customer, lines, got, want)
			}
			t.Logf("customer %q, %d lines: %d reads (gets %v, lists %v)", tc.customer, lines, counting.total(), counting.gets, counting.lists)
			reads = append(reads, counting.total())
		}
		if reads[0] != reads[1] {
			t.Errorf("customer %q: %d reads for one line and %d for twenty; want the same", tc.customer, reads[0], reads[1])
		}
	}
}

type failingOnceCRUD struct {
	plugincaps.CRUDPort
	entity string
	failed bool
}

func (c *failingOnceCRUD) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if entity == c.entity && !c.failed {
		c.failed = true
		return nil, 0, errors.New("connection reset")
	}
	return c.CRUDPort.List(ctx, entity, filters, limit, offset)
}

// "No contract" is an answer worth keeping for the request; a failed read is
// not one: the next line asks again. Customers never share an answer.
func TestPricingRequestCache_CustomerRows(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{"id": "p1", "price": 100.0, "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("B2bContract", map[string]any{"id": "k1", "customer_id": "cust-b2b", "tier_id": "b2b-gold", "status": "active", "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("B2bTier", map[string]any{"id": "b2b-gold", "discount_percent": 20.0, "status": "active", "tenant_id": "t1", "company_id": "c1"})
	counting := &readCountingCRUD{
		CRUDPort: &failingOnceCRUD{CRUDPort: crud.NewCRUDPort(repo), entity: "B2bContract"},
		gets:     map[string]int{}, lists: map[string]int{},
	}
	engine := testPricingEngine(counting)
	ctx := withPricingRequestCache(tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"}))
	for i, step := range []struct {
		customer string
		price    float64
		reads    int
	}{
		{"cust-b2b", 0, 1}, // the read fails: no price without the discount, and it is not remembered
		{"cust-b2b", 80, 2},
		{"cust-b2b", 80, 2},
		{"cust-plain", 100, 3},
		{"cust-plain", 100, 3}, // no contract is remembered too
	} {
		out, err := engine.ResolvePrice(ctx, types.ResolvePriceRequest{ProductID: "p1", CustomerID: step.customer, Quantity: 1, Channel: "pos"})
		if step.price == 0 {
			if err == nil {
				t.Fatalf("step %d (%s): priced at %v without the contract", i, step.customer, out.FinalPrice)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if got := out.FinalPrice.InexactFloat64(); got != step.price || counting.lists["B2bContract"] != step.reads {
			t.Fatalf("step %d (%s): price %v after %d contract reads; want %v after %d", i, step.customer, got, counting.lists["B2bContract"], step.price, step.reads)
		}
	}
}
