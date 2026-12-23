package http

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

const busyClientMessage = "Somebody else is changing the same records right now. Please try again."

// whenBusy turns a request that found no turn among others changing the same
// records, once its transaction used up its tries, into an answer that says so.
// It is a 429, not a conflict: the same request goes through a moment later, and
// a till that syncs an offline sale keeps the sale waiting instead of giving it
// up. The idempotency store does not keep a 429 either.
func whenBusy(err error) (error, bool) {
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, db.ErrStaleSnapshot):
	case errors.As(err, &pgErr) && (pgErr.Code == "40001" || pgErr.Code == "40P01" || pgErr.Code == "55P03"):
		// serialization_failure, deadlock_detected, lock_not_available
	default:
		return err, false
	}
	busy := apperr.RateLimited(busyClientMessage)
	busy.Err = err
	return busy, true
}
