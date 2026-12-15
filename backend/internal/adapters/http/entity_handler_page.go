package http

import (
	"fmt"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func resolveRequestedPage(size, limit, page int) (int, int, error) {
	if size <= 0 {
		size = limit
	}
	if page <= 0 {
		page = 1
	}
	if page > maxPage {
		return 0, 0, apperr.BadRequest(fmt.Sprintf("page exceeds maximum: %d", maxPage))
	}
	return size, page, nil
}
