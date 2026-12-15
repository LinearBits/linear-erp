package sale

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestCashCardDeltas_SplitsMobileFromCard(t *testing.T) {
	cash, card, mobile := CashCardDeltas(Params{
		CashNet: decimal.NewFromInt(10),
		Tenders: []Tender{
			{Method: "card", Amount: decimal.NewFromInt(20)},
			{Method: "mobile_wallet", Amount: decimal.NewFromInt(15)},
		},
	})
	if cash != 10 || card != 20 || mobile != 15 {
		t.Fatalf("cash/card/mobile = %v/%v/%v, want 10/20/15", cash, card, mobile)
	}
}
