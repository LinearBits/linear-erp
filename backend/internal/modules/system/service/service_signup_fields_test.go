package service

import (
	"errors"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func signupDetailsField(t *testing.T, err error) string {
	t.Helper()
	var ae *apperr.AppError
	if !errors.As(err, &ae) {
		t.Fatalf("not an AppError: %v", err)
	}
	details, _ := ae.Details.(map[string]any)
	field, _ := details["field"].(string)
	return field
}

func TestWithSignupField_TagsTheFieldTheMessageNames(t *testing.T) {
	cases := map[string]string{
		"name is required (at most 200 characters)": "full_name",
		"email must be a valid email address":       "email",
		"password must be at least 12 characters":   "password",
		"phone is too long":                         "phone",
	}
	for msg, want := range cases {
		if got := signupDetailsField(t, withSignupField(apperr.Validation(msg))); got != want {
			t.Errorf("%q: field = %q, want %q", msg, got, want)
		}
	}
}

func TestWithSignupField_LeavesOtherErrorsAlone(t *testing.T) {
	forbidden := apperr.Forbidden("signup is not available on this host")
	if got := withSignupField(forbidden); !errors.Is(got, forbidden) {
		t.Errorf("forbidden error changed: %v", got)
	}
	if got := signupDetailsField(t, withSignupField(errEmailTaken)); got != "email" {
		t.Errorf("email taken: field = %q, want email", got)
	}
}
