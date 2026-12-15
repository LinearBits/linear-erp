package loyalty

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type recordedMirror struct {
	got []plugincaps.CustomerLoyaltyBalance
	err error
}

func (m *recordedMirror) MirrorLoyaltyBalance(_ context.Context, b plugincaps.CustomerLoyaltyBalance) error {
	m.got = append(m.got, b)
	return m.err
}

// The customer's points copy is kept through customers.loyalty_mirror. Where
// the customers module is not available there is no copy, and the points
// change goes ahead; a failing copy fails the change (one transaction).
func TestCustomerPointsMirror(t *testing.T) {
	ctx := context.Background()
	balance := plugincaps.CustomerLoyaltyBalance{TenantID: "t", CompanyID: "c", CustomerID: "cu", TotalPoints: 70, TotalEarned: 100, TotalRedeemed: 30}

	reg := pluginkit.NewServiceRegistry()
	if err := (customerPointsMirror{registry: reg}).MirrorLoyaltyBalance(ctx, balance); err != nil {
		t.Fatalf("without customers: %v", err)
	}

	customers := &recordedMirror{}
	reg.Register(plugincaps.CapCustomerLoyaltyMirror, customers)
	if err := (customerPointsMirror{registry: reg}).MirrorLoyaltyBalance(ctx, balance); err != nil {
		t.Fatal(err)
	}
	if len(customers.got) != 1 || customers.got[0] != balance {
		t.Fatalf("mirrored %+v, want %+v", customers.got, balance)
	}

	customers.err = errors.New("customers down")
	if err := (customerPointsMirror{registry: reg}).MirrorLoyaltyBalance(ctx, balance); !errors.Is(err, customers.err) {
		t.Fatalf("a failing copy: err %v", err)
	}
}
