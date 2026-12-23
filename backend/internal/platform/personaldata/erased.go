package personaldata

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// ErasedColumn says when a customer or an employee was erased. Only an erasure
// sets it.
const ErasedColumn = "anonymized_at"

// RefuseErased keeps an erased person erased: their record takes no new name and
// does not come back to the lists. Someone who returns gets a new record.
func RefuseErased(ctx context.Context, reader companyday.CompanyReader, entity, id string) error {
	if reader == nil || id == "" {
		return nil
	}
	row, err := reader.Get(ctx, entity, id)
	if err != nil {
		return err
	}
	if row[ErasedColumn] != nil {
		return apperr.Conflict("this person's details were erased at their request; add them as new instead")
	}
	return nil
}
