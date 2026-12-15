package postgres

import (
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/store"
)

// A list longer than 500 values used to be cut to its first 500: "in" lost
// rows and "not_in" returned rows the caller had excluded.
func TestLongInListsAreNotTruncated(t *testing.T) {
	ids := make([]string, 750)
	for i := range ids {
		ids[i] = "id-" + strings.Repeat("x", i%7) + string(rune('a'+i%26))
	}
	for _, op := range []string{"in", "not_in"} {
		where, args := appendSafeFilterClauses(nil, nil, []store.FilterOption{{Field: "customer_id", Op: op, Value: ids}})
		if len(where) != 1 || len(args) != 1 {
			t.Fatalf("%s: where=%v args=%d, want one clause with one array parameter", op, where, len(args))
		}
		list, ok := args[0].([]string)
		if !ok || len(list) != len(ids) {
			t.Fatalf("%s: the parameter carries %d of %d values", op, len(list), len(ids))
		}
		if op == "in" && where[0] != "customer_id::text = ANY($1::text[])" {
			t.Fatalf("in: %s", where[0])
		}
		if op == "not_in" && where[0] != "customer_id::text <> ALL($1::text[])" {
			t.Fatalf("not_in: %s", where[0])
		}
	}
	// Short lists keep one typed placeholder per value (and the column's index).
	where, args := appendSafeFilterClauses(nil, nil, []store.FilterOption{{Field: "customer_id", Op: "in", Value: ids[:3]}})
	if len(args) != 3 || where[0] != "customer_id IN ($1, $2, $3)" {
		t.Fatalf("short list: %v %v", where, args)
	}
}
