package service

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
)

// publishedRules answers for the rules a company published, by key, and keeps
// what each of them was asked. Every other rule is missing, so the module's own
// default applies.
type publishedRules struct {
	// source is who wrote them: "company", or "platform" for the defaults.
	source string
	rules  map[string]func(input map[string]any) map[string]any
	asked  map[string][]map[string]any
	// texts are what the cells of a rule say, by key.
	texts map[string][]string
}

func publish(t *testing.T, source string, rules map[string]func(input map[string]any) map[string]any) *publishedRules {
	t.Helper()
	r := &publishedRules{source: source, rules: rules, asked: map[string][]map[string]any{}}
	runner.Register(r)
	t.Cleanup(func() { runner.Register(nil) })
	return r
}

func (r *publishedRules) Execute(_ context.Context, key string, input map[string]any, _ string) (*runner.Result, error) {
	r.asked[key] = append(r.asked[key], input)
	decide := r.rules[key]
	if decide == nil {
		return nil, nil
	}
	return &runner.Result{Output: decide(input), Trace: map[string]any{"source": r.source}}, nil
}

func (r *publishedRules) HasTables(_ context.Context, key string) (bool, error) {
	return r.rules[key] != nil, nil
}

func (r *publishedRules) IsPublished(_ context.Context, key string) (bool, error) {
	return r.rules[key] != nil, nil
}

func (r *publishedRules) Own(_ context.Context, key string) (bool, error) {
	return r.rules[key] != nil && r.source != "platform", nil
}

func (r *publishedRules) OwnTexts(ctx context.Context, key string) ([]string, error) {
	if own, _ := r.Own(ctx, key); !own {
		return nil, nil
	}
	return r.texts[key], nil
}

// last is what the rule was asked the last time.
func (r *publishedRules) last(t *testing.T, key string) map[string]any {
	t.Helper()
	inputs := r.asked[key]
	if len(inputs) == 0 {
		t.Fatalf("%s was never asked", key)
	}
	return inputs[len(inputs)-1]
}

func always(output map[string]any) func(map[string]any) map[string]any {
	return func(map[string]any) map[string]any { return output }
}

func wantRefusal(t *testing.T, err error, want string) {
	t.Helper()
	if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
		t.Fatalf("error = %v, want %q", err, want)
	}
}

func TestCheckoutRule_IsToldWhereTheSaleWasOrderedAndHowItIsPaid(t *testing.T) {
	svc, ctx, _ := reconcileFixture(t, nil, nil)
	sale := func(method, details string) saleParams {
		return saleParams{
			TenantID: "tenant-test", CompanyID: "company-test", CustomerID: "c1", Currency: "USD",
			Total: decimal.NewFromInt(100), PaymentMethod: method, PaymentDetails: json.RawMessage(details),
		}
	}
	online := sale("prepaid_order", `{}`)
	online.OnlineOrderID = "order-1"
	tipped := sale("card", `{}`)
	tipped.TipAmount = decimal.NewFromInt(5)
	for _, tc := range []struct {
		name    string
		sale    saleParams
		method  string
		channel string
		methods []string
		amounts map[string]float64
	}{
		{"cash", sale("cash", `{}`), "cash", "pos", []string{"cash"}, map[string]float64{"cash": 100}},
		{"a tip is paid with the sale", tipped, "card", "pos", []string{"card"}, map[string]float64{"card": 105}},
		{
			"split", sale("split", `{"split_payments":[{"method":"cash","amount":30},{"method":"account_credit","amount":70}]}`),
			"split", "pos", []string{"account_credit", "cash"}, map[string]float64{"cash": 30, "account_credit": 70},
		},
		{
			"a gift card pays a part", sale("cash", `{"gift_card_redemptions":[{"card_id":"gc1","amount":40}]}`),
			"cash", "pos", []string{"cash", "gift_card"}, map[string]float64{"cash": 60, "gift_card": 40},
		},
		{"an order from the online page", online, "prepaid_order", "web", []string{"prepaid_order"}, map[string]float64{"prepaid_order": 100}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rules := publish(t, "company", map[string]func(map[string]any) map[string]any{
				posCheckoutValidateLogicKey: always(map[string]any{"valid": false, "rejection_reason": "Not like this"}),
			})
			wantRefusal(t, svc.validatePOSCheckoutLogic(ctx, tc.sale), "Not like this")
			got := rules.last(t, posCheckoutValidateLogicKey)
			if got["payment_method"] != tc.method || got["channel"] != tc.channel || !reflect.DeepEqual(got["payment_methods"], tc.methods) {
				t.Fatalf("the rule saw %v on %v paid with %v", got["payment_method"], got["channel"], got["payment_methods"])
			}
			amounts, _ := got["payment_amounts"].(map[string]any)
			for method := range checkoutTenderMethods {
				if amounts[method] != tc.amounts[method] {
					t.Errorf("%s pays %v, want %v", method, amounts[method], tc.amounts[method])
				}
			}
		})
	}
}

func TestReturnRule_KnowsTheReasonInOneWord(t *testing.T) {
	rules := publish(t, "company", map[string]func(map[string]any) map[string]any{
		posReturnPolicyLogicKey: func(in map[string]any) map[string]any {
			if in["reason_code"] == "damaged" {
				return map[string]any{"allowed": false, "restocking_fee_pct": 0.0, "rejection_reason": "The carrier pays for this"}
			}
			return map[string]any{"allowed": true, "restocking_fee_pct": 0.0}
		},
	})
	for _, tc := range []struct{ reason, sent, code string }{
		{"Changed mind", "change_of_mind", "change_of_mind"},
		{"change_of_mind", "change_of_mind", "change_of_mind"},
		{"Wrong size or variant", "Wrong size or variant", "wrong_item"},
		{"Defective", "Defective", "defective"},
		{"Damaged in transit", "Damaged in transit", "damaged"},
		{"Not as described", "Not as described", "not_as_described"},
		{"Other", "Other", "other"},
		{"The zip broke after a day", "The zip broke after a day", "other"},
		{"", "", ""},
	} {
		got := EvaluatePOSReturnPolicy(context.Background(), 3, tc.reason, 1, 50)
		if in := rules.last(t, posReturnPolicyLogicKey); in["reason"] != tc.sent || in["reason_code"] != tc.code {
			t.Errorf("%q: the rule saw %q, in one word %q; want %q, %q", tc.reason, in["reason"], in["reason_code"], tc.sent, tc.code)
		}
		if refused := tc.code == "damaged"; got.Allowed == refused || refused && got.RejectionReason != "The carrier pays for this" {
			t.Errorf("%q: %+v", tc.reason, got)
		}
	}
}
