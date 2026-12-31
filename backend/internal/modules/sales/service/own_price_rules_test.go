package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type ruleTable = map[string]func(input map[string]any) map[string]any

// ringUp checks out one product of 100 with a discount typed on its line, by
// somebody whose own limit is 10%. The product may not go under 95.
func ringUp(t *testing.T, role string, discount float64, change func(*saleParams)) error {
	t.Helper()
	svc, ctx, repo := reconcileFixture(t, nil, func(m *testutil.MockEntityRepository) {
		m.Seed("Product", map[string]any{"id": "prod-floor", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Lamp", "price": 100.0, "min_price": 95.0})
	})
	svc.auth = cappedAuthPort{maxDiscount: 10}
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: "tenant-test", CompanyID: "company-test", UserID: "user-test", Role: role})
	p := reconcileParams([]reconcileLine{{product: "prod-a", qty: 1, discount: discount}}, discount, 0, nil)
	p.SessionID = "sess-1"
	if change != nil {
		change(&p)
	}
	_, err := svc.reconcileSaleTotals(ctx, repo, p)
	return err
}

func wantApproval(t *testing.T, err error, want string) {
	t.Helper()
	wantRefusal(t, err, want)
	if want == "" {
		return
	}
	details, message, ok := approvalRequiredDetails(err)
	if !ok || message != want || details["approval_action"] != approval.ActionApplyDiscount || details["resource_id"] != "sess-1" {
		t.Fatalf("refused with %q and %v, want an approval asked for with %q", message, details, want)
	}
}

func TestOverringRule_HoldsAPriceCutAndADiscount(t *testing.T) {
	newPrice := func(p *saleParams) { p.Items[0].PriceOverride = true }
	table := ruleTable{posOverringPolicyLogicKey: func(in map[string]any) map[string]any {
		amount := conv.ToFloat64(in["amount"])
		switch in["operation"] {
		case "price_override":
			return map[string]any{"requires_manager_pin": amount > 3, "rejection_reason": "Sara sets the prices."}
		case "discount":
			return map[string]any{"requires_manager_pin": amount > 6 && in["cashier_role"] == "cashier", "rejection_reason": ""}
		}
		return map[string]any{"requires_manager_pin": false}
	}}
	for _, tc := range []struct {
		name, source, role string
		discount           float64
		change             func(*saleParams)
		want               string
	}{
		{"a small price cut", "company", "pos_cashier", 2, newPrice, ""},
		{"a larger price cut", "company", "pos_cashier", 5, newPrice, "Sara sets the prices"},
		{"the same money as a discount", "company", "pos_cashier", 5, nil, ""},
		{"a larger discount", "company", "pos_cashier", 8, nil, "a manager has to approve this discount"},
		{"a discount of a role the rule lets go", "company", "pos_supervisor", 8, nil, ""},
		{"a price cut of an administrator", "company", "tenant_admin", 5, newPrice, "Sara sets the prices"},
		{"a workspace's rule", "tenant", "pos_cashier", 5, newPrice, "Sara sets the prices"},
		{"the platform's example", "platform", "pos_cashier", 8, newPrice, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rules := publish(t, tc.source, table)
			wantApproval(t, ringUp(t, tc.role, tc.discount, tc.change), tc.want)
			if asked := len(rules.asked[posOverringPolicyLogicKey]); tc.source == "platform" && asked != 0 {
				t.Fatalf("the platform's example was asked %d times", asked)
			}
		})
	}
}

func TestDiscountRule_DecidesWithinTheLimitToo(t *testing.T) {
	answer := func(auto, manager bool, reason string) ruleTable {
		return ruleTable{salesDiscountApprovalLogicKey: always(map[string]any{
			"auto_approve": auto, "requires_manager": manager, "rejection_reason": reason,
		})}
	}
	for _, tc := range []struct {
		name, source, role string
		table              ruleTable
		discount           float64
		want               string
	}{
		{"lets a small discount go", "company", "pos_cashier", answer(true, false, ""), 5, ""},
		{"holds a small discount", "company", "pos_cashier", answer(false, true, "Ask before any discount."), 5, "Ask before any discount"},
		{"holds it without a reason", "company", "pos_cashier", answer(false, true, ""), 5, "a manager has to approve this discount"},
		{"a manager is needed although it approves", "company", "pos_cashier", answer(true, true, "Two people"), 5, "Two people"},
		{"lets one over the limit go", "company", "pos_cashier", answer(true, false, ""), 30, ""},
		{"a manager is needed over the limit", "company", "pos_cashier", answer(true, true, "Two people"), 30, "Two people"},
		{"over the limit without a reason", "company", "pos_cashier", answer(false, true, ""), 30, "a 30% discount is over your 10% limit; it needs approval"},
		{"holds an administrator's", "company", "tenant_admin", answer(false, true, "Ask the owner"), 5, "Ask the owner"},
		{"the platform's example within the limit", "platform", "pos_cashier", answer(false, true, "Above your limit"), 5, ""},
		{"the platform's example over it", "platform", "pos_cashier", answer(false, true, "Above your limit"), 30, "a 30% discount is over your 10% limit; it needs approval"},
		{"the platform's example and an administrator", "platform", "tenant_admin", answer(false, true, "Above your limit"), 30, ""},
		// Tables written before the rule was told the limit.
		{"a copy of the platform's example within the limit", "company", "pos_cashier", answer(false, true, overDiscountLimitReason), 5, ""},
		{"a copy of the platform's example over it", "company", "pos_cashier", answer(false, true, overDiscountLimitReason), 30, "This discount is above your limit. A manager or supervisor must approve it"},
		{"a copy of the platform's example and an administrator", "company", "tenant_admin", answer(false, true, overDiscountLimitReason), 30, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			publish(t, tc.source, tc.table)
			wantApproval(t, ringUp(t, tc.role, tc.discount, nil), tc.want)
		})
	}
}

func TestDiscountRule_IsToldThePersonsLimit(t *testing.T) {
	for role, limit := range map[string]float64{"pos_cashier": 10, "tenant_admin": 100} {
		rules := publish(t, "company", ruleTable{salesDiscountApprovalLogicKey: func(in map[string]any) map[string]any {
			return map[string]any{"auto_approve": conv.ToFloat64(in["discount_pct"]) <= conv.ToFloat64(in["role_limit_pct"]), "requires_manager": false}
		}})
		wantApproval(t, ringUp(t, role, 5, nil), "")
		if got := rules.last(t, salesDiscountApprovalLogicKey); got["role_limit_pct"] != limit || got["discount_pct"] != 5.0 {
			t.Errorf("%s: the rule was told %v, want a limit of %v", role, got, limit)
		}
	}
}

// What a rule holds goes through once somebody else approved it, as a discount
// over the limit does.
func TestOwnRules_AnotherPersonApproves(t *testing.T) {
	approval.SetSigningSecret("test-secret")
	approval.SetNonceStore(nil)
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })
	publish(t, "company", ruleTable{
		posOverringPolicyLogicKey:     always(map[string]any{"requires_manager_pin": true, "rejection_reason": "Not alone"}),
		salesDiscountApprovalLogicKey: always(map[string]any{"auto_approve": false, "requires_manager": true}),
	})
	for approver, want := range map[string]string{"mgr-1": "", "user-test": "you cannot approve your own discount"} {
		amount := 5.0
		token, err := approval.Issue(approver, "tenant-test", "company-test", approval.Binding{
			Action: approval.ActionApplyDiscount, ResourceID: "sess-1", Amount: &amount,
		}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		wantRefusal(t, ringUp(t, "tenant_admin", amount, func(p *saleParams) { p.DiscountApprovalToken = token }), want)
	}
}

func TestMinPriceRule_DecidesForEverybody(t *testing.T) {
	lamp := func(p *saleParams) { p.Items[0].ProductID = "prod-floor" }
	below := "Lamp would sell below its minimum price; it needs approval"
	// The rule's graph hands its input through beside the table's answer.
	graph := func(answer map[string]any) ruleTable {
		return ruleTable{minPriceGuardLogicKey: func(in map[string]any) map[string]any {
			out := map[string]any{}
			for _, part := range []map[string]any{in, answer} {
				for k, v := range part {
					out[k] = v
				}
			}
			return out
		}}
	}
	for _, tc := range []struct {
		name, source, role string
		table              ruleTable
		discount           float64
		want               string
	}{
		{"not allowed, with a reason", "company", "pos_cashier", graph(map[string]any{"allowed": false, "reason": "Below what it cost."}), 3, "Lamp: Below what it cost"},
		{"not allowed, without one", "company", "pos_cashier", graph(map[string]any{"allowed": false}), 3, below},
		{"an administrator", "company", "tenant_admin", graph(map[string]any{"allowed": false, "reason": "Below what it cost"}), 3, "Lamp: Below what it cost"},
		{"allowed under the product's minimum", "company", "pos_cashier", graph(map[string]any{"allowed": true}), 8, ""},
		{"a lower floor of its own", "company", "pos_cashier", graph(map[string]any{"allowed": true, "floor_price": 90.0}), 8, ""},
		{"a higher floor of its own", "company", "pos_cashier", graph(map[string]any{"allowed": true, "floor_price": 99.0}), 3, below},
		{"a higher floor and an administrator", "company", "tenant_admin", graph(map[string]any{"allowed": true, "floor_price": 99.0}), 3, below},
		{"the platform's table under the minimum", "platform", "pos_cashier", graph(map[string]any{"allowed": false, "floor_price": 95.0, "reason": belowMinPriceCode}), 8, below},
		{"the platform's table and an administrator", "platform", "tenant_admin", graph(map[string]any{"allowed": false, "floor_price": 95.0, "reason": belowMinPriceCode}), 8, ""},
		{"the platform's table above the minimum", "platform", "pos_cashier", graph(map[string]any{"allowed": true, "floor_price": 95.0}), 3, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			publish(t, tc.source, tc.table)
			wantApproval(t, ringUp(t, tc.role, tc.discount, lamp), tc.want)
		})
	}
}

// fixedRate is a company that has one exchange rate.
type fixedRate struct {
	plugincaps.FinanceLookupPort
	rate float64
}

func (r fixedRate) ExchangeRateOn(context.Context, string, string, string, string, time.Time) (float64, time.Time, bool, error) {
	return r.rate, time.Now(), r.rate > 0, nil
}

func TestSalesOrder_OwnRulesHoldItForEverybody(t *testing.T) {
	priceRule := ruleTable{minPriceGuardLogicKey: func(in map[string]any) map[string]any {
		return map[string]any{"allowed": conv.ToFloat64(in["final_price"]) >= 98, "reason": "Never under 98"}
	}}
	discountRule := ruleTable{salesDiscountApprovalLogicKey: func(in map[string]any) map[string]any {
		return map[string]any{"auto_approve": conv.ToFloat64(in["discount_pct"]) < 2, "requires_manager": false, "rejection_reason": "More than 2% off"}
	}}
	discounted := func(order map[string]any) {
		line := order["items"].([]any)[0].(map[string]any)
		line["discount"], line["subtotal"] = 5.0, 95.0
		order["subtotal"], order["total"] = 95.0, 95.0
	}
	inDollars := func(order map[string]any) {
		line := order["items"].([]any)[0].(map[string]any)
		line["unit_price"], line["subtotal"] = 2.0, 2.0
		order["subtotal"], order["total"], order["currency"] = 2.0, 2.0, "USD"
	}
	for _, tc := range []struct {
		name, source, role string
		table              ruleTable
		change             func(map[string]any)
		rate               float64
		want               string
	}{
		{"a price the rule allows", "company", "supervisor", priceRule, nil, 0, ""},
		{"a price it does not", "company", "supervisor", priceRule, discounted, 0, "Bolt: Never under 98"},
		{"an administrator's price", "company", "tenant_admin", priceRule, discounted, 0, "Bolt: Never under 98"},
		{"a discount within the limit", "company", "supervisor", discountRule, discounted, 0, "More than 2% off"},
		{"an administrator's discount", "company", "tenant_admin", discountRule, discounted, 0, "More than 2% off"},
		{"another currency, compared in the company's", "company", "tenant_admin", priceRule, inDollars, 50, ""},
		{"another currency at a low rate", "company", "tenant_admin", priceRule, inDollars, 40, "Bolt: Never under 98"},
		{"the platform's example", "platform", "supervisor", discountRule, discounted, 0, ""},
		{"the platform's example and an administrator", "platform", "tenant_admin", discountRule, discounted, 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _, _ := salesOrderApprovalFixture(t)
			svc.auth = cappedAuthPort{maxDiscount: 10}
			svc.financeLookup = fixedRate{rate: tc.rate}
			publish(t, tc.source, tc.table)
			order := approvalOrder(100)
			if tc.change != nil {
				tc.change(order)
			}
			reasons, err := svc.salesOrderApprovalReasons(testutil.ScopedContext(t, "t1", "c1", "u-1", tc.role), order)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(reasons, "; "); got != tc.want {
				t.Fatalf("waits for %q, want %q", got, tc.want)
			}
		})
	}
	t.Run("another currency without a rate fails closed", func(t *testing.T) {
		svc, _, _ := salesOrderApprovalFixture(t)
		svc.auth = cappedAuthPort{maxDiscount: 10}
		svc.financeLookup = fixedRate{rate: 0}
		publish(t, "company", priceRule)
		order := approvalOrder(100)
		inDollars(order)
		if _, err := svc.salesOrderApprovalReasons(testutil.ScopedContext(t, "t1", "c1", "u-1", "tenant_admin"), order); err == nil {
			t.Fatal("expected error when foreign-currency order has no exchange rate")
		}
	})
}

// Nobody can approve a quotation, so a price the company's rule does not allow
// stops it from going out, by hand or by email, whoever sends it.
func TestQuotation_IsNotSentAtAPriceTheRuleForbids(t *testing.T) {
	const refused = "Tea: Never under 50. Change the price before you send the quotation"
	table := ruleTable{minPriceGuardLogicKey: func(in map[string]any) map[string]any {
		return map[string]any{"allowed": conv.ToFloat64(in["final_price"]) >= 50, "reason": "Never under 50"}
	}}
	for source, want := range map[string]string{"company": refused, "platform": ""} {
		h, mailer := newReceiptHarness(t, permissiveAuthPort{})
		seedEmailDocuments(h)
		h.repo.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "name": "Tea", "price": 50.0, "min_price": 40.0})
		ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "tenant_admin")
		publish(t, source, table)

		_, err := h.svc.EmailSalesDocument(ctx, EmailSalesDocumentRequest{Document: "quotation", ID: "q1"})
		wantRefusal(t, err, want)
		if sent := len(mailer.sent); (want == "") != (sent == 1) {
			t.Fatalf("%s rule: %d emails were sent", source, sent)
		}
		hooks := salesDocumentHooks{deps: h.svc.deps, doc: quotationDocument, beforeSend: h.svc.refuseQuotationPrices}
		wantRefusal(t, hooks.normalizeUpdate(ctx, "q2", map[string]any{"status": "sent"}), want)
	}
}

func TestGiftCardRule_IsToldTheCustomersTier(t *testing.T) {
	table := ruleTable{giftCardRulesLogicKey: func(in map[string]any) map[string]any {
		return map[string]any{"allowed": in["customer_tier"] == "gold", "reason": "Gold members only"}
	}}
	for _, tc := range []struct{ name, source, customer, tier, want string }{
		{"a gold customer", "company", "c-gold", "gold", ""},
		{"a customer without an account", "company", "c-new", "", "Gold members only"},
		{"a walk-in", "company", "", "", "Gold members only"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, ctx, _ := reconcileFixture(t, nil, func(m *testutil.MockEntityRepository) {
				m.Seed("LoyaltyAccount", map[string]any{"id": "la-1", "tenant_id": "tenant-test", "company_id": "company-test", "customer_id": "c-gold", "tier": " Gold"})
			})
			svc.giftCards = &recordingGiftCardCharges{}
			rules := publish(t, tc.source, table)
			p := saleParams{SaleID: "s1", TenantID: "tenant-test", CompanyID: "company-test", CustomerID: tc.customer, Total: decimal.NewFromInt(50)}
			wantRefusal(t, svc.applyGiftCardRedemptions(ctx, p, []giftCardCharge{{cardID: "g1", amount: decimal.NewFromInt(20)}}), tc.want)
			if got := rules.last(t, giftCardRulesLogicKey)["customer_tier"]; got != tc.tier {
				t.Fatalf("the rule was told the tier %q, want %q", got, tc.tier)
			}
		})
	}
}

func TestTipRule_IsAskedBeforeTheSaleIsBooked(t *testing.T) {
	answer := func(out map[string]any) ruleTable { return ruleTable{tipsGuardPolicyLogicKey: always(out)} }
	offline := time.Now()
	for _, tc := range []struct {
		name, source, role string
		table              ruleTable
		queued             *time.Time
		want               string
	}{
		{"a tip within the policy", "company", "pos_cashier", answer(map[string]any{"allowed": true, "requires_approval": false, "max_tip_pct": 40.0}), nil, ""},
		{"a tip it refuses", "company", "pos_cashier", answer(map[string]any{"allowed": false, "reason": "tip_exceeds_order_total"}), nil, "This tip cannot be taken: tip exceeds order total. Enter a smaller tip."},
		{"a tip over its largest share", "company", "tenant_admin", answer(map[string]any{"allowed": true, "max_tip_pct": 20.0}), nil, "The tip is 40% of the sale and at most 20% is taken. Enter a smaller tip."},
		{"a tip a supervisor has to take", "company", "pos_cashier", answer(map[string]any{"allowed": true, "requires_approval": true, "reason": "unusually_high_tip"}), nil, "This tip needs a supervisor or a manager: unusually high tip. Enter a smaller tip, or let one of them complete the sale."},
		{"taken by a supervisor", "company", "pos_supervisor", answer(map[string]any{"allowed": true, "requires_approval": true}), nil, ""},
		{"a sale taken offline", "company", "pos_cashier", answer(map[string]any{"allowed": false}), &offline, ""},
		{"the platform's example", "platform", "pos_cashier", answer(map[string]any{"allowed": false}), nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &DefaultService{auth: authztest.RealAuthorizationPort()}
			rules := publish(t, tc.source, tc.table)
			p := saleParams{Total: decimal.NewFromInt(50), TipAmount: decimal.NewFromInt(20), QueuedAt: tc.queued}
			err := svc.checkSaleTip(tillScope(tc.role), p)
			if got := messageOf(err); got != tc.want {
				t.Fatalf("answered %q, want %q", got, tc.want)
			}
			if tc.want == "" {
				return
			}
			in := rules.last(t, tipsGuardPolicyLogicKey)
			if in["operation"] != "checkout" || in["tip_amount"] != 20.0 || in["sale_total"] != 50.0 || in["tip_pct"] != 40.0 || in["payout_amount"] != 0.0 {
				t.Fatalf("the rule was told %v", in)
			}
		})
	}
	publish(t, "company", answer(map[string]any{"allowed": false}))
	if err := (&DefaultService{}).checkSaleTip(tillScope("pos_cashier"), saleParams{Total: decimal.NewFromInt(50)}); err != nil {
		t.Fatalf("a sale without a tip: %v", err)
	}
}

func messageOf(err error) string {
	var app *apperr.AppError
	if errors.As(err, &app) {
		return app.Message
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

// pricingRuleFixture is a company in Egypt with a wholesale customer from Sudan,
// who is also a gold member, and one it knows nothing about.
func pricingRuleFixture(t *testing.T) (*DefaultService, context.Context) {
	t.Helper()
	isolatePricingTestGlobals(t)
	repo := testutil.NewMockEntityRepository()
	for _, row := range []struct {
		entity string
		values map[string]any
	}{
		{"Company", map[string]any{"id": "c1", "currency": "EGP", "country": "Egypt"}},
		{"Product", map[string]any{"id": "p1", "name": "Bolt", "price": 100.0}},
		{"CustomerGroup", map[string]any{"id": "g1", "name": "Wholesale", "is_active": true}},
		{"Customer", map[string]any{"id": "cust-1", "full_name": "Ada", "customer_group_id": "g1", "price_list_id": "pl1", "country": "Sudan"}},
		{"Customer", map[string]any{"id": "cust-2", "full_name": "Bea"}},
		{"Member", map[string]any{"id": "m1", "customer_id": "cust-1", "membership_tier_id": "gold", "status": "active"}},
		{"MembershipTier", map[string]any{"id": "gold", "discount_percent": 10.0, "status": "active"}},
	} {
		row.values["tenant_id"], row.values["company_id"] = "t1", "c1"
		repo.Seed(row.entity, row.values)
	}
	port := crud.NewCRUDPort(repo)
	svc := newService(depstest.Complete(pluginkit.ServiceDeps{CRUD: port, Registry: salesTestRegistry(port)}), newMockSaleStore(repo))
	return svc, tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
}

func TestPricingRule_IsToldAboutTheCustomer(t *testing.T) {
	chosen, none := "pl2", ""
	for _, tc := range []struct {
		name string
		req  types.ResolvePriceRequest
		want map[string]any
	}{
		{"a customer with a group at the till", types.ResolvePriceRequest{Channel: "pos", CustomerID: "cust-1"}, map[string]any{
			"channel": "pos", "customer_group_id": "g1", "customer_group": "Wholesale", "region": "Sudan", "price_list_id": "pl1", "member_discount_pct": 10.0,
		}},
		{"a customer without one", types.ResolvePriceRequest{Channel: "pos", CustomerID: "cust-2"}, map[string]any{
			"channel": "pos", "customer_group_id": "", "customer_group": "", "region": "Egypt", "price_list_id": "", "member_discount_pct": 0.0,
		}},
		{"nobody named", types.ResolvePriceRequest{Channel: "pos"}, map[string]any{
			"channel": "pos", "customer_group_id": "", "customer_group": "", "region": "Egypt", "price_list_id": "", "member_discount_pct": 0.0,
		}},
		{"a list chosen for the sale", types.ResolvePriceRequest{Channel: "pos", CustomerID: "cust-1", ActivePriceListID: &chosen}, map[string]any{"price_list_id": "pl2"}},
		{"base prices chosen for the sale", types.ResolvePriceRequest{Channel: "pos", CustomerID: "cust-1", ActivePriceListID: &none}, map[string]any{"price_list_id": ""}},
		{"what the request says goes first", types.ResolvePriceRequest{Channel: "pos", CustomerID: "cust-1", Region: "Kenya", PriceListID: "pl3"}, map[string]any{
			"region": "Kenya", "price_list_id": "pl3", "customer_group": "Wholesale",
		}},
		{"the order desk", types.ResolvePriceRequest{Channel: "sales_order", CustomerID: "cust-1"}, map[string]any{"channel": "sales", "customer_group": "Wholesale"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, ctx := pricingRuleFixture(t)
			rules := publish(t, "company", ruleTable{pricingResolveLogicKey: always(map[string]any{"product_id": "p1", "final_price": 77.0})})
			tc.req.ProductID, tc.req.Quantity = "p1", 1
			out, err := svc.ResolvePrice(ctx, tc.req)
			if err != nil || out.FinalPrice.InexactFloat64() != 77 {
				t.Fatalf("priced at %+v, %v; want the rule's 77", out, err)
			}
			got := rules.last(t, pricingResolveLogicKey)
			for field, want := range tc.want {
				if got[field] != want {
					t.Errorf("%s = %#v, want %#v", field, got[field], want)
				}
			}
		})
	}
}

// The platform's rule is an example: it is asked at the till as before, prices
// nothing, and is told nothing more.
func TestPricingRule_ThePlatformsExamplePricesNothing(t *testing.T) {
	for channel, asked := range map[string]int{"pos": 1, "sales_order": 0, "back-office": 0} {
		svc, ctx := pricingRuleFixture(t)
		rules := publish(t, "platform", ruleTable{pricingResolveLogicKey: always(map[string]any{"product_id": "p1", "final_price": 77.0})})
		out, err := svc.ResolvePrice(ctx, types.ResolvePriceRequest{ProductID: "p1", Quantity: 1, CustomerID: "cust-1", Channel: channel})
		if err != nil || out.FinalPrice.InexactFloat64() != 90 {
			t.Fatalf("%s: priced at %+v, %v; want the member's 90", channel, out, err)
		}
		inputs := rules.asked[pricingResolveLogicKey]
		if len(inputs) != asked {
			t.Fatalf("%s: asked %d times, want %d", channel, len(inputs), asked)
		}
		for _, in := range inputs {
			if _, told := in["customer_group"]; told || in["customer_group_id"] != "" {
				t.Fatalf("%s: the example was told %v", channel, in)
			}
		}
	}
}

func TestPricingRule_ItsLineTotalIsCharged(t *testing.T) {
	for _, tc := range []struct {
		name            string
		answer          map[string]any
		quantity        float64
		unit, lineTotal float64
	}{
		{"three for ten", map[string]any{"final_price": 4.0, "line_total": 10.0}, 3, 3.333, 10},
		{"a total the unit price makes", map[string]any{"final_price": 4.0, "line_total": 12.0}, 3, 4, 12},
		{"no total", map[string]any{"final_price": 4.0}, 3, 4, 12},
		{"a pack for nothing", map[string]any{"final_price": 4.0, "line_total": 0.0}, 3, 0, 0},
		{"a weight", map[string]any{"final_price": 9.99, "line_total": 4.0}, 0.333, 12.01, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, ctx := pricingRuleFixture(t)
			tc.answer["product_id"] = "p1"
			publish(t, "company", ruleTable{pricingResolveLogicKey: always(tc.answer)})
			out, err := svc.ResolvePrice(ctx, types.ResolvePriceRequest{ProductID: "p1", Quantity: tc.quantity, Channel: "pos"})
			if err != nil {
				t.Fatal(err)
			}
			charged := out.FinalPrice.Mul(decimal.NewFromFloat(tc.quantity)).Round(2).InexactFloat64()
			if out.FinalPrice.InexactFloat64() != tc.unit || charged != tc.lineTotal {
				t.Fatalf("unit %v comes to %v, want %v and %v", out.FinalPrice, charged, tc.unit, tc.lineTotal)
			}
			unit, err := svc.saleLineUnitPrice(ctx, saleParams{TenantID: "t1", CompanyID: "c1"}, types.ProcessSaleItem{ProductID: "p1", Quantity: tc.quantity})
			if err != nil || unit != tc.unit {
				t.Fatalf("the sale charges %v each, %v; want %v", unit, err, tc.unit)
			}
		})
	}
}
