package apperr

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestNotFound(t *testing.T) {
	err := NotFound("product", "abc-123")
	if err.Status != http.StatusNotFound {
		t.Errorf("expected status 404, got %d", err.Status)
	}
	if err.Code != CodeNotFound {
		t.Errorf("expected code not_found, got %s", err.Code)
	}
	if err.Error() == "" {
		t.Error("expected non-empty error message")
	}
}

func TestConflict(t *testing.T) {
	err := Conflict("email already exists")
	if err.Status != http.StatusConflict {
		t.Errorf("expected status 409, got %d", err.Status)
	}
	if err.Code != CodeConflict {
		t.Errorf("expected code conflict, got %s", err.Code)
	}
}

func TestValidation(t *testing.T) {
	err := Validation("name is required")
	if err.Status != http.StatusUnprocessableEntity {
		t.Errorf("expected status 422, got %d", err.Status)
	}
}

func TestDomainErrorHTTPMapping(t *testing.T) {
	err := Domain(CodeValidation, "invalid PIN", http.StatusUnprocessableEntity)
	mapped := ToHTTPError(err)

	if status := HTTPStatus(mapped); status != http.StatusUnprocessableEntity {
		t.Fatalf("HTTPStatus(ToHTTPError(Domain)) = %d, want 422", status)
	}
	if code := ToCode(mapped); code != CodeValidation {
		t.Fatalf("ToCode(ToHTTPError(Domain)) = %q, want %q", code, CodeValidation)
	}
	if errorCode := ToErrorCode(mapped); errorCode != ErrCodeBusinessRule {
		t.Fatalf("ToErrorCode(ToHTTPError(Domain)) = %d, want %d", errorCode, ErrCodeBusinessRule)
	}
}

func TestInternal(t *testing.T) {
	inner := fmt.Errorf("db connection failed")
	err := Internal("database error", inner)
	if err.Status != http.StatusInternalServerError {
		t.Errorf("expected status 500, got %d", err.Status)
	}
	if !errors.Is(err, inner) {
		t.Error("expected Unwrap to return inner error")
	}
}

func TestWrap(t *testing.T) {
	original := NotFound("user", "123")
	wrapped := Wrap("while fetching", original)
	if wrapped.Status != http.StatusNotFound {
		t.Errorf("expected wrapped error to preserve status 404, got %d", wrapped.Status)
	}
	if wrapped.Code != CodeNotFound {
		t.Errorf("expected wrapped error to preserve code, got %s", wrapped.Code)
	}
}

func TestWrapGenericError(t *testing.T) {
	wrapped := Wrap("something failed", fmt.Errorf("generic error"))
	if wrapped.Status != http.StatusInternalServerError {
		t.Errorf("expected 500 for generic error, got %d", wrapped.Status)
	}
	if wrapped.Message != "something failed: generic error" {
		t.Errorf("Message = %q, want detail appended", wrapped.Message)
	}
}

func TestHTTPStatus(t *testing.T) {
	tests := []struct {
		err    error
		expect int
	}{
		{NotFound("x", "1"), http.StatusNotFound},
		{Forbidden("no access"), http.StatusForbidden},
		{context.Canceled, 499},
		{context.DeadlineExceeded, http.StatusGatewayTimeout},
		{fmt.Errorf("generic"), http.StatusInternalServerError},
	}

	for _, tt := range tests {
		got := HTTPStatus(tt.err)
		if got != tt.expect {
			t.Errorf("HTTPStatus(%v) = %d, want %d", tt.err, got, tt.expect)
		}
	}
}

func TestIsNotFound(t *testing.T) {
	if !IsNotFound(NotFound("x", "1")) {
		t.Error("expected IsNotFound to return true")
	}
	if IsNotFound(Forbidden("no")) {
		t.Error("expected IsNotFound to return false for Forbidden")
	}
}

// Table-driven tests for all AppError constructors.
func TestAppErrorConstructors(t *testing.T) {
	tests := []struct {
		name      string
		build     func() *AppError
		code      Code
		errorCode int
		status    int
	}{
		{
			"NotFound",
			func() *AppError { return NotFound("e", "id") },
			CodeNotFound,
			ErrCodeNotFound,
			http.StatusNotFound,
		},
		{
			"NotFoundMsg",
			func() *AppError { return NotFoundMsg("msg") },
			CodeNotFound,
			ErrCodeNotFound,
			http.StatusNotFound,
		},
		{"Conflict", func() *AppError { return Conflict("dup") }, CodeConflict, ErrCodeConflict, http.StatusConflict},
		{
			"Validation",
			func() *AppError { return Validation("required") },
			CodeValidation,
			ErrCodeRequiredField,
			http.StatusUnprocessableEntity,
		},
		{
			"BadRequest",
			func() *AppError { return BadRequest("bad") },
			CodeBadRequest,
			ErrCodeBadRequest,
			http.StatusBadRequest,
		},
		{
			"MethodNotAllowed",
			func() *AppError { return MethodNotAllowed("get only") },
			CodeMethodNotAllowed,
			ErrCodeMethodNotAllowed,
			http.StatusMethodNotAllowed,
		},
		{
			"PayloadTooLarge",
			func() *AppError { return PayloadTooLarge("too big") },
			CodeBadRequest,
			ErrCodeBadRequest,
			http.StatusRequestEntityTooLarge,
		},
		{
			"Unauthorized",
			func() *AppError { return Unauthorized("expired") },
			CodeUnauthorized,
			ErrCodeTokenInvalid,
			http.StatusUnauthorized,
		},
		{
			"UnauthorizedWithCode",
			func() *AppError { return UnauthorizedWithCode(ErrCodeTokenExpired, "expired") },
			CodeUnauthorized,
			ErrCodeTokenExpired,
			http.StatusUnauthorized,
		},
		{
			"Forbidden",
			func() *AppError { return Forbidden("denied") },
			CodeForbidden,
			ErrCodeForbidden,
			http.StatusForbidden,
		},
		{
			"RateLimited",
			func() *AppError { return RateLimited("slow down") },
			CodeRateLimited,
			ErrCodeRateLimited,
			http.StatusTooManyRequests,
		},
		{
			"NotImplemented",
			func() *AppError { return NotImplemented("X") },
			CodeNotImplemented,
			ErrCodeNotImplemented,
			http.StatusNotImplemented,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := tt.build()
			if e.Code != tt.code {
				t.Errorf("Code = %s, want %s", e.Code, tt.code)
			}
			if e.ErrorCode != tt.errorCode {
				t.Errorf("ErrorCode = %d, want %d", e.ErrorCode, tt.errorCode)
			}
			if e.Status != tt.status {
				t.Errorf("Status = %d, want %d", e.Status, tt.status)
			}
			if e.Error() == "" {
				t.Error("Error() should be non-empty")
			}
		})
	}
}

func TestInternalWithErr(t *testing.T) {
	inner := fmt.Errorf("inner")
	e := Internal("wrap", inner)
	if !errors.Is(e.Err, inner) {
		t.Error("Internal should set Err")
	}
	if !errors.Is(e, inner) {
		t.Error("errors.Is should unwrap")
	}
}

func TestWithDetails(t *testing.T) {
	e := NotFound("x", "1").WithDetails(map[string]string{"field": "id"})
	if e.Details == nil {
		t.Fatal("Details should be set")
	}
	if e.Code != CodeNotFound {
		t.Errorf("WithDetails should preserve Code, got %s", e.Code)
	}
}

func TestWithErrorCode(t *testing.T) {
	e := NotFound("x", "1").WithErrorCode(3099)
	if e.ErrorCode != 3099 {
		t.Errorf("ErrorCode = %d, want 3099", e.ErrorCode)
	}
}

func TestToCode(t *testing.T) {
	tests := []struct {
		err  error
		want Code
	}{
		{NotFound("a", "b"), CodeNotFound},
		{Conflict("c"), CodeConflict},
		{Validation("v"), CodeValidation},
		{Forbidden("f"), CodeForbidden},
		{context.Canceled, CodeBadRequest},
		{context.DeadlineExceeded, CodeInternal},
		{fmt.Errorf("other"), CodeInternal},
	}
	for _, tt := range tests {
		got := ToCode(tt.err)
		if got != tt.want {
			t.Errorf("ToCode(%v) = %s, want %s", tt.err, got, tt.want)
		}
	}
}

func TestToErrorCode(t *testing.T) {
	tests := []struct {
		err  error
		want int
	}{
		{NotFound("a", "b"), ErrCodeNotFound},
		{Conflict("c"), ErrCodeConflict},
		{context.Canceled, ErrCodeBadRequest},
		{context.DeadlineExceeded, ErrCodeServiceTimeout},
		{fmt.Errorf("other"), ErrCodeInternal},
	}
	for _, tt := range tests {
		got := ToErrorCode(tt.err)
		if got != tt.want {
			t.Errorf("ToErrorCode(%v) = %d, want %d", tt.err, got, tt.want)
		}
	}
}

func TestClientMessage(t *testing.T) {
	tests := []struct {
		err  error
		want string
	}{
		{NotFound("e", "1"), "e with id \"1\" not found"},
		{Conflict("dup"), "dup"},
		{context.Canceled, "request_canceled"},
		{context.DeadlineExceeded, "request_timeout"},
		{fmt.Errorf("secret"), "operation_failed"},
		{Internal("sales.transaction.failed", fmt.Errorf("db down")), "operation_failed"},
		{Validation("Closed."), "Closed."},
		{Validation("مغلق."), "مغلق."},
	}
	for _, tt := range tests {
		got := ClientMessage(tt.err)
		if got != tt.want {
			t.Errorf("ClientMessage(%v) = %q, want %q", tt.err, got, tt.want)
		}
	}
}

func TestWrap_PgUndefinedColumnIncludesContextAndHint(t *testing.T) {
	pgErr := &pgconn.PgError{Code: "42703", ColumnName: "some_column"}
	wrapped := Wrap("filter Product", pgErr)
	msg := ClientMessage(wrapped)
	if msg == "" || msg == "filter Product" {
		t.Fatalf("expected combined DB hint in message, got %q", msg)
	}
	for _, part := range []string{"filter Product", "some_column", "migrations"} {
		if !strings.Contains(msg, part) {
			t.Fatalf("message should contain %q, got %q", part, msg)
		}
	}
}

func TestWrap_PgGenericIncludesSQLState(t *testing.T) {
	pgErr := &pgconn.PgError{Code: "XX999", Message: "synthetic"}
	wrapped := Wrap("list Sale", pgErr)
	msg := ClientMessage(wrapped)
	if msg != "list Sale (PostgreSQL XX999)" {
		t.Fatalf("expected SQLSTATE suffix for generic DB errors, got %q", msg)
	}
}

func TestIsConflict(t *testing.T) {
	if !IsConflict(Conflict("x")) {
		t.Error("IsConflict(Conflict) should be true")
	}
	if IsConflict(NotFound("a", "b")) {
		t.Error("IsConflict(NotFound) should be false")
	}
}

func TestIsForbidden(t *testing.T) {
	if !IsForbidden(Forbidden("x")) {
		t.Error("IsForbidden(Forbidden) should be true")
	}
	if IsForbidden(Validation("x")) {
		t.Error("IsForbidden(Validation) should be false")
	}
}

func TestPlatformAdminWrongSurface(t *testing.T) {
	err := PlatformAdminWrongSurface(
		"platform admin accounts must sign in using the dedicated platform admin URL",
		"http://admin.localhost:5173/platform/",
	)
	if err.ErrorCode != ErrCodePlatformAdminWrongSurface {
		t.Fatalf("ErrorCode=%d want %d", err.ErrorCode, ErrCodePlatformAdminWrongSurface)
	}
	if err.Status != http.StatusForbidden {
		t.Fatalf("Status=%d want %d", err.Status, http.StatusForbidden)
	}
	details, ok := err.Details.(map[string]any)
	if !ok {
		t.Fatalf("Details type %T", err.Details)
	}
	if details["auth_failure_reason"] != "platform_admin_surface_forbidden" {
		t.Fatalf("auth_failure_reason=%v", details["auth_failure_reason"])
	}
	if details["redirect_to"] != "http://admin.localhost:5173/platform/" {
		t.Fatalf("redirect_to=%v", details["redirect_to"])
	}
}

func TestNormalizeDBError(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		wantNil  bool
		wantCode Code
		errCode  int
		wantHTTP int
	}{
		{
			name:    "nil error",
			err:     nil,
			wantNil: true,
		},
		{
			name:    "generic non-DB error",
			err:     fmt.Errorf("some random error"),
			wantNil: true,
		},
		{
			name:     "pgx.ErrNoRows → 404",
			err:      pgx.ErrNoRows,
			wantCode: CodeNotFound,
			errCode:  ErrCodeNotFound,
			wantHTTP: http.StatusNotFound,
		},
		{
			name:     "unique_violation 23505 → 409",
			err:      &pgconn.PgError{Code: "23505", ConstraintName: "users_email_key"},
			wantCode: CodeConflict,
			errCode:  ErrCodeAlreadyExists,
			wantHTTP: http.StatusConflict,
		},
		{
			name:     "foreign_key_violation 23503 → 409 conflict (record referenced by dependent data)",
			err:      &pgconn.PgError{Code: "23503", ConstraintName: "fk_company_id"},
			wantCode: CodeConflict,
			errCode:  ErrCodeConflict,
			wantHTTP: http.StatusConflict,
		},
		{
			name:     "not_null_violation 23502 → 422",
			err:      &pgconn.PgError{Code: "23502", ColumnName: "email"},
			wantCode: CodeValidation,
			errCode:  ErrCodeRequiredField,
			wantHTTP: http.StatusUnprocessableEntity,
		},
		{
			name:     "check_violation 23514 → 422",
			err:      &pgconn.PgError{Code: "23514", ConstraintName: "positive_qty"},
			wantCode: CodeValidation,
			errCode:  ErrCodeInvalidInput,
			wantHTTP: http.StatusUnprocessableEntity,
		},
		{
			name:     "exclusion_violation 23P01 → 409",
			err:      &pgconn.PgError{Code: "23P01", ConstraintName: "shifts_employee_no_overlap"},
			wantCode: CodeConflict,
			errCode:  ErrCodeConflict,
			wantHTTP: http.StatusConflict,
		},
		{
			name:     "invalid_text_representation 22P02 → 400",
			err:      &pgconn.PgError{Code: "22P02", Message: "invalid input syntax for type uuid"},
			wantCode: CodeBadRequest,
			errCode:  ErrCodeInvalidFormat,
			wantHTTP: http.StatusBadRequest,
		},
		{
			name:     "string_data_right_truncation 22001 → 422",
			err:      &pgconn.PgError{Code: "22001", Message: "value too long"},
			wantCode: CodeValidation,
			errCode:  ErrCodeOutOfRange,
			wantHTTP: http.StatusUnprocessableEntity,
		},
		{
			name:     "numeric_value_out_of_range 22003 → 422",
			err:      &pgconn.PgError{Code: "22003", Message: "integer out of range"},
			wantCode: CodeValidation,
			errCode:  ErrCodeOutOfRange,
			wantHTTP: http.StatusUnprocessableEntity,
		},
		{
			name:     "unknown pgconn error → 500",
			err:      &pgconn.PgError{Code: "XX000", Message: "internal error"},
			wantCode: CodeInternal,
			errCode:  ErrCodeDBConstraint,
			wantHTTP: http.StatusInternalServerError,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NormalizeDBError(tt.err)
			if tt.wantNil {
				if got != nil {
					t.Fatalf("expected nil, got %+v", got)
				}
				return
			}
			if got == nil {
				t.Fatal("expected non-nil AppError")
			}
			if got.Code != tt.wantCode {
				t.Errorf("Code = %s, want %s", got.Code, tt.wantCode)
			}
			if got.ErrorCode != tt.errCode {
				t.Errorf("ErrorCode = %d, want %d", got.ErrorCode, tt.errCode)
			}
			if got.Status != tt.wantHTTP {
				t.Errorf("Status = %d, want %d", got.Status, tt.wantHTTP)
			}
		})
	}
}

func TestWrapNormalizesDBErrors(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		wantHTTP int
		wantCode Code
	}{
		{
			name:     "Wrap preserves AppError",
			err:      NotFound("x", "1"),
			wantHTTP: http.StatusNotFound,
			wantCode: CodeNotFound,
		},
		{
			name:     "Wrap normalizes pgx.ErrNoRows to 404",
			err:      pgx.ErrNoRows,
			wantHTTP: http.StatusNotFound,
			wantCode: CodeNotFound,
		},
		{
			name:     "Wrap normalizes unique_violation to 409",
			err:      &pgconn.PgError{Code: "23505", ConstraintName: "idx_email"},
			wantHTTP: http.StatusConflict,
			wantCode: CodeConflict,
		},
		{
			name:     "Wrap normalizes invalid UUID to 400",
			err:      &pgconn.PgError{Code: "22P02"},
			wantHTTP: http.StatusBadRequest,
			wantCode: CodeBadRequest,
		},
		{
			name:     "Wrap falls back to 500 for generic errors",
			err:      fmt.Errorf("connection refused"),
			wantHTTP: http.StatusInternalServerError,
			wantCode: CodeInternal,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wrapped := Wrap("operation failed", tt.err)
			if wrapped.Status != tt.wantHTTP {
				t.Errorf("Status = %d, want %d", wrapped.Status, tt.wantHTTP)
			}
			if wrapped.Code != tt.wantCode {
				t.Errorf("Code = %s, want %s", wrapped.Code, tt.wantCode)
			}
			if tt.name == "Wrap falls back to 500 for generic errors" {
				wantSub := "operation failed: connection refused"
				if wrapped.Message != wantSub {
					t.Errorf("Message = %q, want %q", wrapped.Message, wantSub)
				}
				return
			}
			if wrapped.Message != "operation failed" && tt.wantCode != CodeNotFound {
				if wrapped.Message == "" {
					t.Error("Message should not be empty")
				}
			}
		})
	}
}

func TestWrapSetsMessageForNormalizedErrors(t *testing.T) {
	// Unknown constraint name — raw index name must NOT be exposed; falls back to sanitized form.
	wrapped := Wrap("create product", &pgconn.PgError{Code: "23505", ConstraintName: "products_sku_key", TableName: "products"})
	want := "this product already exists"
	if wrapped.Message != want {
		t.Errorf("Message = %q, want %q", wrapped.Message, want)
	}
	if wrapped.Status != http.StatusConflict {
		t.Errorf("Status = %d, want 409", wrapped.Status)
	}
}

func TestWrapSetsMessageForKnownConstraint(t *testing.T) {
	// Known constraint name — should resolve to the human-readable message.
	wrapped := Wrap("create Tenant", &pgconn.PgError{Code: "23505", ConstraintName: "idx_tenants_host_unique"})
	want := "a tenant with this host already exists"
	if wrapped.Message != want {
		t.Errorf("Message = %q, want %q", wrapped.Message, want)
	}
	if wrapped.Status != http.StatusConflict {
		t.Errorf("Status = %d, want 409", wrapped.Status)
	}
}

func TestNormalizeDBError_WrappedPgError(t *testing.T) {
	inner := &pgconn.PgError{Code: "23505", ConstraintName: "test_key"}
	wrapped := fmt.Errorf("query failed: %w", inner)
	got := NormalizeDBError(wrapped)
	if got == nil {
		t.Fatal("expected non-nil for wrapped pgconn.PgError")
	}
	if got.Status != http.StatusConflict {
		t.Errorf("Status = %d, want 409", got.Status)
	}
}

func TestNormalizeDBError_WrappedErrNoRows(t *testing.T) {
	wrapped := fmt.Errorf("scan failed: %w", pgx.ErrNoRows)
	got := NormalizeDBError(wrapped)
	if got == nil {
		t.Fatal("expected non-nil for wrapped pgx.ErrNoRows")
	}
	if got.Status != http.StatusNotFound {
		t.Errorf("Status = %d, want 404", got.Status)
	}
}

func TestConstraintDetail(t *testing.T) {
	tests := []struct {
		name string
		err  *pgconn.PgError
		want string
	}{
		// Known constraint → human-readable message (no raw index name exposed).
		{
			"known constraint",
			&pgconn.PgError{Code: "23505", ConstraintName: "idx_tenants_host_unique"},
			"a tenant with this host already exists",
		},
		// Unknown constraint with idx_/unique stripped → sanitized form.
		{
			"unknown idx constraint",
			&pgconn.PgError{Code: "23514", ConstraintName: "idx_email"},
			"duplicate value for email",
		},
		// Unknown constraint without idx_ prefix.
		{
			"unknown plain constraint",
			&pgconn.PgError{Code: "23514", ConstraintName: "widgets_label_key"},
			"duplicate value for widgets label key",
		},
		{
			"detail fallback",
			&pgconn.PgError{Code: "23505", Detail: "Key (email)=(a@b.com) already exists."},
			"key (email)=(a@b.com) already exists.",
		},
		{"message fallback", &pgconn.PgError{Code: "23505", Message: "duplicate key"}, "duplicate key"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := constraintDetail(tt.err, "duplicate value for ")
			if got != tt.want {
				t.Errorf("constraintDetail = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestIsClientStatus(t *testing.T) {
	if IsClientStatus(context.Canceled) || IsClientStatus(fmt.Errorf("boom")) {
		t.Fatal("non-app errors are not client status")
	}
	if !IsClientStatus(NotFound("product", "1")) || !IsClientStatus(Forbidden("no")) {
		t.Fatal("expected client status")
	}
	if IsClientStatus(Internal("down", nil)) {
		t.Fatal("internal is not client status")
	}
}

func TestNormalizeDBError_ForeignKeyHidesDriverDetail(t *testing.T) {
	cases := map[string]string{
		`Key (id)=(3f2c) is still referenced from table "sale_items".`: "this record is still in use by other records and cannot be deleted",
		`Key (customer_id)=(9a) is not present in table "customers".`:  "a referenced record does not exist",
	}
	for detail, want := range cases {
		err := NormalizeDBError(&pgconn.PgError{Code: "23503", Detail: detail, ConstraintName: "sale_items_sale_id_fkey"})
		if err == nil || err.Message != want {
			t.Fatalf("detail %q: got %v, want %q", detail, err, want)
		}
		if strings.Contains(err.Message, "Key (") {
			t.Fatalf("driver detail leaked: %q", err.Message)
		}
	}
}

// A violated CHECK constraint is not a duplicate: the message used to read
// "constraint violation: duplicate value for positive qty".
func TestNormalizeDBError_CheckViolationIsNotCalledADuplicate(t *testing.T) {
	check := NormalizeDBError(&pgconn.PgError{Code: "23514", ConstraintName: "positive_qty"})
	if check == nil || check.Message != "constraint violation: positive qty" {
		t.Fatalf("check violation message = %+v", check)
	}
	unique := NormalizeDBError(&pgconn.PgError{Code: "23505", ConstraintName: "idx_products_code_unique"})
	if unique == nil || unique.Message != "this record already exists" {
		t.Fatalf("unique violation message = %+v", unique)
	}
}

// Where no service rule sits in front of a period CHECK (a generic leave
// request or tax report update), the answer used to be the constraint's name
// in words: "constraint violation: leave requests period check".
// A second active loyalty program is refused by a partial unique index; the
// answer says which rule, not "loyalty programs one active ...".
func TestNormalizeDBError_SecondActiveLoyaltyProgramSaysWhatIsWrong(t *testing.T) {
	result := NormalizeDBError(&pgconn.PgError{Code: "23505", ConstraintName: "loyalty_programs_one_active_company_uidx"})
	if result == nil || result.Status != http.StatusConflict {
		t.Fatalf("got %+v", result)
	}
	if !strings.Contains(result.Message, "already has an active loyalty program") || strings.Contains(result.Message, "uidx") {
		t.Fatalf("message = %q", result.Message)
	}
}

func TestNormalizeDBError_PeriodChecksSayWhatIsWrong(t *testing.T) {
	for constraint, want := range map[string]string{
		"leave_requests_period_check":         "constraint violation: end_date must be on or after start_date",
		"chk_tax_reports_period":              "constraint violation: period_end must be on or after period_start",
		"timesheet_entries_clock_order_check": "constraint violation: clock_out must be after clock_in, within 24 hours",
	} {
		got := NormalizeDBError(&pgconn.PgError{Code: "23514", ConstraintName: constraint})
		if got == nil || got.Message != want || got.Status != http.StatusUnprocessableEntity {
			t.Errorf("%s mapped to %+v, want 422 %q", constraint, got, want)
		}
	}
}

// A malformed or impossible date in a filter or payload ("not-a-date",
// "2025-02-30") reaches Postgres as text; it is the client's input, not a
// server fault.
func TestNormalizeDBError_BadDateInputIsABadRequest(t *testing.T) {
	for _, sqlState := range []string{"22007", "22008"} {
		got := NormalizeDBError(&pgconn.PgError{Code: sqlState, Message: `date/time field value out of range: "2025-02-30"`})
		if got == nil || got.Status != http.StatusBadRequest || got.Code != CodeBadRequest || got.Message != "invalid date or time value" {
			t.Fatalf("SQLSTATE %s mapped to %+v", sqlState, got)
		}
		wrapped := Wrap("list Invoice", &pgconn.PgError{Code: sqlState})
		if HTTPStatus(wrapped) != http.StatusBadRequest {
			t.Fatalf("SQLSTATE %s through Wrap: status %d", sqlState, HTTPStatus(wrapped))
		}
	}
}

// users_email_key is unique across tenants, so its conflict must not tell a
// tenant admin that the address is registered in another tenant.
func TestGlobalEmailConflictDoesNotSayRegistered(t *testing.T) {
	got := mapPgError(&pgconn.PgError{Code: "23505", ConstraintName: "users_email_key"})
	if got.Status != http.StatusConflict || got.Message != "this email address is not available" {
		t.Fatalf("users_email_key mapped to %d %q", got.Status, got.Message)
	}
	if strings.Contains(strings.ToLower(got.Message), "registered") || strings.Contains(strings.ToLower(got.Message), "exists") {
		t.Fatalf("message reveals the account: %q", got.Message)
	}
}

func TestPerCompanyKeyMessages(t *testing.T) {
	for constraint, want := range map[string]string{
		"ux_currencies_company_code":           "a currency with this code already exists",
		"ux_registers_company_register_number": "a register with this number already exists",
	} {
		got := mapPgError(&pgconn.PgError{Code: "23505", ConstraintName: constraint})
		if got.Message != want {
			t.Errorf("%s: Message = %q, want %q", constraint, got.Message, want)
		}
	}
}

func TestHRDuplicateMessagesNameTheField(t *testing.T) {
	for constraint, want := range map[string]string{
		"idx_employees_company_number_unique":   "an employee with this employee code already exists",
		"idx_employees_badge_id_company_active": "an employee with this badge ID already exists",
		"idx_employees_company_email_unique":    "an employee with this work email already exists",
		"idx_departments_company_code_unique":   "a department with this code already exists",
		"idx_leave_types_company_name_unique":   "a leave type with this name already exists",
		"idx_company_holidays_company_date":     "a holiday already falls on this date",
		"attendance_employee_id_work_date_key":  "this employee already has attendance for this day; edit that record instead",
		"uq_training_courses_company_code":      "a training course with this code already exists",
		"uq_benefit_enrollments_active":         "the employee is already enrolled in this benefit plan",
	} {
		got := mapPgError(&pgconn.PgError{Code: "23505", ConstraintName: constraint})
		if got.Message != want {
			t.Errorf("%s: Message = %q, want %q", constraint, got.Message, want)
		}
	}
}

func TestCheckViolationFromTriggerKeepsItsMessage(t *testing.T) {
	got := mapPgError(&pgconn.PgError{Code: "23514", Message: "the entry's day 2026-12-05 is outside its timesheet"})
	if got.Message != "the entry's day 2026-12-05 is outside its timesheet" {
		t.Fatalf("Message = %q", got.Message)
	}
	named := mapPgError(&pgconn.PgError{Code: "23514", ConstraintName: "positive_qty", Message: "new row violates check constraint"})
	if named.Message != "constraint violation: positive qty" {
		t.Fatalf("named constraint Message = %q", named.Message)
	}
}

// A duplicate account code or rate date, or a fiscal year that is not a year,
// says what is wrong instead of naming the index or check.
func TestNormalizeDBError_FinanceRulesSayWhatIsWrong(t *testing.T) {
	for _, tc := range []struct{ code, constraint, want string }{
		{"23505", "ux_chart_of_accounts_company_code", "an account with this code already exists"},
		{"23505", "idx_exchange_rates_pair_date", "a rate for this currency pair and date already exists; edit that rate instead"},
		{"23505", "ux_cost_centers_company_code", "a cost center with this code already exists"},
		{"23514", "budgets_fiscal_year_check", "constraint violation: fiscal year must be a four-digit year, such as 2026"},
	} {
		got := NormalizeDBError(&pgconn.PgError{Code: tc.code, ConstraintName: tc.constraint})
		if got == nil || got.Message != tc.want {
			t.Errorf("%s mapped to %+v, want %q", tc.constraint, got, tc.want)
		}
	}
}

func TestMembershipAndTicketDuplicateMessagesNameTheField(t *testing.T) {
	for constraint, want := range map[string]string{
		"members_member_number_scope_uidx":                   "a member with this member number already exists",
		"uq_loyalty_accounts_tenant_company_customer_active": "this customer already has a loyalty account",
		"idx_issued_tickets_event_code_unique":               "a ticket with this code was already issued for this event",
		"idx_b2b_tiers_company_code_unique":                  "a B2B tier with this code already exists",
		"idx_membership_tiers_company_code_unique":           "a membership tier with this code already exists",
		"idx_tickets_company_number_unique":                  "a ticket with this number already exists",
		"idx_support_articles_company_slug_unique":           "an article with this slug already exists",
	} {
		got := mapPgError(&pgconn.PgError{Code: "23505", ConstraintName: constraint})
		if got.Message != want {
			t.Errorf("%s: Message = %q, want %q", constraint, got.Message, want)
		}
	}
}

func TestUniqueViolationNamesRecordAndField(t *testing.T) {
	SetUniqueIndexColumns(map[string][]string{
		"idx_brands_company_code_unique":   {"tenant_id", "company_id", "lower((code)::text)"},
		"idx_issued_tickets_x":             {"event_id", "code"},
		"products_company_id_sku_key":      {"company_id", "sku"},
		"idx_tax_rates_company_rate_scope": {"company_id", "tax_zone_id"},
	})
	defer SetUniqueIndexColumns(nil)
	cases := []struct {
		pg         pgconn.PgError
		msg, field string
	}{
		{pgconn.PgError{Code: "23505", TableName: "brands", ConstraintName: "idx_brands_company_code_unique"}, "a brand with this code already exists", "code"},
		{pgconn.PgError{Code: "23505", TableName: "issued_tickets", ConstraintName: "idx_issued_tickets_x"}, "an issued ticket with this code already exists", "code"},
		{pgconn.PgError{Code: "23505", TableName: "products", ConstraintName: "products_company_id_sku_key"}, "a product with this SKU already exists", "sku"},
		{pgconn.PgError{Code: "23505", TableName: "vendors", Detail: "Key (company_id, email)=(x, a@b.c) already exists."}, "a supplier with this email already exists", "email"},
		{pgconn.PgError{Code: "23505", TableName: "tax_rates", ConstraintName: "idx_tax_rates_company_rate_scope"}, "a tax rate with this tax zone ID already exists", "tax_zone_id"},
		{pgconn.PgError{Code: "23505", TableName: "categories", ConstraintName: "unknown"}, "this category already exists", ""},
		// A mapped message wins and still names the field.
		{pgconn.PgError{Code: "23505", TableName: "users", ConstraintName: "idx_users_email_unique", Detail: "Key (lower(email::text))=(a) already exists."}, "a user with this email already exists", "email"},
	}
	for _, c := range cases {
		got := NormalizeDBError(&c.pg)
		if got == nil || got.Message != c.msg || got.Status != http.StatusConflict {
			t.Errorf("%s: got %+v, want %q", c.pg.ConstraintName, got, c.msg)
			continue
		}
		var field any
		if d, ok := got.Details.(map[string]any); ok {
			field = d["field"]
		}
		if (c.field == "" && field != nil) || (c.field != "" && field != c.field) {
			t.Errorf("%s: field = %v, want %q", c.pg.ConstraintName, field, c.field)
		}
	}
}

func TestWrapKeepsClientMessagesPlain(t *testing.T) {
	if got := Wrap("create order", Validation("credit limit exceeded")).Message; got != "credit limit exceeded" {
		t.Fatalf("client message = %q", got)
	}
	if got := Wrap("load order", Internal("boom", nil)).Message; got != "load order: boom" {
		t.Fatalf("internal message = %q", got)
	}
}
