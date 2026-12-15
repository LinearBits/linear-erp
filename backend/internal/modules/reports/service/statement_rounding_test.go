package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
)

func TestRoundStatementAmountsDropsFloatNoise(t *testing.T) {
	tb := types.TrialBalanceResponse{
		Rows:        []types.TrialBalanceRow{{StatementAccount: types.StatementAccount{Balance: 194130.91999999998}, CreditBalance: 0.1 + 0.2}},
		TotalDebit:  216915.75,
		TotalCredit: 216915.74999999997,
	}
	roundStatementAmounts(&tb)
	if tb.TotalCredit != 216915.75 || tb.Rows[0].Balance != 194130.92 || tb.Rows[0].CreditBalance != 0.3 {
		t.Fatalf("not rounded: %+v", tb)
	}
	var cf types.CashFlowResponse
	cf.Operating.NetIncome = -145615.46999999997
	roundStatementAmounts(&cf)
	if cf.Operating.NetIncome != -145615.47 {
		t.Fatalf("nested amount not rounded: %v", cf.Operating.NetIncome)
	}
}
