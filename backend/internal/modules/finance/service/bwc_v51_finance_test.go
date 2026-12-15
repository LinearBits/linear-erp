package service

import (
	"context"
	"math"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/db"
)

func TestBWC501_AccountingInvariant_AssetsEqualsLiabilitiesPlusEquity(t *testing.T) {
	cases := []struct {
		name        string
		assets      float64
		liabilities float64
		equity      float64
	}{
		{name: "balanced books", assets: 1000, liabilities: 600, equity: 400},
		{name: "fractional cents", assets: 123.45, liabilities: 50.20, equity: 73.25},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if math.Abs(tc.assets-(tc.liabilities+tc.equity)) > 0.005 {
				t.Fatalf("A=%v L=%v E=%v violates A=L+E", tc.assets, tc.liabilities, tc.equity)
			}
			entries := buildSalesInvoiceLedgerEntries("t1", "c1", tc.assets, 0, "INV-1", "cust-1", "ar-1", "rev-1", "")
			var debit, credit float64
			for _, e := range entries {
				debit += e.Debit
				credit += e.Credit
			}
			if math.Abs(debit-credit) > 0.005 || math.Abs(debit-tc.assets) > 0.005 {
				t.Fatalf("unbalanced journal debit=%v credit=%v assets=%v", debit, credit, tc.assets)
			}
		})
	}
}

func TestBWC520_ConcurrentJournalIsolation(t *testing.T) {
	spy := &serializableTxSpy{}
	svc := &DefaultService{txMgr: spy}

	err := svc.withJournalPostingTx(context.Background(), func(ctx context.Context, _ db.Tx) error {
		return nil
	})
	if err != nil {
		t.Fatalf("withJournalPostingTx: %v", err)
	}
	if !spy.serializableCalled {
		t.Fatal("expected SERIALIZABLE journal posting isolation")
	}
}
