package service

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	membershipstypes "github.com/LinearBits/linear-erp/internal/modules/memberships/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/membershiprule"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// tierRule decides as a published table would; own is who wrote it.
type tierRule struct {
	own    bool
	decide func(in map[string]any) map[string]any
}

func (r tierRule) Execute(_ context.Context, _ string, in map[string]any, _ string) (*runner.Result, error) {
	source := "platform"
	if r.own {
		source = "company"
	}
	return &runner.Result{Output: r.decide(in), Trace: map[string]any{"source": source}}, nil
}
func (tierRule) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (tierRule) IsPublished(context.Context, string) (bool, error) { return true, nil }
func (r tierRule) Own(context.Context, string) (bool, error)       { return r.own, nil }

const spentByAda = 900.0

// membersOf is the service of a company with a Silver, a Gold (80 a year) and a
// VIP tier, the customer Ada who spent 900, and her membership as given.
func membersOf(t *testing.T, own bool, decide func(map[string]any) map[string]any, member map[string]any) (*Service, *testutil.MockEntityRepository, context.Context) {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	scoped := func(row map[string]any) map[string]any {
		row["tenant_id"], row["company_id"] = "t1", "c1"
		return row
	}
	repo.Seed("MembershipTier",
		scoped(map[string]any{"id": "silver", "name": "Silver", "status": "active", "points_required": 100, "period_months": 12}),
		scoped(map[string]any{"id": "gold", "name": "Gold", "status": "active", "points_required": 500, "price": 80, "period_months": 12}),
		scoped(map[string]any{"id": "vip", "name": "VIP", "status": "active", "points_required": 900, "period_months": 12}),
	)
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	repo.Seed("Customer", scoped(map[string]any{"id": "ada", "full_name": "Ada", "loyalty_points": 10, "total_points_earned": 700}))
	if member != nil {
		member["id"], member["customer_id"] = "m1", "ada"
		repo.Seed("Member", scoped(member))
	}
	runner.Register(tierRule{own: own, decide: decide})
	membershiprule.RegisterSpending(func(_ context.Context, id string) (float64, error) {
		if id != "ada" {
			t.Errorf("spending of %q", id)
		}
		return spentByAda, nil
	})
	t.Cleanup(func() { runner.Register(nil); membershiprule.RegisterSpending(nil) })
	svc := New(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)}))
	return svc, repo, tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
}

func daysFromNow(n int) time.Time {
	now := time.Now().UTC()
	return time.Date(now.Year(), now.Month(), now.Day()+n, 0, 0, 0, 0, time.UTC)
}

// bySpending puts who spent less than limit on Silver and the others on Gold;
// a VIP stays one.
func bySpending(limit float64) func(map[string]any) map[string]any {
	return func(in map[string]any) map[string]any {
		tier := "Gold"
		if in["lifetime_spend"].(float64) < limit {
			tier = "Silver"
		}
		if in["current_tier_name"] == "VIP" {
			tier = "VIP"
		}
		return map[string]any{"qualified_tier": tier}
	}
}

func refusedWith(t *testing.T, what string, err error, message string) {
	t.Helper()
	if message == "" {
		if err != nil {
			t.Errorf("%s: %v", what, err)
		}
		return
	}
	if !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), message) {
		t.Errorf("%s: %v, want %q", what, err, message)
	}
}

// ruleIn is the rule a refusal leads to.
func ruleIn(err error) any {
	var refusal *apperr.AppError
	if !errors.As(err, &refusal) {
		return nil
	}
	details, _ := refusal.Details.(map[string]any)
	return details["rule"]
}

func TestAddingAMemberAsksTheTierRule(t *testing.T) {
	for _, tc := range []struct {
		name, tier, want, refusal string
		own                       bool
		limit                     float64
	}{
		{name: "the tier the rule names", own: true, tier: "silver", want: "silver", limit: 1000},
		{name: "a paid tier the rule would take away", own: true, tier: "gold", limit: 1000,
			refusal: "Your membership tier rule puts this customer on Silver. Choose that tier, or sell them a Gold membership."},
		{name: "a lower tier", own: true, tier: "silver", limit: 100, refusal: "puts this customer on Gold. Choose that tier."},
		{name: "a tier the rule leaves them on", own: true, tier: "vip", want: "vip", limit: 1000},
		{name: "no tier starts on the rule's", own: true, want: "gold", limit: 100},
		{name: "no rule of its own", tier: "gold", want: "gold", limit: 1000},
		{name: "no rule of its own and no tier", limit: 1000},
	} {
		svc, _, ctx := membersOf(t, tc.own, bySpending(tc.limit), nil)
		data := map[string]any{"id": "new", "customer_id": "ada", "status": "active"}
		if tc.tier != "" {
			data["membership_tier_id"] = tc.tier
		}
		// Reading what a new member paid needs the database; nobody paid yet.
		delete(data, "id")
		refusedWith(t, tc.name, svc.RuleMemberCreate(ctx, data), tc.refusal)
		if got := text(data["membership_tier_id"]); tc.refusal == "" && got != tc.want {
			t.Errorf("%s: put on %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestEditingAMemberAsksTheTierRule(t *testing.T) {
	renews := func(allowed bool) func(map[string]any) map[string]any {
		return func(in map[string]any) map[string]any {
			return map[string]any{"renewal_allowed": allowed || in["days_expired"].(float64) < 30}
		}
	}
	ended := func() map[string]any {
		return map[string]any{"status": "inactive", "membership_tier_id": "silver", "expires_at": daysFromNow(-40)}
	}
	running := func() map[string]any {
		return map[string]any{"status": "active", "membership_tier_id": "silver", "expires_at": daysFromNow(40)}
	}
	for _, tc := range []struct {
		name    string
		own     bool
		decide  func(map[string]any) map[string]any
		member  map[string]any
		patch   map[string]any
		refusal string
	}{
		{"a later end on a membership too old to renew", true, renews(false), ended(), map[string]any{"expires_at": daysFromNow(300).Format(time.DateOnly)}, "too long ago to renew by your membership tier rule"},
		{"no end on one too old to renew", true, renews(false), ended(), map[string]any{"expires_at": nil}, "too long ago to renew"},
		{"an earlier end", true, renews(false), ended(), map[string]any{"expires_at": daysFromNow(-50).Format("2006-01-02T15:04")}, ""},
		{"another field of one that ended", true, renews(false), ended(), map[string]any{"phone": "1"}, ""},
		{"a later end the rule allows", true, renews(true), ended(), map[string]any{"expires_at": daysFromNow(300)}, ""},
		{"a later end while it runs", true, renews(false), running(), map[string]any{"expires_at": daysFromNow(300)}, ""},
		{"a later end without a rule of its own", false, renews(false), ended(), map[string]any{"expires_at": daysFromNow(300)}, ""},
		{"a tier the rule would take away", true, bySpending(1000), running(), map[string]any{"membership_tier_id": "gold"}, "puts this customer on Silver. Choose that tier, or renew the membership on Gold."},
		{"a tier the rule would take away, without a rule of its own", false, bySpending(1000), running(), map[string]any{"membership_tier_id": "gold"}, ""},
		{"the rule's tier", true, bySpending(100), running(), map[string]any{"membership_tier_id": "gold"}, ""},
		{"a tier of a membership that ended", true, bySpending(1000), ended(), map[string]any{"membership_tier_id": "gold"}, ""},
		{"a member the rule would move, edited elsewhere", true, bySpending(100), running(), map[string]any{"phone": "1"}, ""},
	} {
		svc, _, ctx := membersOf(t, tc.own, tc.decide, tc.member)
		merged := map[string]any{"id": "m1", "customer_id": "ada"}
		for _, fields := range []map[string]any{tc.member, tc.patch} {
			for field, value := range fields {
				merged[field] = value
			}
		}
		// What the member paid for is in the database, which a unit test has not.
		delete(merged, "id")
		refusedWith(t, tc.name, svc.RuleMemberUpdate(ctx, "m1", merged), tc.refusal)
	}

	svc, _, ctx := membersOf(t, true, bySpending(100), running())
	merged := map[string]any{"customer_id": "ada", "status": "active", "membership_tier_id": nil}
	refusedWith(t, "clearing the tier", svc.RuleMemberUpdate(ctx, "m1", merged), "")
	if merged["membership_tier_id"] != "gold" {
		t.Errorf("a cleared tier became %v, want the rule's", merged["membership_tier_id"])
	}
}

func TestEveryRenewalAsksTheTierRule(t *testing.T) {
	none := func(in map[string]any) map[string]any {
		return map[string]any{"renewal_allowed": in["current_tier"] != "silver", "qualified_tier": "VIP"}
	}
	member := map[string]any{"status": "active", "membership_tier_id": "silver", "expires_at": daysFromNow(10)}
	svc, _, ctx := membersOf(t, true, none, member)
	_, err := svc.planRenewal(ctx, member, "gold")
	refusedWith(t, "renewing one that runs onto another tier", err, "your membership tier rule does not renew this membership. It runs until")
	if got := ruleIn(err); got != membershiprule.Key {
		t.Errorf("the refused renewal leads to %v", got)
	}

	member["membership_tier_id"] = "gold"
	if _, err := svc.planRenewal(ctx, member, "gold"); err != nil {
		t.Errorf("a renewal the rule allows, on a tier that is paid for: %v", err)
	}
	delete(member, "id")
	_, err = svc.planRenewal(ctx, member, "silver")
	refusedWith(t, "renewing for free on a tier the rule would take away", err, "puts this customer on VIP. Choose that tier.")
	if got := ruleIn(err); got != membershiprule.Key {
		t.Errorf("the refused tier leads to %v", got)
	}

	svc, _, ctx = membersOf(t, false, none, member)
	delete(member, "id")
	if _, err := svc.planRenewal(ctx, member, "silver"); err != nil {
		t.Errorf("without a rule of its own: %v", err)
	}
}

func TestSellingATierForFreeAsksTheTierRule(t *testing.T) {
	svc, _, ctx := membersOf(t, true, bySpending(100), nil)
	_, err := svc.planNew(ctx, "ada", "silver")
	refusedWith(t, "a free tier", err, "puts this customer on Gold")
	quote, err := svc.QuoteMembership(ctx, QuoteRequest{CustomerID: "ada", TierID: "silver"})
	if err != nil || quote.Allowed || !strings.Contains(quote.Reason, "puts this customer on Gold") {
		t.Errorf("the quote: %+v, %v", quote, err)
	}
	if _, err := svc.planNew(ctx, "", "silver"); err != nil {
		t.Errorf("a quote for nobody yet: %v", err)
	}
	svc, _, ctx = membersOf(t, true, bySpending(1000), nil)
	if _, err := svc.planNew(ctx, "ada", "gold"); err != nil {
		t.Errorf("a tier the customer pays for: %v", err)
	}
}

func TestAMembershipInItsDaysOfGraceIsSwitchedOn(t *testing.T) {
	grace := func(map[string]any) map[string]any { return map[string]any{"grace_days": 14.0} }
	member := func(days int) map[string]any {
		return map[string]any{"status": "suspended", "membership_tier_id": "silver", "expires_at": daysFromNow(-days)}
	}
	for _, tc := range []struct {
		name    string
		own     bool
		days    int
		refusal string
	}{
		{"in grace", true, 14, ""},
		{"after the grace", true, 15, "Renew it, or change its end date first"},
		{"without a rule of its own", false, 3, "Renew it, or change its end date first"},
	} {
		svc, _, ctx := membersOf(t, tc.own, grace, member(tc.days))
		row, err := svc.member(ctx, "m1")
		if err != nil {
			t.Fatal(err)
		}
		refusedWith(t, tc.name, svc.unpaid(ctx, row), tc.refusal)
	}
}

func TestSpendingMovesAMember(t *testing.T) {
	sale := events.Event{Type: events.SaleCreated, TenantID: "t1", CompanyID: "c1", EntityID: "s1", Payload: map[string]any{"customer_id": "ada"}}
	for _, tc := range []struct {
		name string
		own  bool
		evt  events.Event
		seed map[string]map[string]any
		want string
	}{
		{"a sale", true, sale, nil, "gold"},
		{"a sale, without a rule of its own", false, sale, nil, "silver"},
		{"a return", true, events.Event{Type: events.ReturnCompleted, TenantID: "t1", CompanyID: "c1", EntityID: "r1", Payload: map[string]any{"sale_id": "s1"}},
			map[string]map[string]any{"Sale": {"id": "s1", "customer_id": "ada"}}, "gold"},
		{"an invoice", true, events.Event{Type: events.EntityStatusChanged, TenantID: "t1", CompanyID: "c1", EntityID: "i1", Payload: map[string]any{"entity_type": "Invoice"}},
			map[string]map[string]any{"Invoice": {"id": "i1", "customer_id": "ada"}}, "gold"},
		{"another record's status", true, events.Event{Type: events.EntityStatusChanged, TenantID: "t1", CompanyID: "c1", EntityID: "i1", Payload: map[string]any{"entity_type": "Shift"}},
			map[string]map[string]any{"Invoice": {"id": "i1", "customer_id": "ada"}}, "silver"},
		{"a sale to nobody", true, events.Event{Type: events.SaleCreated, TenantID: "t1", CompanyID: "c1", EntityID: "s1", Payload: map[string]any{}}, nil, "silver"},
	} {
		svc, repo, ctx := membersOf(t, tc.own, bySpending(100), map[string]any{"status": "active", "membership_tier_id": "silver"})
		for entity, row := range tc.seed {
			row["tenant_id"], row["company_id"] = "t1", "c1"
			repo.Seed(entity, row)
		}
		if err := svc.onSpendingChanged(context.Background(), tc.evt); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		row, err := svc.member(ctx, "m1")
		if err != nil || text(row["membership_tier_id"]) != tc.want {
			t.Errorf("%s: on %v (%v), want %s", tc.name, row["membership_tier_id"], err, tc.want)
		}
	}
}

func TestTheSpecNamesTheEventsAboutSpending(t *testing.T) {
	var subscribed []string
	for _, evt := range SpendingEvents {
		subscribed = append(subscribed, string(evt))
	}
	if named := membershipstypes.PluginSpec().Subscribes; !slices.Equal(named, subscribed) {
		t.Fatalf("the spec names %v, the module subscribes to %v", named, subscribed)
	}
}
