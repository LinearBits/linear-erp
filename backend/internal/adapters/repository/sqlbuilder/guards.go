package sqlbuilder

import (
	"fmt"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// MaxGroupByFields caps how many GROUP BY columns a single query may use.
const MaxGroupByFields = 1

// ValidateGroupByCount rejects queries that exceed MaxGroupByFields.
func ValidateGroupByCount(fields []string) error {
	if len(fields) <= MaxGroupByFields {
		return nil
	}
	return apperr.BadRequest(fmt.Sprintf(
		"too many group_by fields (%d); maximum is %d",
		len(fields), MaxGroupByFields,
	))
}
