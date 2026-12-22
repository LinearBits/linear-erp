package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/money"
)

func TestCodedAmountsAddUpToTheBill(t *testing.T) {
	lines := []billLine{
		{Index: 0, AccountID: "rent", Value: 10},
		{Index: 1, Value: 10},
		{Index: 2, FixedAsset: true, Name: "Laptop", Value: 10},
		{Index: 3, AccountID: "rent", Value: 0},
		{Index: 4, FixedAsset: true, Name: "Desk", Value: 10},
		{Index: 5, AccountID: "rent", Value: 20},
	}
	// A header discount leaves an amount the lines do not divide evenly.
	got := codedAmounts(lines, 50.01, 2)
	if len(got) != 4 {
		t.Fatalf("got %d parts: %+v", len(got), got)
	}
	var sum float64
	for _, c := range got {
		sum += c.Amount
	}
	if money.Round(sum, 2) != 50.01 {
		t.Fatalf("parts add up to %v", sum)
	}
	if got[0].AccountID != "rent" || got[0].Amount != 25.01 || got[1].AccountID != "" || got[1].Amount != 8.33 {
		t.Fatalf("expenses = %+v", got[:2])
	}
	if got[2].Asset == nil || got[2].Asset.Name != "Laptop" || got[3].Asset == nil || got[3].Asset.Index != 4 {
		t.Fatalf("each asset line stays its own: %+v", got[2:])
	}
}

func TestCodedAmountsWithoutLines(t *testing.T) {
	got := codedAmounts(nil, 12.5, 2)
	if len(got) != 1 || got[0].AccountID != "" || got[0].Asset != nil || got[0].Amount != 12.5 {
		t.Fatalf("got %+v, want one general expense", got)
	}
}

func TestExpensedLinesLeaveOutStockAndLandedCosts(t *testing.T) {
	lines := []billLine{
		{Key: "p1|", Value: 100},
		{Key: billLineWithoutProduct + "Freight|", Value: 5, Landed: true},
		{Key: billLineWithoutProduct + "Installation|", Value: 7},
	}
	if got := expensedLines(lines, true); len(got) != 1 || got[0].Value != 7 {
		t.Fatalf("a receipt's bill expenses %+v", got)
	}
	if got := expensedLines(lines, false); len(got) != 2 {
		t.Fatalf("another bill expenses %+v", got)
	}
}
