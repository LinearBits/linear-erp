package pagination

import (
	"testing"
)

func TestResolve(t *testing.T) {
	tests := []struct {
		name       string
		page, size int
		wantPage   int32
		wantSize   int32
		wantOffset int32
	}{
		{"defaults", 0, 0, 1, DefaultPageSize, 0},
		{"page 3 size 25", 3, 25, 3, 25, 50},
		{"caps max size", 1, MaxPageSize + 100, 1, MaxPageSize, 0},
		{"negative page", -2, 10, 1, 10, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Resolve(tc.page, tc.size)
			if got.Page != tc.wantPage || got.Size != tc.wantSize || got.Offset != tc.wantOffset {
				t.Fatalf("Resolve(%d,%d) = %+v, want page=%d size=%d offset=%d",
					tc.page, tc.size, got, tc.wantPage, tc.wantSize, tc.wantOffset)
			}
		})
	}
}

func TestResolveWithMax(t *testing.T) {
	got := ResolveWithMax(2, 200, 50)
	if got.Size != 50 || got.Offset != 50 {
		t.Fatalf("got %+v", got)
	}
	got = ResolveWithMax(1, 0, 0)
	if got.Size != DefaultPageSize {
		t.Fatalf("expected default size, got %d", got.Size)
	}
}

func TestIncludeTotalCopiesFilters(t *testing.T) {
	src := map[string]any{"tenant_id": "t1"}
	got := IncludeTotal(src)
	if got["include_total"] != true {
		t.Fatalf("expected include_total, got %#v", got)
	}
	if _, ok := src["include_total"]; ok {
		t.Fatal("IncludeTotal must not mutate the input map")
	}
	if IncludeTotal(nil)["include_total"] != true {
		t.Fatal("nil filters should still include total")
	}
}

func TestSkipTotalCopiesFilters(t *testing.T) {
	src := map[string]any{"session_id": "s1"}
	got := SkipTotal(src)
	if got["__skip_total"] != true {
		t.Fatalf("expected __skip_total, got %#v", got)
	}
	if _, ok := src["__skip_total"]; ok {
		t.Fatal("SkipTotal must not mutate the input map")
	}
	if SkipTotal(nil)["__skip_total"] != true {
		t.Fatal("nil filters should still skip total")
	}
}

func TestScanCapped(t *testing.T) {
	first := make([]string, InternalScanBatch)
	for i := range first {
		first[i] = "a"
	}
	var calls int
	got, err := ScanCapped(InternalScanBatch+10, func(limit, offset int32) ([]string, error) {
		calls++
		if calls == 1 {
			if limit != int32(InternalScanBatch) || offset != 0 {
				t.Fatalf("first page limit/offset = %d/%d", limit, offset)
			}
			return first, nil
		}
		if limit != 10 || offset != int32(InternalScanBatch) {
			t.Fatalf("second page limit/offset = %d/%d", limit, offset)
		}
		return []string{"b", "c"}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != InternalScanBatch+2 || got[0] != "a" || got[len(got)-1] != "c" {
		t.Fatalf("got %d rows", len(got))
	}

	calls = 0
	got, err = ScanCapped(2, func(limit, offset int32) ([]string, error) {
		calls++
		if limit != 2 {
			t.Fatalf("capped limit = %d", limit)
		}
		return []string{"x", "y", "z"}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "x" || got[1] != "y" || calls != 1 {
		t.Fatalf("cap should keep two rows, got %v calls=%d", got, calls)
	}
}
