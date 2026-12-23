package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/billing/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// A tenant is only offered what checkout can sell: a plan with no Stripe price
// is left out, and a cycle with no Stripe price carries no price.
func TestListPlans_OffersOnlySellableCycles(t *testing.T) {
	repo := &webhookRepoStub{plans: []types.Plan{
		{Code: "draft", Name: "Draft", PriceMonthlyCents: 900, IsActive: true},
		{Code: "monthly", Name: "Monthly", PriceMonthlyCents: 1900, PriceYearlyCents: 19000, StripePriceMonthly: "price_m", IsActive: true},
		{Code: "both", Name: "Both", PriceMonthlyCents: 2900, PriceYearlyCents: 29000, StripePriceMonthly: "price_bm", StripePriceYearly: "price_by", IsActive: true},
	}}
	plans, err := NewService(repo, nil).ListPlans(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) != 2 || plans[0].Code != "monthly" || plans[1].Code != "both" {
		t.Fatalf("plans = %+v, want monthly and both", plans)
	}
	if plans[0].PriceMonthlyCents != 1900 || plans[0].PriceYearlyCents != 0 {
		t.Fatalf("monthly-only plan prices = %d/%d, want 1900/0", plans[0].PriceMonthlyCents, plans[0].PriceYearlyCents)
	}
	if plans[1].PriceMonthlyCents != 2900 || plans[1].PriceYearlyCents != 29000 {
		t.Fatalf("plan sold on both cycles prices = %d/%d", plans[1].PriceMonthlyCents, plans[1].PriceYearlyCents)
	}
	for _, p := range plans {
		if p.StripePriceMonthly != "" || p.StripePriceYearly != "" {
			t.Fatalf("plan %s leaks Stripe price ids", p.Code)
		}
	}
}

// planCatalogStub is an in-memory plan catalog.
type planCatalogStub struct {
	types.Repository
	plans map[string]types.Plan
}

func (r *planCatalogStub) GetPlan(_ context.Context, code string) (*types.Plan, error) {
	if p, ok := r.plans[code]; ok {
		return &p, nil
	}
	return nil, nil
}

func (r *planCatalogStub) InsertPlan(_ context.Context, p types.Plan) (bool, error) {
	if _, taken := r.plans[p.Code]; taken {
		return false, nil
	}
	r.plans[p.Code] = p
	return true, nil
}

func (r *planCatalogStub) UpdatePlan(_ context.Context, p types.Plan) (bool, error) {
	if _, found := r.plans[p.Code]; !found {
		return false, nil
	}
	r.plans[p.Code] = p
	return true, nil
}

func (*planCatalogStub) UnknownModuleCodes(context.Context, []string) ([]string, error) {
	return nil, nil
}

// "New plan" with a code already in the catalog must not replace that plan;
// saving an existing plan still does.
func TestCreatePlan_RefusesAnExistingCode(t *testing.T) {
	live := types.Plan{Code: "pro", Name: "Pro", Currency: "usd", PriceMonthlyCents: 1900, StripePriceMonthly: "price_live", IsActive: true}
	repo := &planCatalogStub{plans: map[string]types.Plan{"pro": live}}
	svc := NewService(repo, nil)
	ctx := context.Background()

	if _, err := svc.CreatePlan(ctx, types.Plan{Code: " PRO ", Name: "Pro again", PriceMonthlyCents: 100}); !apperr.IsConflict(err) {
		t.Fatalf("create with a taken code: want conflict, got %v", err)
	}
	if got := repo.plans["pro"]; got.Name != "Pro" || got.PriceMonthlyCents != 1900 || got.StripePriceMonthly != "price_live" {
		t.Fatalf("the live plan was replaced: %+v", got)
	}
	if _, err := svc.CreatePlan(ctx, types.Plan{Code: "x", Name: "Bad code"}); !apperr.IsBadRequest(err) {
		t.Fatalf("create with an invalid code: want a validation error, got %v", err)
	}
	created, err := svc.CreatePlan(ctx, types.Plan{Code: "Starter", Name: " Starter "})
	if err != nil || created == nil || created.Code != "starter" || created.Name != "Starter" || created.Currency != "usd" {
		t.Fatalf("create = %+v err=%v", created, err)
	}
	saved, err := svc.SavePlan(ctx, types.Plan{Code: "pro", Name: "Pro", PriceMonthlyCents: 2500})
	if err != nil || saved.PriceMonthlyCents != 2500 {
		t.Fatalf("save an existing plan = %+v err=%v", saved, err)
	}
	// An edit of a code that names no plan (a typo, a deleted plan) adds nothing.
	if _, err := svc.SavePlan(ctx, types.Plan{Code: "prp", Name: "Pro", PriceMonthlyCents: 2500}); !apperr.IsNotFound(err) {
		t.Fatalf("save of a missing code: want not found, got %v", err)
	}
	if _, added := repo.plans["prp"]; added {
		t.Fatal("saving a missing code created a plan")
	}
}

// A limit is a count of at least one; none at all is no limit, which is what a
// plan saved without one has.
func TestSavePlan_Limits(t *testing.T) {
	repo := &planCatalogStub{plans: map[string]types.Plan{"pro": {Code: "pro", Name: "Pro"}}}
	svc := NewService(repo, nil)
	ctx := context.Background()
	three, none, huge := 3, 0, maxPlanLimit+1

	saved, err := svc.SavePlan(ctx, types.Plan{Code: "pro", Name: "Pro", PeopleLimit: &three})
	if err != nil || saved.PeopleLimit == nil || *saved.PeopleLimit != 3 || saved.CompanyLimit != nil || saved.TillLimit != nil {
		t.Fatalf("plan for three people = %+v err=%v", saved, err)
	}
	for _, p := range []types.Plan{{PeopleLimit: &none}, {CompanyLimit: &none}, {TillLimit: &huge}} {
		p.Code, p.Name = "pro", "Pro"
		if _, err := svc.SavePlan(ctx, p); apperr.HTTPStatus(err) != 422 {
			t.Fatalf("limits %+v: want a validation error, got %v", p, err)
		}
	}
}
