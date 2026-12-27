//go:build integration

package http_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/customers/accountsport"
	"github.com/LinearBits/linear-erp/internal/modules/loyalty"
	loyaltyservice "github.com/LinearBits/linear-erp/internal/modules/loyalty/service"
	membershipsrepo "github.com/LinearBits/linear-erp/internal/modules/memberships/repository"
	membershipsservice "github.com/LinearBits/linear-erp/internal/modules/memberships/service"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/membershiprule"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type membershipFlow struct {
	*serviceBilling
	today  time.Time
	tierID string
	person string
}

func newMembershipFlow(t *testing.T) *membershipFlow {
	f := &membershipFlow{serviceBilling: newServiceBilling(t)}
	now := time.Now().UTC()
	f.today = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	f.tierID = f.create("MembershipTier", map[string]any{"name": "Gold", "tier_code": "GOLD", "status": "active", "discount_percent": 10, "points_required": 2000, "price": 120, "period_months": 12})
	f.person = f.create("Customer", map[string]any{"full_name": "Member Customer"})
	return f
}

func (f *membershipFlow) day(offset int) string {
	return f.today.AddDate(0, 0, offset).Format(time.DateOnly)
}

func (f *membershipFlow) post(t *testing.T, fn string, body map[string]any) map[string]any {
	t.Helper()
	handler := f.handler("memberships", func(reg *functions.Registry) { membershipsservice.RegisterFunctions(reg, f.memberships) })
	return decodeFunctionData(t, doFunctionPostIT(t, handler, "/"+fn, body), fn)
}

func (f *membershipFlow) member(t *testing.T, id, status, expires string) {
	t.Helper()
	row := f.get("Member", id)
	ends := ""
	if at := conv.ToTime(row["expires_at"]); !at.IsZero() {
		ends = at.UTC().Format(time.DateOnly)
	}
	if row["status"] != status || ends != expires {
		t.Fatalf("member is %v until %q, want %s until %q", row["status"], ends, status, expires)
	}
}

func (f *membershipFlow) endAfter(start time.Time, months int) string {
	return start.AddDate(0, months, -1).Format(time.DateOnly)
}

// Selling a membership raises one issued invoice and starts the member on its
// first day; renewing adds a period after the last; sending either again
// changes nothing.
func TestMembership_SellAndRenewBillOnceAndExtendOnce(t *testing.T) {
	f := newMembershipFlow(t)
	sell := map[string]any{"customer_id": f.person, "membership_tier_id": f.tierID, "member_number": "M-1", "idempotency_key": "till-1"}
	quote := f.post(t, "quoteMembership", map[string]any{"customer_id": f.person, "membership_tier_id": f.tierID})
	if quote["allowed"] != true || quote["price"] != 120.0 || quote["starts_on"] != f.day(0) || quote["ends_on"] != f.endAfter(f.today, 12) {
		t.Fatalf("quote = %v", quote)
	}
	sold := f.post(t, "sellMembership", sell)
	id := conv.AsString(sold["member_id"])
	firstEnd := f.endAfter(f.today, 12)
	f.member(t, id, "active", firstEnd)
	invoice := f.get("Invoice", conv.AsString(sold["invoice_id"]))
	if invoice["status"] != "sent" || conv.ToFloat64(invoice["total"]) != 120 || sold["started"] != true || sold["invoice_number"] == "" {
		t.Fatalf("invoice = %v %v, sold = %v", invoice["status"], invoice["total"], sold)
	}
	if ar, income := f.posted("1100"), f.posted("4000"); ar != 120 || income != -120 {
		t.Fatalf("receivable %v and income %v, want 120 and -120", ar, income)
	}
	again := f.post(t, "sellMembership", sell)
	if again["invoice_id"] != sold["invoice_id"] || again["already_recorded"] != true {
		t.Fatalf("the same request sold again: %v", again)
	}
	if n := f.count("invoices WHERE customer_id = $1", f.person); n != 1 {
		t.Fatalf("%d invoices, want 1", n)
	}
	if _, err := f.memberships.SellMembership(f.scope, membershipsservice.SellRequest{CustomerID: f.person, TierID: f.tierID, IdempotencyKey: "till-2"}); err == nil || !strings.Contains(err.Error(), "already has a membership") {
		t.Fatalf("a second membership for one customer: %v", err)
	}

	renew := map[string]any{"id": id, "starts_on": f.today.AddDate(1, 0, 0).Format(time.DateOnly), "idempotency_key": "renew-1"}
	f.post(t, "renewMembership", renew)
	secondEnd := f.endAfter(f.today.AddDate(1, 0, 0), 12)
	f.member(t, id, "active", secondEnd)
	f.post(t, "renewMembership", renew)
	f.member(t, id, "active", secondEnd)
	renew["idempotency_key"] = "renew-2"
	if _, err := f.memberships.RenewMembership(f.scope, membershipsservice.RenewRequest{ID: id, StartsOn: conv.AsString(renew["starts_on"]), IdempotencyKey: "renew-2"}); err == nil || !strings.Contains(err.Error(), "changed since you opened it") {
		t.Fatalf("renewing what somebody renewed a moment ago: %v", err)
	}
	periods, _ := f.post(t, "getMembershipPeriods", map[string]any{"id": id})["periods"].([]any)
	if len(periods) != 2 || periods[0].(map[string]any)["ends_on"] != secondEnd {
		t.Fatalf("periods = %v", periods)
	}
	if n := f.count("audit_logs WHERE entity_type = 'Member' AND entity_id = $1 AND action = 'membership_paid'", id); n != 2 {
		t.Fatalf("%d audit entries for two payments", n)
	}
}

// Voiding or crediting an invoice takes back exactly the days it paid for. A
// credit of part of the price leaves the membership alone, and voiding the
// credit note gives the days back.
func TestMembership_GivingTheMoneyBackTakesTheDaysBack(t *testing.T) {
	f := newMembershipFlow(t)
	first, err := f.memberships.SellMembership(f.scope, membershipsservice.SellRequest{CustomerID: f.person, TierID: f.tierID, IdempotencyKey: "s"})
	f.must("sell", err)
	id := first.MemberID
	second, err := f.memberships.RenewMembership(f.scope, membershipsservice.RenewRequest{ID: id, IdempotencyKey: "r"})
	f.must("renew", err)
	oneYear, twoYears := f.endAfter(f.today, 12), second.EndsOn
	credit := func(invoiceID string, amount float64) string {
		t.Helper()
		note, err := f.sales.IssueCreditNote(f.scope, salesservice.IssueCreditNoteRequest{InvoiceID: invoiceID, Reason: "goodwill", Lines: []salesservice.CreditNoteLineInput{{Line: 0, Quantity: 1, Amount: &amount}}})
		f.must("credit", err)
		return note.CreditNoteID
	}
	void := func(invoiceID string) {
		t.Helper()
		_, err := f.finance.Invoices().Update(f.scope, invoiceID, map[string]any{"status": "voided"})
		f.must("void", err)
	}

	part := credit(second.InvoiceID, 20)
	f.member(t, id, "active", twoYears)
	rest := credit(second.InvoiceID, 100)
	f.member(t, id, "active", oneYear)
	void(rest)
	f.member(t, id, "active", twoYears)
	void(part)
	f.member(t, id, "active", twoYears)
	part, rest = credit(second.InvoiceID, 20), credit(second.InvoiceID, 100)
	f.member(t, id, "active", oneYear)
	void(part)
	f.member(t, id, "active", twoYears)
	void(rest)
	f.member(t, id, "active", twoYears)

	void(first.InvoiceID)
	f.member(t, id, "active", oneYear)
	periods, err := membershipsrepo.NewPeriods(f.pool).OfMember(f.scope, id)
	f.must("periods", err)
	if len(periods) != 2 || periods[1].StartsOn.Format(time.DateOnly) != f.day(0) || periods[1].EndsOn.Format(time.DateOnly) != oneYear || !periods[1].Running() {
		t.Fatalf("the paid year did not move up to today: %+v", periods)
	}
	void(second.InvoiceID)
	f.member(t, id, "pending", "")
	if ar, income := f.posted("1100"), f.posted("4000"); ar != 0 || income != 0 {
		t.Fatalf("receivable %v and income %v after everything was voided", ar, income)
	}
}

// A membership that ended is not switched on for free; paying for it starts it
// today, and voiding that payment leaves it as it was.
func TestMembership_LapsedIsRenewedNotReactivated(t *testing.T) {
	f := newMembershipFlow(t)
	id := f.create("Member", map[string]any{"customer_id": f.person, "membership_tier_id": f.tierID, "status": "inactive", "joined_at": f.day(-400), "expires_at": f.day(-35)})
	handler := f.handler("memberships", func(reg *functions.Registry) { membershipsservice.RegisterFunctions(reg, f.memberships) })
	rec := doFunctionPostIT(t, handler, "/activateMembership", map[string]any{"id": id})
	assertFlowHTTPFailure(t, rec, "activateMembership")
	if !strings.Contains(rec.Body.String(), "Renew it") {
		t.Fatalf("refusal = %s", rec.Body.String())
	}
	f.member(t, id, "inactive", f.day(-35))
	renewed, err := f.memberships.RenewMembership(f.scope, membershipsservice.RenewRequest{ID: id, IdempotencyKey: "r"})
	f.must("renew", err)
	f.member(t, id, "active", f.endAfter(f.today, 12))
	_, err = f.finance.Invoices().Update(f.scope, renewed.InvoiceID, map[string]any{"status": "voided"})
	f.must("void", err)
	f.member(t, id, "inactive", f.day(-35))
}

// Two people renewing the same membership at once: with one request key it is
// one renewal, with two the second is told it changed.
func TestMembership_TwoRenewalsAtOnce(t *testing.T) {
	for name, keys := range map[string][2]string{"same request": {"k", "k"}, "two requests": {"a", "b"}} {
		t.Run(name, func(t *testing.T) {
			f := newMembershipFlow(t)
			sold, err := f.memberships.SellMembership(f.scope, membershipsservice.SellRequest{CustomerID: f.person, TierID: f.tierID, IdempotencyKey: "s"})
			f.must("sell", err)
			starts := f.today.AddDate(1, 0, 0).Format(time.DateOnly)
			var wg sync.WaitGroup
			errs := make([]error, 2)
			for i, key := range keys {
				wg.Add(1)
				go func() {
					defer wg.Done()
					_, errs[i] = f.memberships.RenewMembership(f.scope, membershipsservice.RenewRequest{ID: sold.MemberID, StartsOn: starts, IdempotencyKey: key})
				}()
			}
			wg.Wait()
			failed := 0
			for _, err := range errs {
				if err != nil {
					failed++
				}
			}
			if want := map[string]int{"same request": 0, "two requests": 1}[name]; failed > want || (name == "two requests" && failed != 1) {
				t.Fatalf("errors: %v", errs)
			}
			f.member(t, sold.MemberID, "active", f.endAfter(f.today.AddDate(1, 0, 0), 12))
			if n := f.count("invoices WHERE customer_id = $1", f.person); n != 2 {
				t.Fatalf("%d invoices, want the sale and one renewal", n)
			}
		})
	}
}

// heldInvoices saves every invoice as a draft, as one waiting for approval is.
type heldInvoices struct{ crud.Service }

func (h heldInvoices) Create(ctx context.Context, data map[string]any) (map[string]any, error) {
	data["status"] = "draft"
	return h.Service.Create(ctx, data)
}

// While the invoice waits, the membership does too.
func TestMembership_StartsWhenItsInvoiceIsIssued(t *testing.T) {
	f := newMembershipFlow(t)
	held := crud.NewServiceRegistry()
	held.Register("Invoice", heldInvoices{f.finance.Invoices()})
	crud.SetDefaultRegistryForTest(held)
	sold, err := f.memberships.SellMembership(f.scope, membershipsservice.SellRequest{CustomerID: f.person, TierID: f.tierID, IdempotencyKey: "s"})
	f.must("sell", err)
	if sold.Started || sold.InvoiceStatus != "draft" {
		t.Fatalf("sold = %+v", sold)
	}
	f.member(t, sold.MemberID, "pending", "")
	if err := f.memberships.ActivateMembership(f.scope, f.get("Member", sold.MemberID)); err == nil || !strings.Contains(err.Error(), "not paid for") {
		t.Fatalf("switching on an unsold membership: %v", err)
	}
	_, err = f.finance.Invoices().Update(f.scope, sold.InvoiceID, map[string]any{"status": "sent"})
	f.must("issue", err)
	f.member(t, sold.MemberID, "active", f.endAfter(f.today, 12))
}

// A free tier starts without an invoice; one without a period is not sold.
func TestMembership_FreeTierAndTierWithoutAPeriod(t *testing.T) {
	f := newMembershipFlow(t)
	free := f.create("MembershipTier", map[string]any{"name": "Club", "status": "active", "period_months": 1})
	sold, err := f.memberships.SellMembership(f.scope, membershipsservice.SellRequest{CustomerID: f.person, TierID: free, IdempotencyKey: "s"})
	f.must("sell", err)
	if !sold.Started || sold.InvoiceID != "" || f.count("invoices WHERE customer_id = $1", f.person) != 0 {
		t.Fatalf("sold = %+v", sold)
	}
	open := f.create("MembershipTier", map[string]any{"name": "Legacy", "status": "active"})
	quote, err := f.memberships.QuoteMembership(f.scope, membershipsservice.QuoteRequest{TierID: open})
	f.must("quote", err)
	if quote.Allowed || !strings.Contains(quote.Reason, "no period") {
		t.Fatalf("quote = %+v", quote)
	}
}

// Another workspace sees none of it, through the app or in the database.
func TestMembership_PeriodsAreTheCompanysOwn(t *testing.T) {
	f := newMembershipFlow(t)
	sold, err := f.memberships.SellMembership(f.scope, membershipsservice.SellRequest{CustomerID: f.person, TierID: f.tierID, IdempotencyKey: "s"})
	f.must("sell", err)
	other := tenant.WithScope(context.Background(), tenant.Scope{TenantID: uuid.NewString(), CompanyID: uuid.NewString(), UserID: "x", Role: "tenant_admin"})
	if _, err := f.memberships.MembershipPeriods(other, membershipsservice.MemberPeriodsRequest{ID: sold.MemberID}); err == nil {
		t.Fatal("another workspace read the member's periods")
	}
	if _, err := f.memberships.RenewMembership(other, membershipsservice.RenewRequest{ID: sold.MemberID, IdempotencyKey: "r"}); err == nil {
		t.Fatal("another workspace renewed the membership")
	}
	assertForcedRLS(t, f, "membership_periods")
}

func assertForcedRLS(t *testing.T, f *membershipFlow, table string) {
	t.Helper()
	var enabled, forced bool
	var policies int
	f.must("read row security", f.pool.QueryRow(context.Background(), `
		SELECT c.relrowsecurity, c.relforcerowsecurity, (SELECT count(*) FROM pg_policies p WHERE p.tablename = c.relname AND p.policyname = 'tenant_isolation')
		FROM pg_class c WHERE c.relname = $1 AND c.relkind = 'r'`, table).Scan(&enabled, &forced, &policies))
	if !enabled || !forced || policies != 1 {
		t.Fatalf("%s: row security %v forced %v policies %d", table, enabled, forced, policies)
	}
}

// Points earned move a member up once the company switched it on, and never
// down; a member of a tier the points do not reach stays.
func TestMembership_PointsMoveAMemberUp(t *testing.T) {
	f := newMembershipFlow(t)
	f.deps.Registry.Register(plugincaps.CapCustomerLoyaltyMirror, accountsport.New(f.pool))
	points := loyaltyPoints(f)
	silver := f.create("MembershipTier", map[string]any{"name": "Silver", "status": "active", "points_required": 500})
	id := f.create("Member", map[string]any{"customer_id": f.person, "membership_tier_id": silver, "status": "active"})
	tierOf := func() string { return conv.AsString(f.get("Member", id)["membership_tier_id"]) }
	award := func(n float64) {
		t.Helper()
		f.must("award", points.AwardPoints(f.scope, f.tenantID, f.person, n, "test", uuid.NewString()))
	}

	award(1900)
	award(200)
	if tierOf() != silver {
		t.Fatal("a company that chose nothing had a member moved")
	}
	f.setting("memberships", "move_up_by_points", "true")
	moved := f.post(t, "moveMembersUp", map[string]any{})
	if moved["checked"] != 1.0 || len(moved["moved"].([]any)) != 1 || tierOf() != f.tierID {
		t.Fatalf("moved = %v, tier %s", moved, tierOf())
	}
	if n := f.count("audit_logs WHERE entity_type = 'Member' AND entity_id = $1 AND action = 'membership_tier_reached'", id); n != 1 {
		t.Fatalf("%d audit entries", n)
	}
	platinum := f.create("MembershipTier", map[string]any{"name": "Platinum", "status": "active", "points_required": 5000})
	award(2000)
	if tierOf() != f.tierID {
		t.Fatal("moved before the points were reached")
	}
	award(1000)
	if tierOf() != platinum {
		t.Fatal("the points that reached Platinum did not move the member")
	}
	f.must("spend", points.RedeemPoints(f.scope, f.tenantID, f.person, 4000, "test", uuid.NewString()))
	if tierOf() != platinum {
		t.Fatal("spending points moved the member down")
	}
}

func loyaltyPoints(f *membershipFlow) plugincaps.LoyaltyPointsPort {
	return loyalty.NewLoyaltyPointsPort(loyaltyservice.NewService(f.deps, loyalty.NewRepository(f.deps)), loyaltyservice.NewDomain(f.deps))
}

// ownTierRule answers as a rule the company published.
type ownTierRule struct{ out map[string]any }

func (r ownTierRule) Execute(_ context.Context, key string, _ map[string]any, _ string) (*runner.Result, error) {
	if key != membershiprule.Key {
		return &runner.Result{}, nil
	}
	return &runner.Result{Output: r.out, Trace: map[string]any{"source": "company"}}, nil
}
func (ownTierRule) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (ownTierRule) IsPublished(context.Context, string) (bool, error) { return true, nil }
func (ownTierRule) Own(context.Context, string) (bool, error)         { return true, nil }

// The tier rule a company edited decides: who moves up, how late a renewal
// still goes on from the old end, and when it is too late to renew at all.
func TestMembership_TheCompanysOwnTierRuleDecides(t *testing.T) {
	f := newMembershipFlow(t)
	rule := func(out map[string]any) {
		runner.Register(ownTierRule{out: out})
	}
	t.Cleanup(func() { runner.Register(nil) })
	silver := f.create("MembershipTier", map[string]any{"name": "Silver", "status": "active", "points_required": 500, "price": 50, "period_months": 12})
	id := f.create("Member", map[string]any{"customer_id": f.person, "membership_tier_id": silver, "status": "active", "expires_at": f.day(-10), "joined_at": f.day(-375)})

	rule(map[string]any{"qualified_tier": "gold", "discount_pct": 10.0, "renewal_allowed": false, "grace_days": 0.0})
	if _, err := f.memberships.RenewMembership(f.scope, membershipsservice.RenewRequest{ID: id, IdempotencyKey: "late"}); err == nil || !strings.Contains(err.Error(), "too long ago") {
		t.Fatalf("a renewal the rule refuses: %v", err)
	}
	rule(map[string]any{"qualified_tier": "gold", "discount_pct": 10.0, "renewal_allowed": true, "grace_days": 14.0})
	renewed, err := f.memberships.RenewMembership(f.scope, membershipsservice.RenewRequest{ID: id, IdempotencyKey: "in-grace"})
	f.must("renew within the grace days", err)
	if renewed.StartsOn != f.day(-9) || renewed.Price != 50 {
		t.Fatalf("renewed = %+v, want it to go on from the old end", renewed)
	}
	moved, err := f.memberships.MoveMembersUp(f.scope, struct{}{})
	f.must("move up", err)
	if len(moved.Moved) != 1 || moved.Moved[0].To != "Gold" || conv.AsString(f.get("Member", id)["membership_tier_id"]) != f.tierID {
		t.Fatalf("moved = %+v", moved)
	}

	// The same rule moves a member down again, but never below the tier of a
	// period the customer paid for.
	f.create("MembershipTier", map[string]any{"name": "Bronze", "status": "active", "points_required": 100})
	rule(map[string]any{"qualified_tier": "bronze", "discount_pct": 0.0, "renewal_allowed": true, "grace_days": 0.0})
	moved, err = f.memberships.MoveMembersUp(f.scope, struct{}{})
	f.must("move down", err)
	if len(moved.Moved) != 1 || moved.Moved[0].To != "Silver" || !moved.Moved[0].Down || conv.AsString(f.get("Member", id)["membership_tier_id"]) != silver {
		t.Fatalf("moved = %+v, want the member back on the tier they paid for", moved)
	}
	moved, err = f.memberships.MoveMembersUp(f.scope, struct{}{})
	f.must("look again", err)
	if len(moved.Moved) != 0 {
		t.Fatalf("moved = %+v, want a paid period to keep its tier", moved)
	}
}
