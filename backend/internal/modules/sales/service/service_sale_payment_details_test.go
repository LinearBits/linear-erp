package service

import (
	"encoding/json"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// The sale's payment_details come only from the request's typed tender
// fields; the tender, gift card and loyalty flows read them back.
func TestSalePaymentDetails_BuiltFromTypedFields(t *testing.T) {
	raw, err := salePaymentDetails(types.ProcessSaleRequest{
		SplitPayments:   json.RawMessage(`[{"method":"cash","amount":10},{"method":"card","amount":5}]`),
		GiftCards:       json.RawMessage(`[{"card_id":"g1","amount":3}]`),
		LoyaltyRedeemed: decimal.NewFromInt(100),
		LoyaltyDiscount: decimal.NewFromInt(1),
		TipAmount:       decimal.NewFromInt(2),
		PaymentDetails: types.SalePaymentDetails{
			CardReferences:   []types.SaleCardReference{{Amount: decimal.NewFromInt(5), Reference: "auth-1"}},
			ExchangeReturnID: " r1 ",
			OriginalSaleID:   " s1 ",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	details, err := parseSaleTenderEffectDetails(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(details.Splits) != 2 || len(details.GiftCards) != 1 || details.Loyalty.PointsRedeemed != 100 || details.Loyalty.Discount != 1 {
		t.Fatalf("tender details = %+v", details)
	}
	var stored map[string]any
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	if stored["exchange_return_id"] != "r1" || stored["original_sale_id"] != "s1" || stored["tip_amount"] != 2.0 || stored["card_references"] == nil {
		t.Fatalf("payment_details = %s", raw)
	}
}

func TestSalePaymentDetails_EmptyAndMalformed(t *testing.T) {
	raw, err := salePaymentDetails(types.ProcessSaleRequest{})
	if err != nil || raw != nil {
		t.Fatalf("no tender fields: raw=%s err=%v", raw, err)
	}
	if _, err := salePaymentDetails(types.ProcessSaleRequest{SplitPayments: json.RawMessage(`[{`)}); !apperr.IsClientStatus(err) {
		t.Fatalf("malformed split_payments must be refused, got %v", err)
	}
	if _, err := salePaymentDetails(types.ProcessSaleRequest{SplitPayments: json.RawMessage(`[] []`)}); !apperr.IsClientStatus(err) {
		t.Fatalf("trailing split_payments JSON must be refused, got %v", err)
	}
}

func TestSalePaymentDetails_PreservesRawNumberPrecision(t *testing.T) {
	raw, err := salePaymentDetails(types.ProcessSaleRequest{
		AppliedPromos: json.RawMessage(`[{"external_id":9007199254740993,"discount":0.123456789123456789}]`),
	})
	if err != nil {
		t.Fatal(err)
	}
	var stored struct {
		AppliedPromos []struct {
			ExternalID json.Number `json:"external_id"`
			Discount   json.Number `json:"discount"`
		} `json:"applied_promotions"`
	}
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	if len(stored.AppliedPromos) != 1 || stored.AppliedPromos[0].ExternalID != "9007199254740993" ||
		stored.AppliedPromos[0].Discount != "0.123456789123456789" {
		t.Fatalf("payment_details changed raw numbers: %s", raw)
	}
}
