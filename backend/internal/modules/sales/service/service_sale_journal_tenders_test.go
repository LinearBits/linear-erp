package service

import (
	"math"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
)

// TestSaleJournalBalancesForEveryTenderMix runs checkout's server tender
// resolution and the sale journal together: whatever the tender mix, the
// journal balances, the drawer is debited net of change, tax and tips are
// liabilities, gift cards sold are a liability, and revenue is the sale net
// of discounts and tax.
func TestSaleJournalBalancesForEveryTenderMix(t *testing.T) {
	giftCard := &types.Product{ProductType: "gift_card"}
	stocked := &types.Product{TrackInventory: true, CostPrice: 4}
	cases := []struct {
		name    string
		p       saleParams
		cogs    []saleCOGSLine
		want    map[string]float64 // net debit (+) / credit (-) per account
		wantErr bool
	}{
		{
			name: "cash with change",
			p: saleParams{Subtotal: dec(100), Tax: dec(15), Total: dec(115), PaymentMethod: "cash", AmountReceived: dec(200),
				Items: []types.ProcessSaleItem{{TaxTotal: dec(15), Taxes: []types.SaleLineTax{{RuleID: "vat", Amount: 15}}}}},
			want: map[string]float64{saleAcctCash: 115, saleAcctTaxPayable: -15, saleAcctRevenue: -100},
		},
		{
			name: "split cash and card, cash gives change",
			p: saleParams{Subtotal: dec(80), Total: dec(80), PaymentMethod: "split",
				PaymentDetails: []byte(`{"split_payments":[{"method":"card","amount":50},{"method":"cash","amount":40}]}`)},
			want: map[string]float64{saleAcctCardClearing: 50, saleAcctCash: 30, saleAcctRevenue: -80},
		},
		{
			name: "gift card redemption plus card",
			p: saleParams{Subtotal: dec(60), Total: dec(60), PaymentMethod: "card",
				PaymentDetails: []byte(`{"gift_card_redemptions":[{"card_id":"g1","amount":25}]}`)},
			want: map[string]float64{saleAcctGiftCard: 25, saleAcctCardClearing: 35, saleAcctRevenue: -60},
		},
		{
			name: "loyalty points plus cash",
			p: saleParams{Subtotal: dec(30), Total: dec(30), PaymentMethod: "cash", CustomerID: "c1",
				PaymentDetails: []byte(`{"loyalty":{"points_redeemed":500}}`)},
			want: map[string]float64{saleAcctLoyalty: 5, saleAcctCash: 25, saleAcctRevenue: -30},
		},
		{
			name: "on account (credit)",
			p:    saleParams{Subtotal: dec(40), Total: dec(40), PaymentMethod: "account_credit", CustomerID: "c1"},
			want: map[string]float64{saleAcctReceivable: 40, saleAcctRevenue: -40},
		},
		{
			name:    "on account without a customer is refused",
			p:       saleParams{Subtotal: dec(40), Total: dec(40), PaymentMethod: "on_account"},
			wantErr: true,
		},
		{
			name: "card with tip",
			p:    saleParams{Subtotal: dec(50), Tax: dec(5), Total: dec(55), TipAmount: dec(8), PaymentMethod: "card"},
			want: map[string]float64{saleAcctCardClearing: 63, saleAcctTipsPayable: -8, saleAcctTaxPayable: -5, saleAcctRevenue: -50},
		},
		{
			name: "discount and coupon reduce revenue",
			p: saleParams{Subtotal: dec(100), Discount: dec(25), Tax: dec(7.5), Total: dec(82.5), PaymentMethod: "cash", AmountReceived: dec(100),
				CouponCode: "SAVE10"},
			want: map[string]float64{saleAcctCash: 82.5, saleAcctTaxPayable: -7.5, saleAcctRevenue: -75},
		},
		{
			name: "tax of a fractional net",
			p: saleParams{Subtotal: dec(86.96), Tax: dec(13.04), Total: dec(100), PaymentMethod: "cash",
				Items: []types.ProcessSaleItem{{TaxTotal: dec(13.04), Taxes: []types.SaleLineTax{{RuleID: "vat15", Amount: 13.04}}}}},
			want: map[string]float64{saleAcctCash: 100, saleAcctTaxPayable: -13.04, saleAcctRevenue: -86.96},
		},
		{
			name: "multiple tax rules",
			p: saleParams{Subtotal: dec(200), Tax: dec(24), Total: dec(224), PaymentMethod: "card",
				Items: []types.ProcessSaleItem{{TaxTotal: dec(14), Taxes: []types.SaleLineTax{{RuleID: "vat14", Amount: 14}}}, {TaxTotal: dec(5), Taxes: []types.SaleLineTax{{RuleID: "levy5", Amount: 5}}}, {TaxTotal: dec(5), Taxes: []types.SaleLineTax{{RuleID: "vat14", Amount: 5}}}}},
			want: map[string]float64{saleAcctCardClearing: 224, saleAcctTaxPayable: -24, saleAcctRevenue: -200},
		},
		{
			name: "rounding: thirds of a cent land in revenue",
			p: saleParams{Subtotal: dec(10), Tax: dec(1.43), Total: dec(11.43), PaymentMethod: "split",
				PaymentDetails: []byte(`{"split_payments":[{"method":"card","amount":3.81},{"method":"mobile_payment","amount":3.81},{"method":"cash","amount":3.81}]}`),
				Items:          []types.ProcessSaleItem{{TaxTotal: dec(0.476), Taxes: []types.SaleLineTax{{RuleID: "a", Amount: 0.476}}}, {TaxTotal: dec(0.476), Taxes: []types.SaleLineTax{{RuleID: "a", Amount: 0.476}}}, {TaxTotal: dec(0.478), Taxes: []types.SaleLineTax{{RuleID: "b", Amount: 0.478}}}}},
			want: map[string]float64{saleAcctCardClearing: 7.62, saleAcctCash: 3.81, saleAcctTaxPayable: -1.43, saleAcctRevenue: -10},
		},
		{
			name: "gift card sold at the till is a liability, not revenue",
			p: saleParams{Subtotal: dec(70), Total: dec(70), PaymentMethod: "cash",
				ProductByID: map[string]*types.Product{"gc": giftCard, "sku": stocked},
				Items: []types.ProcessSaleItem{
					{ProductID: "gc", Quantity: 1, LineTotal: dec(50)},
					{ProductID: "sku", Quantity: 2, LineTotal: dec(20)},
				}},
			cogs: []saleCOGSLine{{ProductID: "sku", Quantity: 2, UnitCost: 4}},
			want: map[string]float64{saleAcctCash: 70, saleAcctGiftCard: -50, saleAcctRevenue: -20, saleAcctCOGS: 8, saleAcctInventory: -8},
		},
		{
			name: "gift card bought with a gift card nets the liability",
			p: saleParams{Subtotal: dec(25), Total: dec(25), PaymentMethod: "cash",
				PaymentDetails: []byte(`{"gift_card_redemptions":[{"card_id":"g1","amount":25}]}`),
				ProductByID:    map[string]*types.Product{"gc": giftCard},
				Items:          []types.ProcessSaleItem{{ProductID: "gc", Quantity: 1, LineTotal: dec(25)}}},
			want: map[string]float64{saleAcctGiftCard: 0, saleAcctRevenue: 0},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.p.InvoiceNumber = "S-1"
			resolved, err := resolveSaleTenders(c.p, defaultLoyaltyRedemptionRate)
			if c.wantErr {
				if err == nil {
					t.Fatal("want the tender mix refused")
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveSaleTenders: %v", err)
			}
			lines := saleJournalLines(resolved, c.cogs)
			debit, credit, got := journalTotals(lines)
			if math.Abs(debit-credit) > 0.001 {
				t.Fatalf("unbalanced: debit %v credit %v (%+v)", debit, credit, lines)
			}
			// Tenders are net of change and cover exactly the amount due.
			due := resolved.Total.Add(resolved.TipAmount).InexactFloat64()
			var tendered float64
			for _, tl := range resolved.Tenders {
				tendered += tl.Amount.InexactFloat64()
			}
			if math.Abs(tendered-due) > 0.011 {
				t.Errorf("tenders %v, want the amount due %v", tendered, due)
			}
			for acct, want := range c.want {
				if math.Abs(got[acct]-want) > 0.001 {
					t.Errorf("%s = %v, want %v (%+v)", acct, got[acct], want, lines)
				}
			}
			for _, l := range lines {
				if l.Debit < 0 || l.Credit < 0 || (l.Debit > 0 && l.Credit > 0) {
					t.Errorf("malformed line %+v", l)
				}
				if l.Debit != money.Round(l.Debit, 2) || l.Credit != money.Round(l.Credit, 2) {
					t.Errorf("sub-cent amount on %+v", l)
				}
			}
		})
	}
}
