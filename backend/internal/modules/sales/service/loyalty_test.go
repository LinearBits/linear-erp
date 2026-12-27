package service

import (
	"context"
	"fmt"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The till's preview is the loyalty module's quote: the response carries
// what QuoteEarn returned, for the customer in the caller's company.
func TestCalculateLoyaltyPoints_QuotesTheLoyaltyModule(t *testing.T) {
	quotes := &quoteRecorder{quote: plugincaps.LoyaltyEarnQuote{Points: 50, Rate: 2, Multiplier: 1, Tier: "bronze", Balance: 10}}
	svc := &DefaultService{loyaltyPoints: quotes}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	out, err := svc.CalculateLoyaltyPoints(ctx, types.CalculateLoyaltyPointsRequest{CustomerID: "cust-x", Amount: decimal.NewFromFloat(25)})
	if err != nil {
		t.Fatal(err)
	}
	if !out.PointsEarned.Equal(decimal.NewFromFloat(50)) || !out.NewBalance.Equal(decimal.NewFromFloat(60)) || out.Tier != "bronze" {
		t.Fatalf("%+v", out)
	}
	if quotes.tenantID != "t1" || quotes.companyID != "c1" || quotes.customerID != "cust-x" || quotes.earnable != 25 {
		t.Fatalf("quoted %+v", quotes)
	}
	if _, err := svc.CalculateLoyaltyPoints(ctx, types.CalculateLoyaltyPointsRequest{Amount: decimal.NewFromFloat(10)}); err == nil {
		t.Fatal("expected validation error without a customer")
	}
}

// A customer-portal caller previews only their own points and tier.
func TestCalculateLoyaltyPoints_PortalCustomerSeesOnlyTheirOwn(t *testing.T) {
	svc := &DefaultService{loyaltyPoints: &quoteRecorder{}}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "customer", CustomerID: "cust-me"})
	if _, err := svc.CalculateLoyaltyPoints(ctx, types.CalculateLoyaltyPointsRequest{CustomerID: "cust-other", Amount: decimal.NewFromFloat(10)}); !apperr.IsForbidden(err) {
		t.Fatalf("another customer's preview: %v, want forbidden", err)
	}
	if _, err := svc.CalculateLoyaltyPoints(ctx, types.CalculateLoyaltyPointsRequest{CustomerID: "cust-me", Amount: decimal.NewFromFloat(10)}); err != nil {
		t.Fatalf("own preview: %v", err)
	}
}

// The rule about spending points holds a sale with its reason. When it gives no
// answer, the loyalty module decides as it takes the points.
func TestSpendingPoints_IsForTheRuleThenForTheLoyaltyModule(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("LoyaltyAccount", map[string]any{"id": "a1", "tenant_id": "t1", "company_id": "c1", "customer_id": "cust-1", "total_points": 800.0, "tier": "Gold"})
	sale := saleParams{TenantID: "t1", CompanyID: "c1", CustomerID: "cust-1", PaymentDetails: []byte(`{"loyalty":{"points_redeemed":200}}`)}
	spend := func(answer map[string]any) (map[string]any, error) {
		rules := publish(t, "company", map[string]func(map[string]any) map[string]any{loyaltyValidateRedemptionLogicKey: always(answer)})
		err := validateLoyaltyRedemption(ctx, crud.NewCRUDPort(repo), sale, 0.01)
		return rules.last(t, loyaltyValidateRedemptionLogicKey), err
	}
	asked, err := spend(map[string]any{"valid": false, "reason": "Spend at least 500 points"})
	wantRefusal(t, err, "Spend at least 500 points")
	wantRule(t, err, loyaltyValidateRedemptionLogicKey)
	if asked["points_balance"] != 800.0 || asked["redemption_value"] != 2.0 || asked["customer_tier"] != "gold" {
		t.Errorf("the rule is told %v", asked)
	}
	for _, answer := range []map[string]any{{"valid": true}, {}} {
		_, err = spend(answer)
		wantRefusal(t, err, "")
	}
}

type quoteRecorder struct {
	plugincaps.LoyaltyPointsPort
	quote                           plugincaps.LoyaltyEarnQuote
	tenantID, companyID, customerID string
	earnable                        float64
}

func (q *quoteRecorder) QuoteEarn(_ context.Context, tenantID, companyID, customerID string, earnable float64, _ string) (plugincaps.LoyaltyEarnQuote, error) {
	q.tenantID, q.companyID, q.customerID, q.earnable = tenantID, companyID, customerID, earnable
	return q.quote, nil
}

// Checkout values redeemed points at the rate of the sale's company program,
// not whichever tenant row comes first.
func TestCompanyRedemptionRate_UsesCompanyProgram(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("LoyaltyProgram", map[string]any{"id": "lp2", "tenant_id": "t1", "company_id": "c2", "status": "active", "redemption_rate": 1.0})
	repo.Seed("LoyaltyProgram", map[string]any{"id": "lp1", "tenant_id": "t1", "company_id": "c1", "status": "active", "redemption_rate": 0.05})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	rate, err := companyRedemptionRate(ctx, crud.NewCRUDPort(repo), "t1", "c1")
	if err != nil || rate != 0.05 {
		t.Fatalf("rate = %v, %v; want 0.05", rate, err)
	}
}

func TestLoyaltyProgramLookupBeyondFirstPage(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	for i := 0; i < 101; i++ {
		repo.Seed("LoyaltyProgram", map[string]any{
			"id": fmt.Sprintf("lp-%03d", i), "tenant_id": "t1", "company_id": "c2",
			"status": "active", "points_per_unit": 9.0, "redemption_rate": 0.9,
		})
	}
	for i := 0; i < 501; i++ {
		repo.Seed("LoyaltyProgram", map[string]any{
			"id": fmt.Sprintf("lp-c1-%03d", i), "tenant_id": "t1", "company_id": "c1",
			"status": "active", "points_per_unit": 0.0, "redemption_rate": 0.0,
		})
	}
	repo.Seed("LoyaltyProgram", map[string]any{
		"id": "lp-target", "tenant_id": "t1", "company_id": "c1",
		"status": "active", "points_per_unit": 3.0, "redemption_rate": 0.05,
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	port := crud.NewCRUDPort(repo)
	rate, err := companyRedemptionRate(ctx, port, "t1", "c1")
	if err != nil || rate != 0.05 {
		t.Fatalf("redemption rate beyond first page = %v, %v; want 0.05", rate, err)
	}
}

// A program switched off, or valued at 0 per point, stops redemptions: the
// rate is 0, not a default.
func TestLoyaltyRedemptionRate_NoValuedActiveProgramIsZero(t *testing.T) {
	ctx := context.Background()
	for name, program := range map[string]map[string]any{
		"inactive":    {"status": "inactive", "redemption_rate": 0.05},
		"zero valued": {"status": "active", "redemption_rate": 0.0},
	} {
		t.Run(name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			row := map[string]any{"id": "lp", "tenant_id": "t1", "company_id": "c1"}
			for k, v := range program {
				row[k] = v
			}
			repo.Seed("LoyaltyProgram", row)
			rate, err := companyRedemptionRate(ctx, crud.NewCRUDPort(repo), "t1", "c1")
			if err != nil || rate != 0 {
				t.Fatalf("rate = %v (%v), want 0", rate, err)
			}
		})
	}
}
