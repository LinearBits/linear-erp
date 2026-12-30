package repository

import (
	"testing"

	"github.com/stretchr/testify/require"

	returnstypes "github.com/LinearBits/linear-erp/internal/modules/returns/types"
)

func TestReturnWindowKeepsCurrenciesSeparateAndCountsVoidsOnce(t *testing.T) {
	out := &returnstypes.ReturnWindowMetrics{}
	cash := returnstypes.ReturnMethodTotal{Method: "cash", Count: 2, Amount: 40}
	card := returnstypes.ReturnMethodTotal{Method: "card", Count: 1, Amount: 10}
	void := returnstypes.ReturnMethodTotal{Method: "other"}
	addWindowRow(out, nil, cash, 3, 1)
	addWindowRow(out, nil, card, 1, 0)
	addWindowRow(out, nil, void, 0, 2)

	eur, usd := "EUR", "USD"
	addWindowRow(out, &eur, returnstypes.ReturnMethodTotal{Method: "cash", Count: 1, Amount: 25}, 2, 1)
	addWindowRow(out, &usd, returnstypes.ReturnMethodTotal{Method: "cash", Count: 1, Amount: 15}, 1, 0)
	addWindowRow(out, &usd, card, 1, 0)
	addWindowRow(out, &usd, void, 0, 2)

	require.Equal(t, int64(3), out.Count)
	require.Equal(t, int64(3), out.Voided)
	require.Equal(t, []returnstypes.ReturnMethodTotal{cash, card}, out.ByMethod)
	require.Equal(t, 50.0, out.Refunded)
	require.Equal(t, 4.0, out.RestockingFees)
	require.Len(t, out.ByCurrency, 2)
	require.Equal(t, 25.0, out.ByCurrency[0].Refunded)
	require.Equal(t, 25.0, out.ByCurrency[1].Refunded)
	require.Equal(t, 2.0, out.ByCurrency[1].RestockingFees)
	require.Len(t, out.ByCurrency[1].ByMethod, 2)
}
