package possettings

import (
	"context"
	"encoding/json"
	"testing"
)

type rowsLister []map[string]any

func (r rowsLister) List(_ context.Context, _ string, filters map[string]any, _, _ int32) ([]map[string]any, int64, error) {
	var out []map[string]any
	for _, row := range r {
		if row["company_id"] == filters["company_id"] && row["category"] == filters["category"] {
			out = append(out, row)
		}
	}
	return out, int64(len(out)), nil
}

func row(key string, value any) map[string]any {
	return map[string]any{"company_id": "c1", "category": Category, "setting_key": key, "setting_value": value}
}

func TestRead(t *testing.T) {
	got, err := Read(context.Background(), rowsLister{
		row(KeyCashOutApprovalThreshold, json.RawMessage(`300`)),
		row(KeyOpeningFloatApprovalAbove, "\"2000\""),
		row(KeyMaxDiscountPctCashier, 12.5),
		row(KeyMaxDiscountPctManager, 140.0), // out of range: built-in cap
		row(KeyVarianceApprovalThreshold, "garbage"),
		{"company_id": "c2", "category": Category, "setting_key": KeyBlindClose, "setting_value": true},
	}, "t1", "c1")
	if err != nil {
		t.Fatal(err)
	}
	if got.OpeningFloatApprovalAbove != 2000 || got.CashOutApprovalThreshold != 300 || got.ApprovalThreshold != 20 || got.BlindClose {
		t.Fatalf("settings = %+v", got)
	}
	if c := got.DiscountCap(TierCashier, 10); c != 12.5 {
		t.Errorf("cashier cap = %v, want 12.5", c)
	}
	if c := got.DiscountCap(TierManager, 50); c != 50 {
		t.Errorf("manager cap = %v, want the built-in 50", c)
	}
	if c := got.DiscountCap("", 15); c != 15 {
		t.Errorf("a role outside the tiers = %v, want its built-in 15", c)
	}
	if def, _ := Read(context.Background(), rowsLister{}, "t1", "c1"); def != Defaults {
		t.Errorf("nothing saved = %+v, want the defaults", def)
	}
}

func TestValidateRow(t *testing.T) {
	for _, tc := range []struct {
		category, key string
		value         any
		ok            bool
	}{
		{"pos", KeyVarianceReasonThreshold, "5", true},
		{"pos", KeyCashOutApprovalThreshold, json.RawMessage(`-1`), false},
		{"pos", "default_opening_float", "100", false},
		{"pos", KeyOpeningFloatApprovalAbove, "2e9", false},
		{"pos", KeyMaxDiscountPctSupervisor, "100", true},
		{"pos", KeyMaxDiscountPctSupervisor, "100.5", false},
		{"pos", KeyBlindClose, "true", true},
		{"pos", KeyBlindClose, "\"yes\"", false},
		{"pos", KeyReturnWindowDays, "30", true},
		{"pos", KeyReturnWindowDays, "0", false},
		{"pos", KeyReturnWindowDays, "7.5", false},
		{"pos", KeyReturnFeeFreeDays, "0", true},
		{"pos", KeyReturnChangeOfMindFeePct, "101", false},
		{"pos", KeyVoidPinAboveCashier, "750", true},
		{"pos", KeyPriceOverridePinAbove, "-5", false},
		{"pos", KeyAcceptCard, "false", true},
		{"pos", KeyAcceptCard, "\"no\"", false},
		{"pos", KeyOfferCheck, "true", true},
		{"pos", KeyOfferMobilePayment, "\"no\"", false},
		{"pos", "accept_gift_card", "true", false},
		{"pos", "enable_tips", "true", false},
		{"sales", "enable_tips", "true", true},
	} {
		if err := ValidateRow(tc.category, tc.key, tc.value); (err == nil) != tc.ok {
			t.Errorf("ValidateRow(%s, %s, %v) = %v, want ok %v", tc.category, tc.key, tc.value, err, tc.ok)
		}
	}
}

func TestReadSalesRules(t *testing.T) {
	got, _ := Read(context.Background(), rowsLister{
		row(KeyReturnWindowDays, "30"), row(KeyReturnFeeFreeDays, "garbage"),
		row(KeyVoidPinAboveSupervisor, 3000.0), row(KeyAcceptCard, false),
	}, "t1", "c1")
	if got.ReturnWindowDays != 30 || got.ReturnFeeFreeDays != 14 || got.VoidPinAboveSupervisor != 3000 || got.AcceptCard || !got.AcceptCash {
		t.Fatalf("settings = %+v", got)
	}
	if got.OfferMobilePayment || got.OfferBankTransfer || got.OfferCheck {
		t.Fatal("a wallet, bank transfer or check is offered before the shop turns it on")
	}
	if got.PriceOverridePinSaved {
		t.Fatal("a limit on price cuts nobody saved counts")
	}
	saved, _ := Read(context.Background(), rowsLister{row(KeyPriceOverridePinAbove, "20")}, "t1", "c1")
	if !saved.PriceOverridePinSaved || saved.PriceOverridePinAbove != 20 {
		t.Fatalf("the limit saved on price cuts reads as %+v", saved)
	}
	if got.TenderAccepted("card") || !got.TenderAccepted("account") || !got.TenderAccepted("loyalty") {
		t.Fatal("tender switches misread")
	}
	if FromContext(context.Background()) != Defaults || FromContext(WithContext(context.Background(), got)) != got {
		t.Fatal("context round trip")
	}
}
