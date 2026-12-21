//go:build integration

package erp

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestCheckoutBookings rings up three sales in a new shop and compares every
// row each one wrote (totals, tenders, stock, movements, ledger, events) and
// everything it locked, in order, with testdata/checkout. The files were
// recorded before checkout's reads and writes were batched: a change that only
// makes checkout faster must leave them as they are. Set
// UPDATE_CHECKOUT_BOOKINGS=1 to record a change to what a sale books.
func TestCheckoutBookings(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	s := openCheckoutShop(ctx, t)
	for _, sale := range []struct {
		name string
		body func(context.Context) map[string]any
	}{
		{"cash", s.cashSale},
		{"mixed", func(ctx context.Context) map[string]any { return s.mixedSale(ctx, 0) }},
		{"edge", s.edgeSale},
	} {
		release := s.holdEventDelivery(ctx)
		body, since := sale.body(ctx), time.Now()
		saleID, statements, _ := s.checkout(ctx, body)
		written := s.written(ctx, saleID, since)
		release()

		var got strings.Builder
		for _, table := range slices.Sorted(maps.Keys(written)) {
			fmt.Fprintf(&got, "== %s\n", table)
			for _, row := range written[table] {
				got.WriteString(withoutEmptyColumns(t, row) + "\n")
			}
		}
		got.WriteString("== locks and writes, in order\n" + strings.Join(s.lockSteps(statements), "\n") + "\n")

		file := filepath.Join("testdata", "checkout", sale.name+".txt")
		if os.Getenv("UPDATE_CHECKOUT_BOOKINGS") != "" {
			require.NoError(t, os.WriteFile(file, []byte(got.String()), 0o644))
			continue
		}
		want, err := os.ReadFile(file)
		require.NoError(t, err)
		require.Equal(t, string(want), got.String(), "the %s sale no longer books or locks what it did", sale.name)
	}
}

// withoutEmptyColumns leaves out a row's false, zero and empty columns, so a
// new column with such a default does not change every recorded row.
func withoutEmptyColumns(t *testing.T, row string) string {
	t.Helper()
	var columns map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(row), &columns))
	for name, value := range columns {
		switch string(value) {
		case `""`, `false`, `0`, `0.0000`, `[]`, `{}`:
			delete(columns, name)
		}
	}
	var text strings.Builder
	encoder := json.NewEncoder(&text)
	encoder.SetEscapeHTML(false)
	require.NoError(t, encoder.Encode(columns))
	return strings.TrimSpace(text.String())
}
