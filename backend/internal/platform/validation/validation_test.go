package validation

import (
	"errors"
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestRequired(t *testing.T) {
	if err := Required("name", "hello"); err != nil {
		t.Errorf("expected no error for non-empty, got %v", err)
	}
	if err := Required("name", ""); err == nil {
		t.Error("expected error for empty string")
	}
	if err := Required("name", "   "); err == nil {
		t.Error("expected error for whitespace-only string")
	}
}

func TestEmail(t *testing.T) {
	if err := Email("email", "user@example.com"); err != nil {
		t.Errorf("expected no error for valid email, got %v", err)
	}
	if err := Email("email", "not-an-email"); err == nil {
		t.Error("expected error for invalid email")
	}
}

func TestPasswordStrength(t *testing.T) {
	if err := PasswordStrength("Abc12345!Wxyz"); err != nil {
		t.Errorf("expected no error for strong password, got %v", err)
	}
	if err := PasswordStrength("short"); err == nil {
		t.Error("expected error for short password")
	}
	if err := PasswordStrength("alllowercase1"); err == nil {
		t.Error("expected error for missing uppercase")
	}
	if err := PasswordStrength("ALLUPPERCASE1"); err == nil {
		t.Error("expected error for missing lowercase")
	}
	if err := PasswordStrength("NoDigitsHere"); err == nil {
		t.Error("expected error for missing digits")
	}
	if err := PasswordStrength("Aa1!" + strings.Repeat("x", 69)); err == nil {
		t.Error("expected error for a password over bcrypt's 72-byte limit")
	}
	if err := PasswordStrength("Aa1!" + strings.Repeat("x", 68)); err != nil {
		t.Errorf("expected a 72-byte password to pass, got %v", err)
	}
}

func TestErrors(t *testing.T) {
	var ve Errors
	ve.Add(nil)
	ve.Add(Required("email", ""))
	ve.Add(Required("name", ""))

	err := ve.ToError()
	if err == nil {
		t.Error("expected error from non-empty Errors")
	}
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) || appErr.Message != "email is required; name is required" {
		t.Errorf("expected the joined field messages without code prefixes, got %v", err)
	}

	var emptyVE Errors
	emptyVE.Add(nil)
	if emptyVE.ToError() != nil {
		t.Error("expected nil for empty Errors")
	}
}
