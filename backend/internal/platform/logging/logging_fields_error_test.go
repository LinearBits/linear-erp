package logging

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestLogAndReturnNormalizesWrappedDatabaseConstraint(t *testing.T) {
	err := fmt.Errorf("transaction failed: %w", &pgconn.PgError{
		Code:       "23502",
		ColumnName: "work_order_id",
	})

	got := LogAndReturn(context.Background(), "crud.create.failed", err)
	if status := apperr.HTTPStatus(got); status != http.StatusUnprocessableEntity {
		t.Fatalf("HTTP status = %d, want %d; err=%v", status, http.StatusUnprocessableEntity, got)
	}
	if code := apperr.ToCode(got); code != apperr.CodeValidation {
		t.Fatalf("error code = %s, want %s", code, apperr.CodeValidation)
	}
}

func TestLogAndReturnKeepsDatabaseRefusalMessageWithoutEventName(t *testing.T) {
	err := fmt.Errorf("tx: %w", &pgconn.PgError{Code: "23505", ConstraintName: "idx_customers_company_phone_unique"})
	got := LogAndReturn(context.Background(), "crud.create.failed", err)
	var appErr *apperr.AppError
	if !errors.As(got, &appErr) || appErr.Message != "a customer with this phone number already exists" {
		t.Fatalf("message = %v, want the duplicate message without the log event name", got)
	}
	if status := apperr.HTTPStatus(got); status != http.StatusConflict {
		t.Fatalf("HTTP status = %d, want %d", status, http.StatusConflict)
	}
}

func TestLogModuleInfraErrorReturnsOriginal(t *testing.T) {
	err := fmt.Errorf("lookup failed")
	got := LogModuleInfraError(context.Background(), "giftcards", "giftcards.lookup_failed", "get_balance", "lookup_code", err)
	if !errors.Is(got, err) {
		t.Fatal("module infra log should return the original error")
	}
	canceled := context.Canceled
	if !errors.Is(LogModuleInfraError(context.Background(), "storage", "storage.read_failed", "upload_object", "read_body", canceled), canceled) {
		t.Fatal("canceled error should be returned unchanged")
	}
}

func TestLogAndReturnPreservesTypedDomainError(t *testing.T) {
	want := apperr.Conflict("record must be archived")
	if got := LogAndReturn(context.Background(), "crud.delete.failed", want); !errors.Is(got, want) {
		t.Fatalf("typed domain error changed: got %v want %v", got, want)
	}
}
