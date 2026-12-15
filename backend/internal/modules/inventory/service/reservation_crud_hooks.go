package service

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// A StockReservation row mirrors quantity_reserved on its stock level. The
// reserve/release/fulfil/expiry paths keep both in step; a generic entity
// write that creates, reshapes or drops an active hold on its own would leave
// quantity_reserved counting a hold that no longer exists (or never did).

type reservationInternalWriteKey struct{}

func withReservationInternalWrite(ctx context.Context) context.Context {
	return context.WithValue(ctx, reservationInternalWriteKey{}, true)
}

func isReservationInternalWrite(ctx context.Context) bool {
	v, _ := ctx.Value(reservationInternalWriteKey{}).(bool)
	return v
}

// reference_id too: a hold moved to another reference is never consumed by
// the sale it was placed for, and blocks the stock until it expires.
var reservationLockedFields = []string{
	"quantity", "product_id", "product_variant_id", "warehouse_id", "status", "expires_at", "reference_id",
}

func stockReservationBeforeCreateHook(ctx context.Context, _ map[string]any) error {
	if isReservationInternalWrite(ctx) {
		return nil
	}
	return apperr.Validation("stock holds are created through reserveStock")
}

func (s *DefaultService) stockReservationBeforeUpdateHook(ctx context.Context, id string, data map[string]any) error {
	if isReservationInternalWrite(ctx) {
		return nil
	}
	hold, err := s.Repo().Get(ctx, "StockReservation", id)
	if err != nil || hold == nil {
		return err
	}
	for _, f := range reservationLockedFields {
		v, ok := data[f]
		if !ok || sameFieldValue(v, hold[f]) {
			continue
		}
		return apperr.Validation(f + " of a stock hold is set by reserve and release")
	}
	return nil
}

func stockReservationBeforeDeleteHook(ctx context.Context, _ string) error {
	if isReservationInternalWrite(ctx) {
		return nil
	}
	return apperr.Validation("a stock hold is released through releaseStockReservation")
}

func sameQuantity(a, b any) bool {
	fa, okA := conv.AsFloat64(a)
	fb, okB := conv.AsFloat64(b)
	return okA && okB && math.Abs(fa-fb) < 1e-9
}

// sameFieldValue compares a written field with the stored one: numerically
// when both are numbers (a stored numeric can come back as a string), else as
// text, nil being empty. conv.AsString alone is "" for any number, so a
// quantity change compared that way always looked unchanged.
func sameFieldValue(a, b any) bool {
	if sameQuantity(a, b) {
		return true
	}
	text := func(v any) string {
		if v == nil {
			return ""
		}
		return strings.TrimSpace(fmt.Sprint(v))
	}
	return text(a) == text(b)
}
