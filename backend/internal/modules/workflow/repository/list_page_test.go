package repository

import (
	"math"
	"testing"
)

func TestListPage(t *testing.T) {
	page, size, offset := listPage(0, 0, 20)
	if page != 1 || size != 20 || offset != 0 {
		t.Fatalf("defaults = %d %d %d", page, size, offset)
	}
	page, size, offset = listPage(0, -1, 50)
	if page != 1 || size != 50 || offset != 0 {
		t.Fatalf("fallback = %d %d %d", page, size, offset)
	}
	page, size, offset = listPage(3, 10, 20)
	if page != 3 || size != 10 || offset != 20 {
		t.Fatalf("kept = %d %d %d", page, size, offset)
	}
	// The page number of a request is unbounded; its offset must stay a valid
	// (non-negative) OFFSET instead of wrapping around.
	if _, _, offset = listPage(math.MaxInt, 200, 20); offset != math.MaxInt {
		t.Fatalf("offset of the largest page = %d, want it saturated at %d", offset, math.MaxInt)
	}
}

func TestPageOffset(t *testing.T) {
	cases := []struct {
		name       string
		page, size int
		want       int
	}{
		{name: "first page", page: 1, size: 20, want: 0},
		{name: "later page", page: 4, size: 25, want: 75},
		{name: "page below one", page: 0, size: 20, want: 0},
		{name: "negative page", page: -7, size: 20, want: 0},
		{name: "no page size", page: 9, size: 0, want: 0},
		{name: "largest product that fits", page: math.MaxInt/200 + 1, size: 200, want: (math.MaxInt / 200) * 200},
		{name: "first product that does not fit", page: math.MaxInt/200 + 2, size: 200, want: math.MaxInt},
		{name: "largest page", page: math.MaxInt, size: 200, want: math.MaxInt},
		{name: "largest page and size", page: math.MaxInt, size: math.MaxInt, want: math.MaxInt},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := PageOffset(tc.page, tc.size); got != tc.want {
				t.Fatalf("PageOffset(%d, %d) = %d, want %d", tc.page, tc.size, got, tc.want)
			}
		})
	}
}
