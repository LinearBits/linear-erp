package features

import (
	"context"
	"errors"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func seedTwoCompanies(repo *testutil.MockEntityRepository) {
	repo.Seed("Company",
		map[string]any{"id": "c1", "tenant_id": "t1", "name": "One"},
		map[string]any{"id": "c2", "tenant_id": "t1", "name": "Two"},
		map[string]any{"id": "other", "tenant_id": "t2", "name": "Other tenant"},
	)
	repo.Seed("CompanySettings", map[string]any{
		"id": "c1-flags", "tenant_id": "t1", "company_id": "c1", "key": "feature_flags",
		"value": map[string]any{"pos_returns": false, "pos_gift_cards": true},
	})
}

func companyFlagValue(t *testing.T, repo *testutil.MockEntityRepository, companyID string) map[string]bool {
	t.Helper()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"})
	rows, _, err := repo.List(ctx, "CompanySettings", map[string]any{"company_id": companyID, "key": "feature_flags"}, 10, 0)
	if err != nil || len(rows) != 1 {
		t.Fatalf("feature_flags rows of %s = %d (err %v), want 1", companyID, len(rows), err)
	}
	return parseCompanyFlagMap(rows[0]["value"])
}

// A save writes the flags into every company of the tenant (one store, read by
// both the backend and the tenant app), keeps the flags it does not name, and
// is visible to the next read at once.
func TestService_SetFlags_WritesEveryCompanyAndInvalidatesReads(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTwoCompanies(repo)
	RegisterCompanyFlags(NewCompanyFlags(repo))
	t.Cleanup(func() { RegisterCompanyFlags(nil) })

	readCtx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if !LogicKeyEnabled(readCtx, "promotions.apply") {
		t.Fatal("advanced_promotions defaults to on")
	}

	svc := NewService(repo)
	operator := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "op"})
	if err := svc.SetFlags(operator, map[string]bool{"advanced_promotions": false, "pos_customer_display": true}); err != nil {
		t.Fatalf("SetFlags: %v", err)
	}
	company := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "op"})
	if err := svc.SetCompanyFlags(company, map[string]bool{"pos_hospitality_mode": true}); err != nil {
		t.Fatalf("SetCompanyFlags pos_hospitality_mode: %v", err)
	}
	if !NewCompanyFlags(repo).IsEnabled(readCtx, "pos_hospitality_mode") {
		t.Fatal("expected pos_hospitality_mode to be enabled after SetCompanyFlags")
	}

	c1 := companyFlagValue(t, repo, "c1")
	if c1["advanced_promotions"] || !c1["pos_customer_display"] || c1["pos_returns"] || !c1["pos_gift_cards"] {
		t.Fatalf("company c1 flags = %v, want the save merged into its row", c1)
	}
	c2 := companyFlagValue(t, repo, "c2")
	if c2["advanced_promotions"] || !c2["pos_customer_display"] {
		t.Fatalf("company c2 flags = %v, want a new row with the saved flags", c2)
	}
	if LogicKeyEnabled(readCtx, "promotions.apply") {
		t.Fatal("the cached read still serves the flag from before the save")
	}

	listed, err := svc.ListFlags(operator)
	if err != nil {
		t.Fatal(err)
	}
	if listed["advanced_promotions"] || !listed["pos_customer_display"] || !listed["logic_engine_pricing"] {
		t.Fatalf("ListFlags = %v", listed)
	}
	if _, retired := listed["hr_module"]; retired {
		t.Fatal("ListFlags lists a flag the app no longer has")
	}
}

func TestService_SetFlags_RefusesUnknownFlagsAndMissingTenant(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTwoCompanies(repo)
	svc := NewService(repo)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"})
	err := svc.SetFlags(ctx, map[string]bool{"automation_engine": true, "pos_returns": true})
	if !apperr.IsBadRequest(err) {
		t.Fatalf("unknown flag err = %v, want a validation error", err)
	}
	if got := companyFlagValue(t, repo, "c1"); got["pos_returns"] {
		t.Fatal("a refused save still wrote a flag")
	}

	if err := svc.SetFlags(context.Background(), map[string]bool{"pos_returns": true}); err == nil {
		t.Fatal("a save without a tenant must fail")
	}
	if _, err := svc.ListFlags(context.Background()); err == nil {
		t.Fatal("listing without a tenant must fail")
	}
}

func TestParseCompanyFlagMapVariants(t *testing.T) {
	got := parseCompanyFlagMap(map[string]any{"a": true, "b": "true", "c": float64(0), "d": "no"})
	if !got["a"] || !got["b"] || got["c"] || got["d"] {
		t.Fatalf("parseCompanyFlagMap = %v", got)
	}
	if parseCompanyFlagMap(nil) != nil {
		t.Fatal("nil value parses to nil")
	}
}

// A company owner switches their own pricing or promotion rules: only their
// company's row changes, the POS flags in it stay, and a platform-managed
// flag is refused.
func TestService_SetCompanyFlags_PatchesTheOwnersCompanyOnly(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTwoCompanies(repo)
	RegisterCompanyFlags(NewCompanyFlags(repo))
	t.Cleanup(func() { RegisterCompanyFlags(nil) })
	svc := NewService(repo)
	owner := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "owner"})

	if err := svc.SetCompanyFlags(owner, map[string]bool{"logic_engine_pricing": false}); err != nil {
		t.Fatalf("SetCompanyFlags: %v", err)
	}
	c1 := companyFlagValue(t, repo, "c1")
	if c1["logic_engine_pricing"] || c1["pos_returns"] || !c1["pos_gift_cards"] {
		t.Fatalf("c1 flags = %v, want pricing off and the POS flags kept", c1)
	}
	if LogicKeyEnabled(owner, "pricing.resolve") {
		t.Fatal("pricing rules still run after the owner switched them off")
	}
	other := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c2"})
	if !LogicKeyEnabled(other, "pricing.resolve") {
		t.Fatal("another company's pricing rules were switched off")
	}
	if err := svc.SetCompanyFlags(owner, map[string]bool{"no_such_switch": true}); !apperr.IsBadRequest(err) {
		t.Fatalf("unknown flag err = %v, want a validation error", err)
	}
	if err := svc.SetCompanyFlags(tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"}), map[string]bool{"advanced_promotions": false}); err == nil {
		t.Fatal("a save without a company must fail")
	}
}

// Every switch that stands before a rule is one the company can use: a rule it
// may publish and can never switch on decides nothing.
func TestARulesSwitchBelongsToTheCompany(t *testing.T) {
	for logicKey, flag := range LogicKeyFeatureFlags {
		if !OwnerSwitchableFlags[flag] {
			t.Errorf("%s waits for %s, which the company's administrator cannot switch", logicKey, flag)
		}
	}
}

// The switch of the loyalty rule is off until somebody sets it. It keeps the
// platform's example out, not a rule the company wrote, and comes back to what
// it was when that rule is withdrawn.
func TestACompanysOwnRuleCountsWithoutItsSwitch(t *testing.T) {
	inCompany := func(id string) context.Context {
		return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: id, UserID: "owner"})
	}
	const key, flag = "loyalty.calculate", "pos_loyalty_program"
	repo := testutil.NewMockEntityRepository()
	seedTwoCompanies(repo)
	RegisterCompanyFlags(NewCompanyFlags(repo))
	wrote, failure := map[string]bool{}, error(nil)
	RegisterOwnRule(func(ctx context.Context, logicKey string) (bool, error) {
		return wrote[tenant.FromContext(ctx).CompanyID+" "+logicKey], failure
	})
	t.Cleanup(func() { RegisterCompanyFlags(nil); RegisterOwnRule(nil) })
	svc := NewService(repo)
	counts := func(when string, c1, c2 bool) {
		t.Helper()
		if got := [2]bool{LogicKeyEnabled(inCompany("c1"), key), LogicKeyEnabled(inCompany("c2"), key)}; got != [2]bool{c1, c2} {
			t.Fatalf("%s: the rule counts in the two companies: %v, want %v", when, got, [2]bool{c1, c2})
		}
	}

	counts("nobody wrote one", false, false)
	wrote["c1 "+key] = true
	counts("the first company wrote one", true, false)
	failure = errors.New("no database")
	counts("nobody can tell", false, false)
	failure = nil

	// The platform's operator saves every flag at once, also those it left alone.
	if err := svc.SetFlags(inCompany(""), map[string]bool{flag: false, "pos_gift_cards": false}); err != nil {
		t.Fatal(err)
	}
	counts("a bundle repeats the default", true, false)
	if saved := companyFlagValue(t, repo, "c1"); saved["pos_gift_cards"] {
		t.Fatalf("the rest of the bundle was not saved: %v", saved)
	}

	if err := svc.SetCompanyFlags(inCompany("c1"), map[string]bool{flag: false}); err != nil {
		t.Fatal(err)
	}
	counts("the administrator switched it off", false, false)
	if err := svc.SetCompanyFlags(inCompany("c1"), map[string]bool{flag: true}); err != nil {
		t.Fatal(err)
	}
	wrote = map[string]bool{}
	counts("the administrator switched it on, for the example too", true, false)
	if err := svc.SetFlags(inCompany(""), map[string]bool{flag: false}); err != nil {
		t.Fatal(err)
	}
	counts("the operator switched off what somebody had set", false, false)
}
