package pagination

import (
	"context"
	"errors"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func countingList(total int, calls *int) func(limit, offset int32) ([]int, error) {
	return func(limit, offset int32) ([]int, error) {
		*calls++
		out := make([]int, 0, limit)
		for i := int(offset); i < total && len(out) < int(limit); i++ {
			out = append(out, i)
		}
		return out, nil
	}
}

func TestSelectPageWithoutAPageIsBounded(t *testing.T) {
	var calls int
	rows, err := SelectPage(context.Background(), countingList(1234, &calls))
	if err != nil || len(rows) != 1234 {
		t.Fatalf("a list under the bound comes back whole: %d rows, err=%v", len(rows), err)
	}

	calls = 0
	rows, err = SelectPage(context.Background(), countingList(MaxUnpagedRows, &calls))
	if err != nil || len(rows) != MaxUnpagedRows {
		t.Fatalf("exactly the bound is allowed: %d rows, err=%v", len(rows), err)
	}

	calls = 0
	rows, err = SelectPage(context.Background(), countingList(5_000_000, &calls))
	if !errors.Is(err, ErrUnpagedListTooLong) || rows != nil {
		t.Fatalf("a huge table must be refused, not walked or cut short: %d rows, err=%v", len(rows), err)
	}
	if apperr.HTTPStatus(err) != 400 {
		t.Fatalf("the refusal must reach the client as 400, got %d", apperr.HTTPStatus(err))
	}
	if most := MaxUnpagedRows/InternalScanBatch + 2; calls > most {
		t.Fatalf("read %d batches of a 5,000,000-row table; the scan must stop at the bound (%d)", calls, most)
	}

	// An explicit page is one query, whatever the table size.
	calls = 0
	rows, err = SelectPage(WithResolved(context.Background(), 3, 50), countingList(5_000_000, &calls))
	if err != nil || len(rows) != 50 || calls != 1 || rows[0] != 100 {
		t.Fatalf("page 3 of 50: %d rows first=%v calls=%d err=%v", len(rows), rows, calls, err)
	}
}
