package service

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/service/sale"
	"github.com/LinearBits/linear-erp/internal/pkg/possettings"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// tierAuthPort reports a role of a till tier with its built-in cap.
type tierAuthPort struct {
	permissiveAuthPort
	tier string
	cap  float64
}

func (a tierAuthPort) CheckPermissionWithLimits(context.Context, string, string) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{MaxDiscountPercent: a.cap, DiscountTier: a.tier}, nil
}

// TestEnforceSaleDiscountAuthority_CompanyTierCap: Settings → POS "largest
// discount without approval" replaces the role's built-in cap for its till
// tier; a company that saved nothing keeps the built-in cap.
func TestEnforceSaleDiscountAuthority_CompanyTierCap(t *testing.T) {
	cases := []struct {
		name         string
		saved        map[string]any
		discount     float64
		wantApproval bool
	}{
		{"built-in 10% allows 10", nil, 10, false},
		{"built-in 10% refuses 15", nil, 15, true},
		{"raised to 20% allows 15", map[string]any{possettings.KeyMaxDiscountPctCashier: "20"}, 15, false},
		{"lowered to 5% refuses 8", map[string]any{possettings.KeyMaxDiscountPctCashier: 5.0}, 8, true},
		{"another tier's cap does not apply", map[string]any{possettings.KeyMaxDiscountPctManager: 50.0}, 15, true},
		{"an out-of-range cap keeps the built-in one", map[string]any{possettings.KeyMaxDiscountPctCashier: 150.0}, 15, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, ctx, _ := reconcileFixture(t, nil, func(m *testutil.MockEntityRepository) {
				for key, value := range tc.saved {
					m.Seed("SystemSetting", map[string]any{
						"id": key, "tenant_id": "tenant-test", "company_id": "company-test",
						"category": possettings.Category, "setting_key": key, "setting_value": value,
					})
				}
			})
			svc.auth = tierAuthPort{tier: possettings.TierCashier, cap: 10}
			p := saleParams{
				TenantID: "tenant-test", CompanyID: "company-test", SaleID: "s1", SessionID: "sess-1",
				Currency: "USD", Total: decimal.NewFromInt(100 - int64(tc.discount)),
			}
			_, err := svc.enforceSaleDiscountAuthority(ctx, 100, p, tc.discount, 0, nil, 0)
			if got := err != nil; got != tc.wantApproval {
				t.Fatalf("needs approval = %v (%v), want %v", got, err, tc.wantApproval)
			}
		})
	}
}

// TestCheckAcceptedTenders: a tender the company turned off in Settings → POS
// fails the sale; every tender is taken when nothing was saved.
func TestCheckAcceptedTenders(t *testing.T) {
	seedOff := func(keys ...string) func(*testutil.MockEntityRepository) {
		return func(m *testutil.MockEntityRepository) {
			for _, key := range keys {
				m.Seed("SystemSetting", map[string]any{
					"id": key, "tenant_id": "tenant-test", "company_id": "company-test",
					"category": possettings.Category, "setting_key": key, "setting_value": "false",
				})
			}
		}
	}
	paid := func(methods ...string) saleParams {
		p := saleParams{TenantID: "tenant-test", CompanyID: "company-test"}
		for _, m := range methods {
			p.Tenders = append(p.Tenders, sale.Tender{Method: m, Amount: decimal.NewFromInt(10)})
		}
		return p
	}
	svc, ctx, _ := reconcileFixture(t, nil, nil)
	for _, m := range []string{"cash", "card", "gift_card", "store_credit", "account_credit"} {
		if err := svc.checkAcceptedTenders(ctx, paid(m)); err != nil {
			t.Errorf("default settings refused %s: %v", m, err)
		}
	}
	svc, ctx, _ = reconcileFixture(t, nil, seedOff(possettings.KeyAcceptCard, possettings.KeyAcceptStoreCredit))
	for m, refused := range map[string]bool{"cash": false, "card": true, "visa": true, "gift_card": false, "store_credit": true, "account_credit": false} {
		if err := svc.checkAcceptedTenders(ctx, paid("cash", m)); (err != nil) != refused {
			t.Errorf("%s: err = %v, want refused %v", m, err, refused)
		}
	}

	// Offering a tender only shows its button: none is refused for being off.
	for _, m := range []string{"mobile_payment", "bank_transfer", "check"} {
		plain, plainCtx, _ := reconcileFixture(t, nil, seedOff(possettings.KeyOfferMobilePayment, possettings.KeyOfferBankTransfer, possettings.KeyOfferCheck))
		if err := plain.checkAcceptedTenders(plainCtx, paid(m)); err != nil {
			t.Errorf("%s is not offered, yet a caller may still send it: %v", m, err)
		}
	}
	if err := svc.checkAcceptedTenders(ctx, paid("mobile_payment")); err == nil {
		t.Error("with cards off a wallet that is not offered stays refused")
	}
	walletOnly, walletCtx, _ := reconcileFixture(t, nil, func(m *testutil.MockEntityRepository) {
		seedOff(possettings.KeyAcceptCard)(m)
		m.Seed("SystemSetting", map[string]any{
			"id": "wallet", "tenant_id": "tenant-test", "company_id": "company-test",
			"category": possettings.Category, "setting_key": possettings.KeyOfferMobilePayment, "setting_value": "true",
		})
	})
	if err := walletOnly.checkAcceptedTenders(walletCtx, paid("mobile_payment")); err != nil {
		t.Errorf("wallets are offered without cards, yet refused: %v", err)
	}

	// Gift cards follow the till's gift-card switch.
	features.RegisterCompanyFlags(giftCardsOff{})
	t.Cleanup(func() { features.RegisterCompanyFlags(nil) })
	if err := svc.checkAcceptedTenders(ctx, paid("gift_card")); err == nil {
		t.Error("a gift card was taken with gift cards switched off")
	}
}

type giftCardsOff struct{}

func (giftCardsOff) IsEnabled(_ context.Context, flag string) bool { return flag != "pos_gift_cards" }

// inputRecorder records the input of each logic evaluation.
type inputRecorder struct {
	inputs []map[string]any
	out    map[string]any
}

func (r *inputRecorder) Execute(_ context.Context, _ string, input map[string]any, _ string) (*runner.Result, error) {
	r.inputs = append(r.inputs, input)
	return &runner.Result{Output: r.out}, nil
}
func (*inputRecorder) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*inputRecorder) IsPublished(context.Context, string) (bool, error) { return true, nil }

// The return and void rules see the company's Settings → POS limits, and
// without a rule the void and price-override limits still apply.
func TestPosPolicies_SeeTheCompanyLimits(t *testing.T) {
	rules := possettings.Defaults
	rules.ReturnWindowDays, rules.ReturnChangeOfMindFeePct = 21, 9
	rules.VoidPinAboveCashier, rules.PriceOverridePinAbove = 1000, 40
	rec := &inputRecorder{out: map[string]any{"allowed": true, "requires_manager_pin": false}}
	runner.Register(rec)
	ctx := possettings.WithContext(tillScope("pos_cashier"), rules)
	EvaluatePOSReturnPolicy(ctx, 5, "damaged", 1, 50)
	EvaluatePOSOverringPolicy(ctx, 600, "", "void")
	runner.Register(nil)
	if got := rec.inputs[0]; got["return_window_days"] != 21 || got["return_change_of_mind_fee_pct"] != 9.0 {
		t.Errorf("return rule input = %v", got)
	}
	if got := rec.inputs[1]; got["void_pin_above_cashier"] != 1000.0 || got["price_override_pin_above"] != 40.0 {
		t.Errorf("void rule input = %v", got)
	}

	for _, tc := range []struct {
		amount   float64
		role, op string
		wantPIN  bool
	}{
		{1000, "cashier", "void", false},
		{1000.01, "cashier", "void", true},
		{1500, "supervisor", "void", false},
		{2500, "supervisor", "void", true},
		{40, "cashier", "price_override", false},
		{41, "cashier", "price_override", true},
		{99999, "manager", "void", false},
	} {
		if got := voidLimitPolicy(rules, tc.amount, tc.role, tc.op).RequiresManagerPin; got != tc.wantPIN {
			t.Errorf("%s %s %v: PIN = %v, want %v", tc.role, tc.op, tc.amount, got, tc.wantPIN)
		}
	}
}

// A sales order is checked against the same per-role cap as the till.
func TestSalesOrderConfirmGate_UsesTheCompanyTierCap(t *testing.T) {
	for _, tc := range []struct {
		saved any
		want  string
	}{
		{nil, salesOrderPendingApproval},
		{"20", salesOrderConfirmed},
	} {
		svc, repo, ctx := salesOrderApprovalFixture(t)
		repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "EGP", "prices_include_tax": true})
		if tc.saved != nil {
			repo.Seed("SystemSetting", map[string]any{"id": "cap", "tenant_id": "t1", "company_id": "c1",
				"category": possettings.Category, "setting_key": possettings.KeyMaxDiscountPctCashier, "setting_value": tc.saved})
		}
		svc.auth = tierAuthPort{tier: possettings.TierCashier, cap: 5}
		order := approvalOrder(114)
		order["subtotal"], order["tax_amount"] = 100.0, 14.0
		order["total"] = 102.6 // a 10% discount on the tax-inclusive price
		patch := map[string]any{"status": salesOrderConfirmed}
		if err := svc.salesOrderConfirmGate(ctx, order, patch); err != nil {
			t.Fatal(err)
		}
		if patch["status"] != tc.want {
			t.Fatalf("saved cap %v: status = %v, want %s", tc.saved, patch["status"], tc.want)
		}
	}
}

// TestCheckDiscountsAllowed: a manual discount is refused once the company
// turns discounts off at the till; promotions and zero discounts pass.
func TestCheckDiscountsAllowed(t *testing.T) {
	ctx := context.Background()
	if err := checkDiscountsAllowed(ctx, 0); err != nil {
		t.Fatalf("no discount refused: %v", err)
	}
	if err := checkDiscountsAllowed(ctx, 5); err != nil {
		t.Fatalf("discount refused with the default flag on: %v", err)
	}
	features.RegisterCompanyFlags(companyFlagsOff{})
	defer features.RegisterCompanyFlags(nil)
	if err := checkDiscountsAllowed(ctx, 5); err == nil {
		t.Fatal("a manual discount passed with discounts off")
	}
}

type companyFlagsOff struct{}

func (companyFlagsOff) IsEnabled(context.Context, string) bool { return false }
