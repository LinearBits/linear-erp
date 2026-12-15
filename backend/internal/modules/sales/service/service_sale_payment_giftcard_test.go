package service

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type recordingGiftCardCharges struct {
	plugincaps.GiftCardPort
	charges []string
}

func (r *recordingGiftCardCharges) ChargeByID(_ context.Context, _, _, cardID, token string, amount float64, _, ref string) error {
	r.charges = append(r.charges, cardID+"@"+ref+"="+formatAmount(amount)+"/"+token)
	return nil
}

func formatAmount(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// Two tender lines on the same card are one charge (the charge reference is
// per sale and card), each line rounded to cents, with the card's token.
func TestApplyGiftCardRedemptions_OneChargePerCard(t *testing.T) {
	rec := &recordingGiftCardCharges{}
	s := &DefaultService{giftCards: rec}
	var details saleTenderEffectDetails
	if err := json.Unmarshal([]byte(`{"gift_card_redemptions":[
		{"card_id":"g1","amount":10},{"card_id":"g1","amount":15.004},{"card_id":"g2","amount":7}
	]}`), &details); err != nil {
		t.Fatal(err)
	}
	charges, err := saleGiftCardCharges(details, 2)
	if err != nil {
		t.Fatal(err)
	}
	p := saleParams{SaleID: "s1", TenantID: "t", CompanyID: "c", GiftCardTokens: map[string]string{"g1": "tok1", "g2": "tok2"}}
	if err := s.applyGiftCardRedemptions(context.Background(), p, charges); err != nil {
		t.Fatal(err)
	}
	want := []string{"g1@s1:g1=25/tok1", "g2@s1:g2=7/tok2"}
	if len(rec.charges) != len(want) || rec.charges[0] != want[0] || rec.charges[1] != want[1] {
		t.Fatalf("charges = %v, want %v", rec.charges, want)
	}
}

func TestSaleGiftCardChargesRejectsIncompleteRedemptions(t *testing.T) {
	for name, raw := range map[string]string{
		"no card id":      `{"gift_card_redemptions":[{"card_number":"X","amount":5}]}`,
		"zero amount":     `{"gift_card_redemptions":[{"card_id":"g1","amount":0}]}`,
		"negative amount": `{"gift_card_redemptions":[{"card_id":"g1","amount":-5}]}`,
	} {
		var details saleTenderEffectDetails
		if err := json.Unmarshal([]byte(raw), &details); err != nil {
			t.Fatal(err)
		}
		if _, err := saleGiftCardCharges(details, 2); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
