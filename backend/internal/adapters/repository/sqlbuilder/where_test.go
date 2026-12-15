package sqlbuilder

import "testing"

func TestWhereAND(t *testing.T) {
	if got := WhereAND(nil); got != "WHERE TRUE" {
		t.Fatalf("empty: %q", got)
	}
	if got := WhereAND([]string{"a = 1", "b = 2"}); got != "WHERE a = 1 AND b = 2" {
		t.Fatalf("join: %q", got)
	}
}
