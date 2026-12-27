package service

import (
	"context"
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/loyalty/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// writtenRule is a points rule of source ("company", "platform") that names texts.
type writtenRule struct {
	source string
	output map[string]any
	texts  []string
}

func (r writtenRule) Execute(context.Context, string, map[string]any, string) (*runner.Result, error) {
	return &runner.Result{Output: r.output, Trace: map[string]any{"source": r.source}}, nil
}
func (writtenRule) HasTables(context.Context, string) (bool, error)      { return true, nil }
func (writtenRule) IsPublished(context.Context, string) (bool, error)    { return true, nil }
func (r writtenRule) OwnTexts(context.Context, string) ([]string, error) { return r.texts, nil }
func (r writtenRule) register(t *testing.T) {
	runner.Register(r)
	features.RegisterCompanyFlags(programOn{})
	t.Cleanup(func() { runner.Register(nil); features.RegisterCompanyFlags(nil) })
}

func TestQuoteEarnCountsWhatTheRuleAnswers(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	for _, tt := range []struct {
		name       string
		output     map[string]any
		points     float64
		multiplier float64
	}{
		{"a multiplier", map[string]any{"multiplier": 1.5}, 75, 1.5},
		{"a multiplier of nothing", map[string]any{"multiplier": 0.0}, 0, 0},
		{"no multiplier keeps the tier's", map[string]any{"tier": "gold"}, 100, 2},
		{"a fixed number of points", map[string]any{"multiplier": 1.0, "points_earned": 25.0, "points_fixed": true}, 25, 1},
		{"no points at all", map[string]any{"multiplier": 1.0, "points_earned": 0.0, "points_fixed": true}, 0, 1},
		{"points worked out by the rule leave out the rate", map[string]any{"multiplier": 1.0, "points_earned": 100.0}, 50, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			writtenRule{source: "company", output: tt.output}.register(t)
			quote := quoteEarn(ctx, "cust-1", 0.5, "Gold", 0, 100, "pos")
			if quote.Points != tt.points || quote.Multiplier != tt.multiplier {
				t.Fatalf("quote = %+v", quote)
			}
		})
	}
}

func TestOnlyTheCompanysOwnRuleMovesATier(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	named := []string{"silver", "gold"}
	for _, tt := range []struct {
		name, source, current, answered, want string
	}{
		{"the platform's example moves nobody", "platform", "bronze", "gold", ""},
		{"a first tier", "company", "", "gold", "gold"},
		{"up", "company", "Silver", "gold", "gold"},
		{"down", "company", "Gold", "silver", "silver"},
		{"the tier they hold", "company", "Gold", "gold", ""},
		{"a tier given by hand stays", "company", "VIP", "gold", ""},
		{"a higher one given by hand stays", "company", "Platinum", "gold", ""},
		{"no answer", "company", "Gold", "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			writtenRule{source: tt.source, output: map[string]any{"multiplier": 1.0, "tier": tt.answered}, texts: named}.register(t)
			if got := quoteEarn(ctx, "cust-1", 1, tt.current, 0, 100, "pos").MovesTo; got != tt.want {
				t.Fatalf("moves to %q, want %q", got, tt.want)
			}
		})
	}
	t.Run("a higher tier replaces one the rule does not know", func(t *testing.T) {
		writtenRule{source: "company", output: map[string]any{"tier": "gold"}, texts: []string{"gold"}}.register(t)
		if got := quoteEarn(ctx, "cust-1", 1, "Silver", 0, 100, "pos").MovesTo; got != "gold" {
			t.Fatalf("moves to %q, want gold", got)
		}
	})
}

type tierRepository struct {
	types.Repository
	account *types.LoyaltyAccount
	saved   []string
}

func (r *tierRepository) GetAccountForUpdate(context.Context, string, string, string) (*types.LoyaltyAccount, error) {
	return r.account, nil
}

func (r *tierRepository) SetTier(_ context.Context, _, _, _, tier, tierID string) error {
	r.saved = append(r.saved, tier, tierID)
	return nil
}

func TestMoveToTier(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	for _, tt := range []struct {
		name, status, held, tier string
		want                     []string
		told                     bool
	}{
		{"the company's membership tier of that name", "active", "bronze", "gold", []string{"Gold", "tier-gold"}, true},
		{"its code", "active", "bronze", "GLD", []string{"Gold", "tier-gold"}, true},
		{"a tier that is no membership tier", "active", "Gold", "platinum", []string{"platinum", ""}, true},
		{"the tier they hold", "active", "Gold", "gold", nil, false},
		{"an account that is not active", "suspended", "bronze", "gold", nil, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rows := testutil.NewMockEntityRepository()
			scope := map[string]any{"tenant_id": "t1", "company_id": "c1"}
			seed := func(entity string, row map[string]any) {
				for k, v := range scope {
					row[k] = v
				}
				rows.Seed(entity, row)
			}
			seed("LoyaltyAccount", map[string]any{"id": "acc-1", "customer_id": "cust-1", "status": tt.status, "tier": tt.held})
			seed("MembershipTier", map[string]any{"id": "tier-gold", "name": "Gold", "tier_code": "GLD", "status": "active"})
			deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(rows)})
			var told []map[string]any
			deps.EventBus.Subscribe(events.LoyaltyTierChanged, "test", func(_ context.Context, e events.Event) error {
				told = append(told, e.Payload)
				return nil
			})
			repo := &tierRepository{account: &types.LoyaltyAccount{CustomerID: "cust-1", Status: tt.status, Tier: tt.held}}
			repo.account.ID = "acc-1"
			if err := NewService(deps, repo).MoveToTier(ctx, "t1", "cust-1", tt.tier); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(repo.saved, tt.want) {
				t.Fatalf("saved %q, want %q", repo.saved, tt.want)
			}
			if (len(told) == 1) != tt.told || tt.told && (told[0]["previous_tier"] != tt.held || told[0]["tier"] != tt.want[0]) {
				t.Fatalf("told %v", told)
			}
		})
	}
	t.Run("a customer without an account", func(t *testing.T) {
		if err := serviceOver(&tierRepository{}).MoveToTier(ctx, "t1", "cust-1", "gold"); err != nil {
			t.Fatal(err)
		}
	})
}

// The rule is told what the points are worth, whoever asks to redeem them.
func TestRedeemPointsTellsTheRuleWhatThePointsAreWorth(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	rows := testutil.NewMockEntityRepository()
	rows.Seed("LoyaltyProgram", map[string]any{"id": "program-1", "tenant_id": "t1", "company_id": "c1", "status": "active", "redemption_rate": 0.05})
	exec := &stubLoyaltyRunner{result: &runner.Result{Output: map[string]any{"valid": true}}}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(rows)}),
		&retryLedgerRepository{account: &types.LoyaltyAccount{Status: "active", TotalPoints: 500, Tier: "Gold"}})
	if err := svc.RedeemPoints(ctx, "t1", "cust-1", 200, "MANUAL", "r-1"); err != nil {
		t.Fatal(err)
	}
	if exec.input["redemption_value"] != 10.0 || exec.input["points_balance"] != 500.0 {
		t.Fatalf("the rule read %v", exec.input)
	}
}
