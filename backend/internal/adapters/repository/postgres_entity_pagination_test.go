package repository

import (
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestNormalizeOffsetPaginationRejectsDeepOffset(t *testing.T) {
	if _, err := normalizeOffsetPagination(500, 100001); !apperr.IsBadRequest(err) {
		t.Fatalf("deep offset error = %v, want bad request", err)
	}
	pg, err := normalizeOffsetPagination(500, 100000)
	if err != nil || pg.limit != 500 || pg.offset != 100000 {
		t.Fatalf("boundary page = %+v, err = %v", pg, err)
	}
	pg, err = normalizeOffsetPagination(0, -1)
	if err != nil || pg.limit != 50 || pg.offset != 0 {
		t.Fatalf("default page = %+v, err = %v", pg, err)
	}
}
