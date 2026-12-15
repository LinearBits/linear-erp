package session

import (
	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

type mfaRequiredError struct {
	*apperr.AppError
}

func (e *mfaRequiredError) Unwrap() error { return authtypes.ErrMFARequired }

func (e *mfaRequiredError) As(target any) bool {
	if t, ok := target.(**apperr.AppError); ok {
		*t = e.AppError
		return true
	}
	return false
}

// MFAEnrollmentRequiredReason marks a login refused because the account must
// enroll an authenticator first (error details carry enrollment_token).
const MFAEnrollmentRequiredReason = "mfa_enrollment_required"

func wrapMFARequired() error {
	return &mfaRequiredError{AppError: apperr.Forbidden("multi-factor authentication is required")}
}
