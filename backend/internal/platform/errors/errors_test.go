package errors_test

import (
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/apperr"
	platformerrors "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestPlatformErrorsAliasApperr(t *testing.T) {
	err := apperr.NotFound("product", "p-1")
	var target *platformerrors.AppError
	if !errors.As(err, &target) {
		t.Fatal("expected *apperr.AppError to satisfy errors.As for *platformerrors.AppError")
	}
	if !platformerrors.IsNotFound(err) {
		t.Fatal("expected platformerrors.IsNotFound to recognize apperr error")
	}
	pErr := platformerrors.Validation("invalid")
	var leafTarget *apperr.AppError
	if !errors.As(pErr, &leafTarget) {
		t.Fatal("expected *platformerrors.AppError to satisfy errors.As for *apperr.AppError")
	}
}
