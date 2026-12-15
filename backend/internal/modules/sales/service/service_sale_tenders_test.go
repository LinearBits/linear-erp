package service

import (
	"context"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/service/sale"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func decf(v float64) decimal.Decimal { return decimal.NewFromFloat(v) }

func tendersByMethod(ts []sale.Tender) map[string]float64 {
	out := map[string]float64{}
	for _, t := range ts {
		out[t.Method] += t.Amount.InexactFloat64()
	}
	return out
}

func TestResolveSaleTenders(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name        string
		p           saleParams
		rate        float64
		wantErr     string
		wantTenders map[string]float64
		wantCash    float64
		wantCard    float64
		wantChange  float64
		wantAccount float64
	}{
		{
			name:        "cash with change is recorded net of change",
			p:           saleParams{Total: decf(38), PaymentMethod: "cash", AmountReceived: decf(50), ChangeGiven: decf(99)},
			wantTenders: map[string]float64{"cash": 38},
			wantCash:    38, wantChange: 12,
		},
		{
			name:        "sub-cent weighed-goods total is tendered in cents",
			p:           saleParams{Total: decf(0.99567), PaymentMethod: "card"},
			wantTenders: map[string]float64{"card": 1},
			wantCard:    1,
		},
		{
			name:        "sub-cent total gives whole-cent change",
			p:           saleParams{Total: decf(0.99567), PaymentMethod: "cash", AmountReceived: decf(1)},
			wantTenders: map[string]float64{"cash": 1},
			wantCash:    1,
		},
		{
			name:    "cash below amount due is rejected",
			p:       saleParams{Total: decf(38), PaymentMethod: "cash", AmountReceived: decf(30)},
			wantErr: "cash received",
		},
		{
			name: "gift card and loyalty settle part of a cash sale",
			p: saleParams{
				Total: decf(100), PaymentMethod: "cash", AmountReceived: decf(60), CustomerID: "c1",
				PaymentDetails: []byte(`{"gift_card_redemptions":[{"card_id":"gc1","amount":30}],"loyalty":{"points_redeemed":1000}}`),
			},
			rate:        0.01,
			wantTenders: map[string]float64{"cash": 60, "gift_card": 30, "loyalty_points": 10},
			wantCash:    60,
		},
		{
			name: "a loyalty discount above the points' value is refused",
			p: saleParams{
				Total: decf(100), PaymentMethod: "cash", AmountReceived: decf(90), CustomerID: "c1",
				PaymentDetails: []byte(`{"loyalty":{"points_redeemed":1000,"discount":20}}`),
			},
			rate:    0.01,
			wantErr: "worth 10.00 at the program rate, not 20.00",
		},
		{
			name: "the client's matching loyalty figures are accepted",
			p: saleParams{
				Total: decf(100), PaymentMethod: "cash", AmountReceived: decf(90), CustomerID: "c1",
				PaymentDetails: []byte(`{"loyalty":{"points_redeemed":1000,"discount":10}}`),
			},
			rate:        0.01,
			wantTenders: map[string]float64{"cash": 90, "loyalty_points": 10},
			wantCash:    90,
		},
		{
			name: "points worth more than what gift cards leave to pay are refused",
			p: saleParams{
				Total: decf(40), PaymentMethod: "cash", CustomerID: "c1",
				PaymentDetails: []byte(`{"gift_card_redemptions":[{"card_id":"gc1","amount":35}],"loyalty":{"points_redeemed":1000}}`),
			},
			rate:    0.01,
			wantErr: "exceed the 5.00 left to pay after gift cards",
		},
		{
			name: "points worth exactly what is left settle the sale",
			p: saleParams{
				Total: decf(40), PaymentMethod: "cash", CustomerID: "c1",
				PaymentDetails: []byte(`{"gift_card_redemptions":[{"card_id":"gc1","amount":30}],"loyalty":{"points_redeemed":1000}}`),
			},
			rate:        0.01,
			wantTenders: map[string]float64{"gift_card": 30, "loyalty_points": 10},
		},
		{
			name: "single split mirroring the payment method is single tender",
			p: saleParams{
				Total: decf(20), PaymentMethod: "card",
				PaymentDetails: []byte(`{"split_payments":[{"method":"card","amount":20}]}`),
			},
			wantTenders: map[string]float64{"card": 20},
			wantCard:    20,
		},
		{
			name: "single card split shortfall is rejected",
			p: saleParams{
				Total: decf(20), PaymentMethod: "card",
				PaymentDetails: []byte(`{"split_payments":[{"method":"card","amount":5}]}`),
			},
			wantErr: "single split amount",
		},
		{
			name: "single card split excess is rejected",
			p: saleParams{
				Total: decf(20), PaymentMethod: "card",
				PaymentDetails: []byte(`{"split_payments":[{"method":"card","amount":25}]}`),
			},
			wantErr: "single split amount",
		},
		{
			name: "single cash split amount determines change",
			p: saleParams{
				Total: decf(20), PaymentMethod: "cash",
				PaymentDetails: []byte(`{"split_payments":[{"method":"cash","amount":25}]}`),
			},
			wantTenders: map[string]float64{"cash": 20},
			wantCash:    20, wantChange: 5,
		},
		{
			name: "single cash split shortfall is rejected",
			p: saleParams{
				Total: decf(20), PaymentMethod: "cash",
				PaymentDetails: []byte(`{"split_payments":[{"method":"cash","amount":5}]}`),
			},
			wantErr: "cash received",
		},
		{
			name: "single cash split conflicts with amount received",
			p: saleParams{
				Total: decf(20), PaymentMethod: "cash", AmountReceived: decf(30),
				PaymentDetails: []byte(`{"split_payments":[{"method":"cash","amount":25}]}`),
			},
			wantErr: "single cash split amount",
		},
		{
			name: "single split method must match payment method",
			p: saleParams{
				Total: decf(20), PaymentMethod: "card",
				PaymentDetails: []byte(`{"split_payments":[{"method":"cash","amount":20}]}`),
			},
			wantErr: "payment method does not match",
		},
		{
			name: "gift card split matches redeemed value",
			p: saleParams{
				Total: decf(100), PaymentMethod: "card", CustomerID: "c1",
				PaymentDetails: []byte(`{"gift_card_redemptions":[{"card_id":"g1","amount":20}],"split_payments":[{"method":"gift_card","amount":20},{"method":"card","amount":80}]}`),
			},
			wantTenders: map[string]float64{"gift_card": 20, "card": 80},
			wantCard:    80,
		},
		{
			name: "gift card split mismatch is rejected",
			p: saleParams{
				Total: decf(100), PaymentMethod: "card", CustomerID: "c1",
				PaymentDetails: []byte(`{"gift_card_redemptions":[{"card_id":"g1","amount":20}],"split_payments":[{"method":"gift_card","amount":10},{"method":"card","amount":80}]}`),
			},
			wantErr: "gift card split amount",
		},
		{
			name: "loyalty split mismatch is rejected",
			p: saleParams{
				Total: decf(100), PaymentMethod: "card", CustomerID: "c1",
				PaymentDetails: []byte(`{"loyalty":{"points_redeemed":1000},"split_payments":[{"method":"loyalty_points","amount":5},{"method":"card","amount":90}]}`),
			},
			rate: 0.01, wantErr: "loyalty split amount",
		},
		{
			name: "mixed splits require split payment method",
			p: saleParams{
				Total: decf(20), PaymentMethod: "card",
				PaymentDetails: []byte(`{"split_payments":[{"method":"cash","amount":10},{"method":"card","amount":10}]}`),
			},
			wantErr: "payment method does not match",
		},
		{
			name: "negative split amount is rejected",
			p: saleParams{
				Total: decf(20), PaymentMethod: "card",
				PaymentDetails: []byte(`{"split_payments":[{"method":"card","amount":-5}]}`),
			},
			wantErr: "split payment amount",
		},
		{
			name:        "cash tip goes into the drawer and the tenders",
			p:           saleParams{Total: decf(20), TipAmount: decf(3), PaymentMethod: "cash", AmountReceived: decf(25)},
			wantTenders: map[string]float64{"cash": 23},
			wantCash:    23, wantChange: 2,
		},
		{
			name:    "account credit cannot charge a tip outside the invoice",
			p:       saleParams{Total: decf(20), TipAmount: decf(2), PaymentMethod: "account_credit", AmountToAcct: decf(22), CustomerID: "c1"},
			wantErr: "pay the tip another way",
		},
		{
			name: "gift cards cannot pay a tip",
			p: saleParams{
				Total: decf(1), TipAmount: decf(499), PaymentMethod: "gift_card",
				PaymentDetails: []byte(`{"gift_card_redemptions":[{"card_id":"g1","amount":500}]}`),
			},
			wantErr: "pay the tip with cash or card",
		},
		{
			name: "loyalty points cannot pay a tip",
			p: saleParams{
				Total: decf(10), TipAmount: decf(5), PaymentMethod: "loyalty_points", CustomerID: "c1",
				PaymentDetails: []byte(`{"loyalty":{"points_redeemed":1500}}`),
			},
			rate: 0.01, wantErr: "pay the tip with cash or card",
		},
		{
			name: "store credit cannot pay a tip",
			p: saleParams{
				Total: decf(1), TipAmount: decf(299), PaymentMethod: "split", CustomerID: "c1",
				PaymentDetails: []byte(`{"split_payments":[{"method":"store_credit","amount":300}]}`),
			},
			wantErr: "pay the tip with cash or card",
		},
		{
			name: "exchange credit cannot pay a tip",
			p: saleParams{
				Total: decf(20), TipAmount: decf(5), PaymentMethod: "split",
				PaymentDetails: []byte(`{"split_payments":[{"method":"exchange_credit","amount":25}]}`),
			},
			wantErr: "pay the tip with cash or card",
		},
		{
			name: "store credit pays the sale and cash pays the tip",
			p: saleParams{
				Total: decf(20), TipAmount: decf(3), PaymentMethod: "split", CustomerID: "c1",
				PaymentDetails: []byte(`{"split_payments":[{"method":"store_credit","amount":20},{"method":"cash","amount":3}]}`),
			},
			wantTenders: map[string]float64{"store_credit": 20, "cash": 3},
			wantCash:    3,
		},
		{
			name:    "an unknown payment method is refused",
			p:       saleParams{Total: decf(100), PaymentMethod: "comp"},
			wantErr: "unknown payment method",
		},
		{
			name:    "an empty payment method is refused",
			p:       saleParams{Total: decf(100)},
			wantErr: "unknown payment method",
		},
		{
			name: "an unknown split method is refused",
			p: saleParams{
				Total: decf(100), PaymentMethod: "split",
				PaymentDetails: []byte(`{"split_payments":[{"method":"cash","amount":40},{"method":"voucher","amount":60}]}`),
			},
			wantErr: "unknown payment method",
		},
		{
			name:    "account credit amount must equal the amount due",
			p:       saleParams{Total: decf(100), PaymentMethod: "account_credit", AmountToAcct: decf(1), CustomerID: "c1"},
			wantErr: "amount_to_account",
		},
		{
			name:    "amount_to_account on a card sale is rejected",
			p:       saleParams{Total: decf(100), PaymentMethod: "card", AmountToAcct: decf(50)},
			wantErr: "amount_to_account",
		},
		{
			name: "cash and account split",
			p: saleParams{
				Total: decf(100), PaymentMethod: "split", AmountToAcct: decf(60), CustomerID: "c1",
				PaymentDetails: []byte(`{"split_payments":[{"method":"cash","amount":40},{"method":"account_credit","amount":60}]}`),
			},
			wantTenders: map[string]float64{"cash": 40, "account_credit": 60},
			wantCash:    40, wantAccount: 60,
		},
		{
			name: "tip is paid in cash while the sale is on account",
			p: saleParams{
				Total: decf(20), TipAmount: decf(2), PaymentMethod: "split", AmountToAcct: decf(20), CustomerID: "c1",
				PaymentDetails: []byte(`{"split_payments":[{"method":"account_credit","amount":20},{"method":"cash","amount":2}]}`),
			},
			wantTenders: map[string]float64{"account_credit": 20, "cash": 2},
			wantCash:    2, wantAccount: 20,
		},
		{
			name: "split under-payment is rejected",
			p: saleParams{
				Total: decf(100), PaymentMethod: "split",
				PaymentDetails: []byte(`{"split_payments":[{"method":"cash","amount":30},{"method":"card","amount":60}]}`),
			},
			wantErr: "less than the amount due",
		},
		{
			name: "split non-cash over-payment is rejected",
			p: saleParams{
				Total: decf(100), PaymentMethod: "split",
				PaymentDetails: []byte(`{"split_payments":[{"method":"cash","amount":30},{"method":"card","amount":110}]}`),
			},
			wantErr: "non-cash tenders",
		},
		{
			name: "split cash over-payment gives change from cash",
			p: saleParams{
				Total: decf(100), PaymentMethod: "split",
				PaymentDetails: []byte(`{"split_payments":[{"method":"cash","amount":50},{"method":"card","amount":60}]}`),
			},
			wantTenders: map[string]float64{"cash": 40, "card": 60},
			wantCash:    40, wantCard: 60, wantChange: 10,
		},
		{
			name: "gift card only sale",
			p: saleParams{
				Total: decf(25), PaymentMethod: "gift_card",
				PaymentDetails: []byte(`{"gift_card_redemptions":[{"card_id":"X","amount":25}]}`),
			},
			wantTenders: map[string]float64{"gift_card": 25},
		},
		{
			name: "gift card exceeding the amount due is rejected",
			p: saleParams{
				Total: decf(25), PaymentMethod: "gift_card",
				PaymentDetails: []byte(`{"gift_card_redemptions":[{"card_id":"X","amount":40}]}`),
			},
			wantErr: "exceed the amount due",
		},
		{
			name: "gift card that does not cover a gift-card-only sale is rejected",
			p: saleParams{
				Total: decf(25), PaymentMethod: "gift_card",
				PaymentDetails: []byte(`{"gift_card_redemptions":[{"card_id":"X","amount":10}]}`),
			},
			wantErr: "unpaid",
		},
		{
			name: "loyalty redemption without a customer is rejected",
			p: saleParams{
				Total: decf(100), PaymentMethod: "cash", AmountReceived: decf(90),
				PaymentDetails: []byte(`{"loyalty":{"points_redeemed":1000}}`),
			},
			rate:    0.01,
			wantErr: "requires a customer",
		},
		{
			name:    "store credit without a customer is rejected",
			p:       saleParams{Total: decf(15), PaymentMethod: "store_credit"},
			wantErr: "requires a customer",
		},
		{
			name:    "negative tip is rejected",
			p:       saleParams{Total: decf(25), TipAmount: decf(-1), PaymentMethod: "cash"},
			wantErr: "tip_amount",
		},
		{
			name:    "sub-cent tip cannot become an unpaid liability",
			p:       saleParams{Total: decf(25), TipAmount: decf(0.001), Currency: "USD", PaymentMethod: "cash"},
			wantErr: "tip_amount",
		},
		{
			name:        "three-decimal currency tip remains payable",
			p:           saleParams{Total: decf(25), TipAmount: decf(0.001), Currency: "KWD", PaymentMethod: "cash"},
			wantTenders: map[string]float64{"cash": 25.001},
			wantCash:    25.001,
		},
		{
			name:        "store credit single tender is materialized",
			p:           saleParams{Total: decf(15), PaymentMethod: "store_credit", CustomerID: "c1"},
			wantTenders: map[string]float64{"store_credit": 15},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := resolveSaleTenders(tc.p, tc.rate)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want containing %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			gotTenders := tendersByMethod(got.Tenders)
			if len(gotTenders) != len(tc.wantTenders) {
				t.Fatalf("tenders = %v, want %v", gotTenders, tc.wantTenders)
			}
			for m, amt := range tc.wantTenders {
				if !decf(gotTenders[m]).Sub(decf(amt)).Abs().LessThan(decf(0.001)) {
					t.Fatalf("tender %s = %v, want %v (all %v)", m, gotTenders[m], amt, gotTenders)
				}
			}
			if got.CashNet.InexactFloat64() != tc.wantCash || got.CardNet.InexactFloat64() != tc.wantCard {
				t.Fatalf("cash/card = %v/%v, want %v/%v", got.CashNet, got.CardNet, tc.wantCash, tc.wantCard)
			}
			if got.ChangeGiven.InexactFloat64() != tc.wantChange {
				t.Fatalf("change = %v, want %v", got.ChangeGiven, tc.wantChange)
			}
			if got.AmountToAcct.InexactFloat64() != tc.wantAccount {
				t.Fatalf("account = %v, want %v", got.AmountToAcct, tc.wantAccount)
			}
			cashCard, cardCash, mobile := sale.CashCardDeltas(got)
			if cashCard != tc.wantCash || cardCash != tc.wantCard || mobile != 0 {
				t.Fatalf("CashCardDeltas = %v/%v/%v, want %v/%v/0", cashCard, cardCash, mobile, tc.wantCash, tc.wantCard)
			}
		})
	}
}

func TestResolveSaleTenders_ZeroTotalHasNoTenders(t *testing.T) {
	got, err := resolveSaleTenders(saleParams{Total: decimal.Zero, PaymentMethod: "cash", AmountReceived: decf(10)}, 0.01)
	if err != nil || got.Tenders == nil || len(got.Tenders) != 0 || !got.AmountReceived.IsZero() {
		t.Fatalf("zero sale: tenders=%v err=%v", got.Tenders, err)
	}
}

func TestResolveSaleTenders_NormalizesAmountReceived(t *testing.T) {
	for _, tc := range []struct {
		name string
		p    saleParams
		want float64
	}{
		{"card ignores client received amount", saleParams{Total: decf(20), PaymentMethod: "card", AmountReceived: decf(999)}, 20},
		{"account credit is not received", saleParams{Total: decf(20), PaymentMethod: "account_credit", CustomerID: "c1", AmountReceived: decf(999)}, 0},
		{"cash split includes change", saleParams{Total: decf(20), PaymentMethod: "cash", PaymentDetails: []byte(`{"split_payments":[{"method":"cash","amount":25}]}`)}, 25},
		{"mixed split excludes account credit", saleParams{Total: decf(20), PaymentMethod: "split", CustomerID: "c1", PaymentDetails: []byte(`{"split_payments":[{"method":"cash","amount":5},{"method":"account_credit","amount":15}]}`)}, 5},
		{"redemptions and cash are received together", saleParams{Total: decf(100), PaymentMethod: "cash", CustomerID: "c1", AmountReceived: decf(60), PaymentDetails: []byte(`{"gift_card_redemptions":[{"card_id":"g1","amount":30}],"loyalty":{"points_redeemed":1000}}`)}, 100},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := resolveSaleTenders(tc.p, 0.01)
			if err != nil {
				t.Fatal(err)
			}
			if !got.AmountReceived.Equal(decf(tc.want)) {
				t.Fatalf("amount_received = %s, want %v", got.AmountReceived, tc.want)
			}
		})
	}
}

func TestIsCardMethodExcludesGiftAndLoyalty(t *testing.T) {
	for _, m := range []string{"gift_card", "giftcard", "loyalty_points", "store_credit", "account_credit"} {
		if sale.IsCardMethod(m) {
			t.Fatalf("IsCardMethod(%q) = true", m)
		}
	}
	for _, m := range []string{"card", "credit_card", "debit_card", "visa"} {
		if !sale.IsCardMethod(m) {
			t.Fatalf("IsCardMethod(%q) = false", m)
		}
	}
}

func TestSaleInvoiceSettlement(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name                 string
		p                    saleParams
		paid, due            float64
		status, paymentState string
	}{
		{"fully paid", saleParams{Total: decf(50)}, 50, 0, "paid", "paid"},
		{"fully on account", saleParams{Total: decf(50), AmountToAcct: decf(50)}, 0, 50, "sent", "unpaid"},
		{"excess account amount is capped defensively", saleParams{Total: decf(50), AmountToAcct: decf(55)}, 0, 50, "sent", "unpaid"},
		{"partial cash", saleParams{Total: decf(50), AmountToAcct: decf(20)}, 30, 20, "partially_paid", "partially_paid"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			paid, due, status, ps := saleInvoiceSettlement(tc.p)
			if paid != tc.paid || due != tc.due || status != tc.status || ps != tc.paymentState {
				t.Fatalf("got %v/%v/%s/%s, want %v/%v/%s/%s", paid, due, status, ps, tc.paid, tc.due, tc.status, tc.paymentState)
			}
		})
	}
}

func TestFormatSaleInvoiceNumber(t *testing.T) {
	if got := docnumber.FormatSalesInvoice(42); got != "INV-000042" {
		t.Fatalf("got %q", got)
	}
	if got := saleReceiptNumber("INV-000042"); got != "RCT-000042" {
		t.Fatalf("receipt number = %q", got)
	}
}

// A tipped cash sale books payments net of change (sale + tip) and one TipEntry.
func TestProcessSaleTransaction_TipAndNetCashPayment(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestSession(repo, "tenant-test", "company-test")
	repo.Seed("Product", map[string]any{
		"id": "prod-1", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Widget", "price": 10.0, "sku": "W1", "allow_negative_stock": true,
	})
	repo.Seed("Warehouse", map[string]any{
		"id": "wh-1", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Main", "status": "active",
	})
	repo.Seed("StockLevel", map[string]any{
		"id": "sl1", "tenant_id": "tenant-test", "company_id": "company-test",
		"product_id": "prod-1", "warehouse_id": "wh-1",
		"quantity_on_hand": 100.0, "quantity_available": 100.0,
	})
	rec := testutil.NewEventRecorder()
	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo),
		Registry: salesTestRegistry(crud.NewCRUDPort(repo)),
		EventBus: rec.Bus, TxMgr: testutil.NoOpTxManager{},
	}), newMockSaleStore(repo))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-test", CompanyID: "company-test", UserID: "user-test", Role: "admin",
	})
	registerSaleTaxCaps(svc, crud.NewCRUDPort(repo))
	res, err := svc.ProcessSaleTransaction(ctx, types.ProcessSaleRequest{
		SessionID:      testSessionID,
		IdempotencyKey: testSaleKey(),
		Items:          []types.ProcessSaleItem{{ProductID: "prod-1", Quantity: 2, UnitPrice: decf(10)}},
		Subtotal:       decf(20),
		Total:          decf(20),
		TipAmount:      decf(3),
		PaymentMethod:  "cash",
		AmountReceived: decf(30),
		ChangeGiven:    decf(10),
		WarehouseID:    "wh-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	payments, _, err := repo.List(ctx, "Payment", map[string]any{"reference_id": res.SaleID}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(payments) != 1 || payments[0]["payment_method"] != "cash" || payments[0]["amount"] != 23.0 {
		t.Fatalf("payments = %+v, want one cash payment of 23 (20 sale + 3 tip, net of 7 change)", payments)
	}
	tips, _, err := repo.List(ctx, "TipEntry", map[string]any{"sale_id": res.SaleID}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(tips) != 1 || tips[0]["amount"] != 3.0 || tips[0]["employee_id"] != "emp-1" || tips[0]["payment_method"] != "cash" {
		t.Fatalf("tip entries = %+v", tips)
	}
	if res.Sale == nil || res.Sale.ChangeGiven != 7 {
		t.Fatalf("change_given should be server-computed 7, got %+v", res.Sale)
	}
}
