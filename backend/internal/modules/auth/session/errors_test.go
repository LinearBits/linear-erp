package session

import (
	"errors"
	"testing"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestMFARequiredError_AsAppError(t *testing.T) {
	err := wrapMFARequired()
	if !errors.Is(err, authtypes.ErrMFARequired) {
		t.Fatal("expected authtypes.ErrMFARequired")
	}
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) {
		t.Fatal("expected AppError via As")
	}
	if appErr == nil {
		t.Fatal("AppError should be non-nil")
	}
}

func TestMFARequiredError_Unwrap(t *testing.T) {
	err := wrapMFARequired()
	if !errors.Is(err, authtypes.ErrMFARequired) {
		t.Fatal("expected unwrap to authtypes.ErrMFARequired")
	}
}
