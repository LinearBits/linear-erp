package defaultwarehouse

import (
	"context"
	"testing"
	"time"
)

func row(id string, active bool, created time.Time) map[string]any {
	r := map[string]any{"id": id, "is_active": active}
	if !created.IsZero() {
		r["created_at"] = created
	}
	return r
}

func TestPick_OldestActiveThenLowestID(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 1, d, 9, 0, 0, 0, time.UTC) }
	cases := []struct {
		name string
		rows []map[string]any
		want string
	}{
		{"none", nil, ""},
		{"oldest wins over a lower id", []map[string]any{row("a", true, day(5)), row("z", true, day(1))}, "z"},
		{"active beats an older inactive one", []map[string]any{row("old", false, day(1)), row("new", true, day(9))}, "new"},
		{"inactive only is still chosen", []map[string]any{row("x", false, day(3))}, "x"},
		{"same time: lowest id", []map[string]any{row("b", true, day(2)), row("a", true, day(2))}, "a"},
		{"undated sorts last", []map[string]any{row("a", true, time.Time{}), row("b", true, day(7))}, "b"},
		{"archived counts as inactive", []map[string]any{
			{"id": "arch", "is_active": true, "archived": true, "created_at": day(1)}, row("live", true, day(4)),
		}, "live"},
	}
	for _, c := range cases {
		if got := Pick(c.rows); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}

func TestID_ReadsEveryPage(t *testing.T) {
	var rows []map[string]any
	for i := 0; i < int(page)+5; i++ {
		id := string(rune('a'+i%26)) + string(rune('a'+i/26))
		rows = append(rows, row(id, true, time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(i)*time.Hour)))
	}
	// The oldest warehouse sits on the second page.
	rows = append(rows, row("oldest", true, time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)))
	list := func(_ context.Context, _ map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
		end := int(offset + limit)
		if end > len(rows) {
			end = len(rows)
		}
		return rows[offset:end], int64(len(rows)), nil
	}
	got, err := ID(context.Background(), "c1", list)
	if err != nil || got != "oldest" {
		t.Fatalf("got %q, %v", got, err)
	}
}
