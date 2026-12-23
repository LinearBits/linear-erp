package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func heldRow(status string) map[string]any {
	return map[string]any{
		"id": "d1", "payment_number": "PAY-1", "status": status, "amount": 100.0, "paid_at": time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		"raw_payload": map[string]any{"tax_amount": 9.09, "liability_account_id": "liab", "tax_account_id": "tax"},
	}
}

// What a deposit holds is its amount less its live uses, whichever way they went.
func TestDepositHoldsWhatIsNotUsed(t *testing.T) {
	d := depositScope{decimals: 2}
	uses := []types.DepositUse{
		{ID: "a", DepositID: "d1", Kind: plugincaps.DepositApplied, Amount: 40, TaxAmount: 3.64},
		{ID: "b", DepositID: "d1", Kind: plugincaps.DepositKept, Amount: 10, TaxAmount: 0.91, Voided: true},
		{ID: "c", DepositID: "other", Kind: plugincaps.DepositKept, Amount: 60},
	}
	h := readDeposit(heldRow("completed"), uses, d)
	require.Equal(t, 60.0, h.held)
	require.Equal(t, 5.45, h.taxHeld)
	require.Zero(t, readDeposit(heldRow("voided"), uses, d).held)
}

// A deposit used in parts gives back exactly the tax it booked, whatever the
// parts round to.
func TestDepositTaxGoesBackToTheCent(t *testing.T) {
	d := depositScope{decimals: 2}
	h := readDeposit(heldRow("completed"), nil, d)
	var sum float64
	for _, take := range []float64{33.33, 33.33, 0.01, 33.33} {
		tax := h.taxOf(take, d)
		require.LessOrEqual(t, tax, h.taxHeld)
		h.use(types.DepositUse{Amount: take, TaxAmount: tax}, d)
		sum += tax
	}
	require.InDelta(t, 9.09, sum, 1e-9)
	require.Zero(t, h.held)
	require.Zero(t, h.taxHeld)
}
