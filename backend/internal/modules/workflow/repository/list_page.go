package repository

import "math"

func listPage(page, size, fallbackSize int) (int, int, int) {
	if size <= 0 {
		size = fallbackSize
	}
	if page <= 0 {
		page = 1
	}
	return page, size, PageOffset(page, size)
}

// PageOffset is the number of rows before the 1-based page at the given page
// size. Page numbers come from requests, so it saturates instead of
// overflowing: a page that far out is past the end of any list, never a
// negative offset.
func PageOffset(page, size int) int {
	if page <= 1 || size <= 0 {
		return 0
	}
	if page-1 > math.MaxInt/size {
		return math.MaxInt
	}
	return (page - 1) * size
}
