package pgerr

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/pkg/apperr"
)

func TestIsUniqueViolation(t *testing.T) {
	if !IsUniqueViolation(&pgconn.PgError{Code: "23505"}) {
		t.Fatal("expected unique violation")
	}
	if IsUniqueViolation(&pgconn.PgError{Code: "23503"}) {
		t.Fatal("expected a foreign-key error to fail")
	}
	wrapped := fmt.Errorf("insert: %w", &pgconn.PgError{Code: "23505"})
	if !IsUniqueViolation(wrapped) {
		t.Fatal("expected a wrapped unique violation")
	}
	if IsUniqueViolation(errors.New("other")) || IsUniqueViolation(nil) {
		t.Fatal("expected unrelated errors to fail")
	}
}

func TestIsUniqueConflict(t *testing.T) {
	if !IsUniqueConflict(apperr.Conflict("exists")) {
		t.Fatal("expected a mapped conflict")
	}
	if !IsUniqueConflict(&pgconn.PgError{Code: "23505"}) {
		t.Fatal("expected a postgres unique violation")
	}
	if IsUniqueConflict(errors.New("other")) {
		t.Fatal("expected an unrelated error to fail")
	}
}
