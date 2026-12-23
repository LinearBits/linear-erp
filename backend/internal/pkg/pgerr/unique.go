package pgerr

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/pkg/apperr"
)

// IsUniqueViolation reports a Postgres unique_violation (SQLSTATE 23505).
func IsUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// IsUniqueViolationOf reports a unique_violation of the named constraint.
func IsUniqueViolationOf(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == constraint
}

// IsCheckViolation reports a Postgres check_violation (SQLSTATE 23514), which
// is also what the appointment slot guard raises for a time that is taken.
func IsCheckViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23514"
}

// IsUniqueConflict reports a mapped conflict or a Postgres unique_violation.
func IsUniqueConflict(err error) bool {
	return apperr.IsConflict(err) || IsUniqueViolation(err)
}
