//go:build integration

package http_test

import (
	"context"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// A module with its own deposit rules holds money for a document finance knows
// nothing of. It is owed to the customer until that module pays it back or
// keeps it: no invoice of the customer takes it, another document cannot let go
// of it, and two releases at once pay it back once.
func TestDepositHeldForAnotherModulesDocument(t *testing.T) {
	f := newDepositFixture(t, "Reserved")
	found, err := f.deps.Registry.Get(f.ctx, plugincaps.CapDepositHolding)
	f.must("capability", err)
	port, ok := found.(plugincaps.DepositHoldingPort)
	require.True(t, ok)
	_, wider := found.(plugincaps.OrderDepositsPort)
	require.False(t, wider, "it is told nothing of orders")

	crate := f.product("crate", 3, 40, nil)
	debt := f.run("an open invoice", "invoiceSalesOrder", m{"sales_order_id": f.order(true, nil, orderLine(crate, 2, 10))})
	table := plugincaps.DepositOwner{Type: "reservation", ID: uuid.NewString(), Number: "TABLE-4"}
	owed := func(step string) float64 { return -f.byAccount(step)["2360"] }

	hold := plugincaps.HoldDepositRequest{For: table, CustomerID: f.customer, Amount: 50, PaymentMethod: "cash", RegisterID: f.register, SessionID: f.session, IdempotencyKey: uuid.NewString()}
	taken, err := port.HoldDeposit(f.scope, hold)
	f.must("hold", err)
	again, err := port.HoldDeposit(f.scope, hold)
	f.must("the same request", err)
	require.Equal(t, []any{taken.ID, true, 50.0}, []any{again.ID, again.Replayed, again.Held})
	require.Equal(t, 50.0, owed("held"))
	status, _, due := f.invoiceState(debt["invoice_id"])
	require.Equal(t, []any{"sent", 20.0}, []any{status, due}, "the customer's invoice is left alone")

	release := func(ctx context.Context, owner plugincaps.DepositOwner, outcome string, amount float64) (*plugincaps.DepositRelease, error) {
		return port.ReleaseDeposit(ctx, plugincaps.ReleaseDepositRequest{
			For: owner, Outcome: outcome, Amount: amount, PaymentMethod: "cash", RegisterID: f.register, SessionID: f.session,
			AccountID: f.text(`SELECT id::text FROM chart_of_accounts WHERE tenant_id = $1 AND account_code = '4000'`, f.tenantID),
			Reason:    "did not come", IdempotencyKey: uuid.NewString(),
		})
	}
	_, err = release(f.scope, plugincaps.DepositOwner{Type: "reservation", ID: uuid.NewString()}, plugincaps.DepositRefunded, 0)
	require.Error(t, err, "another reservation holds nothing")
	_, err = release(f.scope, table, plugincaps.DepositRefunded, 50.01)
	require.Error(t, err, "more than is held")
	require.Equal(t, 50.0, owed("refused"))

	kept, err := release(f.scope, table, plugincaps.DepositKept, 20)
	f.must("keep 20", err)
	require.Equal(t, []any{20.0, 30.0}, []any{kept.Amount, kept.Held})
	require.InDelta(t, 30, owed("kept"), 1e-9)

	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func() { defer wg.Done(); _, errs[i] = release(f.scope, table, plugincaps.DepositRefunded, 30) }()
	}
	wg.Wait()
	require.True(t, (errs[0] == nil) != (errs[1] == nil), "one of the two pays it back: %v", errs)
	require.InDelta(t, 0, owed("refunded"), 1e-9)
	require.Equal(t, 20.0, f.number(`SELECT SUM(CASE WHEN movement_type IN ('pay_in', 'cash_in') THEN amount ELSE -amount END)::float8 FROM cash_movements WHERE session_id = $1 AND deleted_at IS NULL`, f.session))
	status, _, due = f.invoiceState(debt["invoice_id"])
	require.Equal(t, []any{"sent", 20.0}, []any{status, due})
}
