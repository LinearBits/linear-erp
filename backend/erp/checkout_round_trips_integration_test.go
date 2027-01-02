//go:build integration

package erp

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// The database round trips of one checkout once caches are warm. A sale that
// needs more has gained a read or write of its own, or lost a batch: lower
// these when checkout needs fewer, and raise them only for a new step.
const (
	cashSaleTrips  = 103
	mixedSaleTrips = 136
)

// TestCheckoutRoundTrips pins what a 20-line sale costs in round trips, and
// that a longer cart costs no more: nothing in checkout may go to the
// database once per line.
func TestCheckoutRoundTrips(t *testing.T) {
	t.Run("without ticketing", func(t *testing.T) {
		checkCheckoutRoundTrips(t, 0, "ticketing")
	})
	t.Run("with ticketing", func(t *testing.T) {
		// Ticketing looks up the whole cart's product IDs in a single query.
		checkCheckoutRoundTrips(t, 1)
	})
}

func checkCheckoutRoundTrips(t *testing.T, ticketLookupTrips int, disabledApps ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	s := openCheckoutShopWithout(ctx, t, disabledApps...)

	// The fewest of several sales: one may reload a cache whose time is up.
	fewest := func(body func() map[string]any) int {
		t.Helper()
		least := 0
		for range 6 {
			if _, _, trips := s.checkout(ctx, body()); least == 0 || trips < least {
				least = trips
			}
		}
		return least
	}
	require.LessOrEqual(t, fewest(func() map[string]any { return s.cashSale(ctx) }), cashSaleTrips+ticketLookupTrips, "cash sale")
	require.LessOrEqual(t, fewest(func() map[string]any { return s.mixedSale(ctx, 0) }), mixedSaleTrips+ticketLookupTrips, "mixed sale")

	plain := func(lines int) int {
		return fewest(func() map[string]any {
			body, total := s.saleBody(s.cart(ctx)[:lines])
			body["payment_method"], body["amount_received"], body["change_given"] = "cash", total, 0
			return body
		})
	}
	require.Equal(t, plain(3), plain(12), "a longer cart may not take more round trips")
}
