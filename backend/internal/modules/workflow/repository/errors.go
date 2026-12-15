package repository

import (
	"errors"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

var errNotFound = errors.New("workflow: not found")

// MapRepoError converts repository sentinels to platform AppError values.
func MapRepoError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, errNotFound) {
		return apperr.NotFoundMsg("workflow record not found")
	}
	return err
}

// NotFound returns the repository not-found sentinel (map with MapRepoError at boundaries).
func NotFound() error { return errNotFound }
