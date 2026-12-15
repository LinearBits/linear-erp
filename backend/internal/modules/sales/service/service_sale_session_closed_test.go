package service

import (
	"context"
	"errors"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type sessionTotalsStub struct {
	plugincaps.POSLookupPort
	calls       *int
	registerBal *int
	err         error
	regErr      error
}

func (s sessionTotalsStub) IncrementSessionTotals(context.Context, string, string, string, float64, int, float64, float64, float64) error {
	*s.calls++
	return s.err
}

func (s sessionTotalsStub) IncrementRegisterBalance(context.Context, string, string, string, float64) error {
	if s.registerBal != nil {
		*s.registerBal++
	}
	return s.regErr
}

// A late sale (queued offline before its session closed) leaves the closed
// session's totals alone but still applies cash to the register drawer.
func TestUpdateSessionTotals(t *testing.T) {
	cases := []struct {
		name         string
		late         bool
		cash         int64
		registerID   string
		err          error
		regErr       error
		wantCalls    int
		wantRegister int
		wantErr      bool
	}{
		{name: "open session", cash: 10, wantCalls: 1},
		{name: "late cash sale", late: true, cash: 10, registerID: "reg-1", wantRegister: 1},
		{name: "late card sale", late: true, cash: 0, registerID: "reg-1"},
		{name: "totals update fails", err: errors.New("db down"), wantCalls: 1, wantErr: true},
		{name: "late cash register fails", late: true, cash: 10, registerID: "reg-1", regErr: errors.New("db down"), wantRegister: 1, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			calls, registerBal := 0, 0
			svc := &DefaultService{posLookup: sessionTotalsStub{calls: &calls, registerBal: &registerBal, err: tc.err, regErr: tc.regErr}}
			p := saleParams{SaleID: "sale-1", SessionID: "s1", RegisterID: tc.registerID, Total: decimal.NewFromInt(10), LateSale: tc.late}
			if tc.cash > 0 {
				p.CashNet = decimal.NewFromInt(tc.cash)
			}
			err := svc.updateSessionTotals(context.Background(), nil, p)
			if (err != nil) != tc.wantErr || calls != tc.wantCalls || registerBal != tc.wantRegister {
				t.Fatalf("err = %v calls = %d register = %d, want err %v calls %d register %d", err, calls, registerBal, tc.wantErr, tc.wantCalls, tc.wantRegister)
			}
		})
	}
}
