package apperr

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type Code string

const (
	CodeNotFound             Code = "not_found"
	CodeConflict             Code = "conflict"
	CodeValidation           Code = "validation_error"
	CodeUnauthorized         Code = "unauthorized"
	CodeForbidden            Code = "forbidden"
	CodeInternal             Code = "internal_error"
	CodeBadRequest           Code = "bad_request"
	CodeRateLimited          Code = "rate_limited"
	CodeNotImplemented       Code = "not_implemented"
	CodeServiceUnavailable   Code = "service_unavailable"
	CodeMethodNotAllowed     Code = "method_not_allowed"
	CodeUnsupportedMediaType Code = "unsupported_media_type"
)

type AppError struct {
	Code      Code   `json:"code"`
	ErrorCode int    `json:"error_code"`
	Message   string `json:"message"`
	Details   any    `json:"details,omitempty"`
	Status    int    `json:"-"`
	Err       error  `json:"-"`
	Stack     string `json:"-"`
}

func (e *AppError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("[%d] %s: %s: %v", e.ErrorCode, e.Code, e.Message, e.Err)
	}
	return fmt.Sprintf("[%d] %s: %s", e.ErrorCode, e.Code, e.Message)
}

func (e *AppError) Unwrap() error {
	return e.Err
}

// WithDetails returns a copy of the error with Details set.
func (e *AppError) WithDetails(details any) *AppError {
	cp := *e
	cp.Details = details
	return &cp
}

// WithReason attaches a machine-readable refusal reason in Details["reason"]
// alongside any existing Details map fields.
func (e *AppError) WithReason(reason string) *AppError {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return e
	}
	cp := *e
	merged := map[string]any{}
	if m, ok := e.Details.(map[string]any); ok {
		for k, v := range m {
			merged[k] = v
		}
	}
	merged["reason"] = reason
	cp.Details = merged
	return &cp
}

var (
	quotedSegmentRe = regexp.MustCompile(`"[^"]*"|'[^']*'`)
	numberTokenRe   = regexp.MustCompile(`\b\d+(?:\.\d+)?\b`)
)

// CanonicalReason returns a stable machine-readable refusal code for client
// errors: explicit Details["reason"] first, then specific ErrorCode mappings,
// then a normalized snake_case code derived from the message template.
func CanonicalReason(err error) string {
	var appErr *AppError
	if !errors.As(err, &appErr) {
		return ""
	}
	if m, ok := appErr.Details.(map[string]any); ok {
		if r, ok := m["reason"].(string); ok && strings.TrimSpace(r) != "" {
			return strings.TrimSpace(r)
		}
	}
	if code := reasonFromErrorCode(appErr.ErrorCode); code != "" {
		return code
	}
	if appErr.Status >= http.StatusInternalServerError {
		return ""
	}
	return normalizeRefusalReason(appErr.Message, string(appErr.Code))
}

func reasonFromErrorCode(code int) string {
	switch code {
	case ErrCodeInvalidCredentials:
		return "invalid_credentials"
	case ErrCodeTokenExpired:
		return "token_expired"
	case ErrCodeTokenInvalid:
		return "token_invalid"
	case ErrCodeTokenMissing:
		return "token_missing"
	case ErrCodeWorkspaceNotFound:
		return "workspace_not_found"
	case ErrCodeWorkspaceInactive:
		return "workspace_inactive"
	case ErrCodeInsufficientRole:
		return "insufficient_role"
	case ErrCodePlatformAdminWrongSurface:
		return "platform_admin_surface_forbidden"
	case ErrCodePluginNotEnabled:
		return "plugin_not_enabled"
	case ErrCodeSubscriptionInactive:
		return "subscription_inactive"
	case ErrCodeSignInMethodNotAllowed:
		return "sign_in_method_not_allowed"
	case ErrCodeSignInTooOld:
		return "sign_in_too_old"
	case ErrCodeAlreadyExists:
		return "already_exists"
	case ErrCodeUnsupportedEntity:
		return "unsupported_entity"
	case ErrCodeInsufficientStock:
		return "insufficient_stock"
	case ErrCodeSessionClosed:
		return "session_closed"
	case ErrCodeVoidNotAllowed:
		return "void_not_allowed"
	case ErrCodeInsufficientBalance:
		return "insufficient_balance"
	default:
		return ""
	}
}

func normalizeRefusalReason(msg, fallback string) string {
	cleaned := quotedSegmentRe.ReplaceAllString(strings.ToLower(strings.TrimSpace(msg)), " ")
	cleaned = numberTokenRe.ReplaceAllString(cleaned, " ")
	if head, _, hasColon := strings.Cut(cleaned, ":"); hasColon && len(strings.Fields(head)) >= 2 {
		cleaned = head
	}
	var b strings.Builder
	prevUnderscore := true
	for _, r := range cleaned {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			prevUnderscore = false
		case unicode.IsSpace(r) || r == '_' || r == '-' || r == '/' || r == '.':
			if !prevUnderscore {
				b.WriteByte('_')
				prevUnderscore = true
			}
		}
		if b.Len() >= 64 {
			break
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return fallback
	}
	return out
}

// WithErrorCode returns a copy with a specific numeric error code override.
func (e *AppError) WithErrorCode(code int) *AppError {
	cp := *e
	cp.ErrorCode = code
	return &cp
}

// WithStack adds a stack trace to the error.
func (e *AppError) WithStack(stack string) *AppError {
	cp := *e
	cp.Stack = stack
	return &cp
}

// DomainError represents a business logic or domain-specific failure.
type DomainError struct {
	*AppError
}

func (e *DomainError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.AppError
}

// Domain creates a new DomainError for business logic failures.
func Domain(code Code, message string, httpStatus int) *DomainError {
	return &DomainError{
		AppError: &AppError{
			Code:      code,
			ErrorCode: ErrCodeBusinessRule,
			Message:   message,
			Status:    httpStatus,
		},
	}
}

// --- Constructors ---

func appendSanitizedErrDetail(msg string, err error) string {
	if err == nil {
		return msg
	}
	s := strings.TrimSpace(err.Error())
	if s == "" {
		return msg
	}
	s = strings.TrimPrefix(s, "ERROR: ")
	s = strings.TrimSpace(s)
	if len(s) > maxInternalErrDetailLen {
		s = s[:maxInternalErrDetailLen] + "…"
	}
	return msg + ": " + s
}

// NormalizeDBError inspects err for well-known database error types (pgx
// ErrNoRows, pgconn SQLSTATE codes) and returns an appropriate AppError.
// Returns nil when the error is not a recognized DB error, letting callers
// fall back to their own handling.
func NormalizeDBError(err error) *AppError {
	if err == nil {
		return nil
	}

	if errors.Is(err, pgx.ErrNoRows) {
		return &AppError{
			Code:      CodeNotFound,
			ErrorCode: ErrCodeNotFound,
			Message:   "record not found",
			Status:    http.StatusNotFound,
			Err:       err,
		}
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return mapPgError(pgErr)
	}

	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return &AppError{
			Code:      CodeServiceUnavailable,
			ErrorCode: ErrCodeDBConnection,
			Message:   "database unavailable",
			Status:    http.StatusServiceUnavailable,
			Err:       err,
		}
	}

	return nil
}

func mapPgError(pgErr *pgconn.PgError) *AppError {
	switch pgErr.Code {
	// Class 23 — Integrity Constraint Violation
	case "23505": // unique_violation
		msg, field := uniqueViolation(pgErr)
		appErr := &AppError{
			Code:      CodeConflict,
			ErrorCode: ErrCodeAlreadyExists,
			Message:   msg,
			Status:    http.StatusConflict,
			Err:       pgErr,
		}
		if field != "" {
			// The form puts the message under this field.
			appErr.Details = map[string]any{"field": field}
		}
		return appErr
	case "23503": // foreign_key_violation
		// 409 either way: a delete blocked by rows that reference the record,
		// or a write pointing at a record that does not exist. The driver's
		// Detail (key values, table names) stays in the server log.
		msg := "this record is still in use by other records and cannot be deleted"
		if strings.Contains(pgErr.Detail, "is not present in table") {
			msg = "a referenced record does not exist"
		}
		return &AppError{
			Code:      CodeConflict,
			ErrorCode: ErrCodeConflict,
			Message:   msg,
			Status:    http.StatusConflict,
			Err:       pgErr,
		}
	case "23502": // not_null_violation
		col := pgErr.ColumnName
		if col == "" {
			col = "unknown"
		}
		return &AppError{
			Code:      CodeValidation,
			ErrorCode: ErrCodeRequiredField,
			Message:   col + " is required",
			Status:    http.StatusUnprocessableEntity,
			Err:       pgErr,
		}
	case "23P01": // exclusion_violation
		msg := constraintMessages[pgErr.ConstraintName]
		if msg == "" {
			msg = "conflicts with an existing record"
		}
		return &AppError{
			Code:      CodeConflict,
			ErrorCode: ErrCodeConflict,
			Message:   msg,
			Status:    http.StatusConflict,
			Err:       pgErr,
		}
	case "23514": // check_violation
		// A trigger raising check_violation without a constraint name writes
		// its message for the user; a CHECK constraint is named by its schema.
		msg := "constraint violation: " + constraintDetail(pgErr, "")
		if pgErr.ConstraintName == "" && pgErr.Detail == "" && pgErr.Message != "" {
			msg = pgErr.Message
		}
		return &AppError{
			Code:      CodeValidation,
			ErrorCode: ErrCodeInvalidInput,
			Message:   msg,
			Status:    http.StatusUnprocessableEntity,
			Err:       pgErr,
		}

	// Class 22 — Data Exception
	case "22P02": // invalid_text_representation (e.g. bad UUID)
		return &AppError{
			Code:      CodeBadRequest,
			ErrorCode: ErrCodeInvalidFormat,
			Message:   "invalid input format",
			Status:    http.StatusBadRequest,
			Err:       pgErr,
		}
	case "22007", "22008": // invalid_datetime_format, datetime_field_overflow (e.g. "2025-02-30")
		return &AppError{
			Code:      CodeBadRequest,
			ErrorCode: ErrCodeInvalidFormat,
			Message:   "invalid date or time value",
			Status:    http.StatusBadRequest,
			Err:       pgErr,
		}
	case "22001": // string_data_right_truncation
		return &AppError{
			Code:      CodeValidation,
			ErrorCode: ErrCodeOutOfRange,
			Message:   "value too long for column",
			Status:    http.StatusUnprocessableEntity,
			Err:       pgErr,
		}
	case "22003": // numeric_value_out_of_range
		return &AppError{
			Code:      CodeValidation,
			ErrorCode: ErrCodeOutOfRange,
			Message:   "numeric value out of range",
			Status:    http.StatusUnprocessableEntity,
			Err:       pgErr,
		}

	// Class 42 — Syntax Error / Access Rule Violation (often schema drift)
	case "42703": // undefined_column
		col := strings.TrimSpace(pgErr.ColumnName)
		hint := "undefined column"
		if col != "" {
			hint = fmt.Sprintf("undefined column %q", col)
		}
		return &AppError{
			Code:      CodeInternal,
			ErrorCode: ErrCodeDBConstraint,
			Message:   hint + " — apply the latest database migrations",
			Status:    http.StatusInternalServerError,
			Details:   map[string]any{"sqlstate": pgErr.Code, "column": col},
			Err:       pgErr,
		}

	default:
		return &AppError{
			Code:      CodeInternal,
			ErrorCode: ErrCodeDBConstraint,
			Message:   "database error",
			Status:    http.StatusInternalServerError,
			Details:   map[string]any{"sqlstate": pgErr.Code},
			Err:       pgErr,
		}
	}
}

// constraintMessages maps known PostgreSQL unique/FK constraint and index names to
// human-readable messages so internal DB schema names are never exposed to clients.
var constraintMessages = map[string]string{
	// Tenants
	"idx_tenants_host_unique": "a tenant with this host already exists",

	// Users. users_email_key spans every tenant (sign-in finds an account by
	// email alone), so its message must not say the address is registered.
	"users_email_key":                     "this email address is not available",
	"idx_users_email_unique":              "a user with this email already exists",
	"idx_users_tenant_email_unique":       "a user with this email already exists in this tenant",
	"idx_users_employee_id_active_unique": "this employee is already linked to a user",
	"idx_users_customer_id_active_unique": "this customer is already linked to a user",

	// Employees & roles
	"idx_employees_user_id_unique":          "this user is already linked to an employee",
	"idx_employees_company_number_unique":   "an employee with this employee code already exists",
	"idx_employees_badge_id_company_active": "an employee with this badge ID already exists",
	"idx_employees_company_email_unique":    "an employee with this work email already exists",
	"idx_departments_company_code_unique":   "a department with this code already exists",
	"idx_leave_types_company_name_unique":   "a leave type with this name already exists",
	"idx_company_holidays_company_date":     "a holiday already falls on this date",
	"attendance_employee_id_work_date_key":  "this employee already has attendance for this day; edit that record instead",
	"idx_leave_balances_employee_type_year": "the employee already has a balance for this leave type and year",
	"uq_training_courses_company_code":      "a training course with this code already exists",
	"uq_training_enrollments_open":          "the employee is already enrolled in this course",
	"uq_benefit_plans_company_code":         "a benefit plan with this code already exists",
	"uq_benefit_enrollments_active":         "the employee is already enrolled in this benefit plan",
	"uq_job_applications_posting_employee":  "this employee was already hired for this posting",
	"idx_user_roles_active_role_unique":     "this person already has this role in this company",

	// Customers
	"idx_customers_user_id_active_unique":       "this user is already linked to a customer",
	"idx_customers_company_phone_unique":        "a customer with this phone number already exists",
	"idx_customer_groups_company_name_unique":   "a customer group with this name already exists",
	"idx_customer_segments_company_code_unique": "a customer segment with this code already exists",

	// Products & variants
	"idx_products_sku_unique":             "a product with this SKU already exists",
	"idx_products_barcode_unique":         "a product with this barcode already exists",
	"idx_product_variants_sku_unique":     "a product variant with this SKU already exists",
	"idx_product_variants_barcode_unique": "a product variant with this barcode already exists",
	"product_barcodes_pkey":               "this barcode is already used by another product or variant",
	"idx_categories_company_name_unique":  "a category with this name already exists under the same parent",

	// Inventory
	"idx_serial_numbers_serial_unique":   "this serial number already exists",
	"idx_warehouses_company_code_unique": "a warehouse with this code already exists",
	"idx_vendors_company_code_unique":    "a supplier with this code already exists",
	"idx_vendors_company_name_unique":    "a supplier with this name already exists",

	// Point of sale
	"ux_registers_company_register_number": "a register with this number already exists",

	// Promotions
	"idx_coupons_code_unique": "a coupon with this code already exists",

	// Loyalty: one active program earns and redeems points for a company.
	"loyalty_programs_one_active_company_uidx":           "this company already has an active loyalty program; deactivate it before activating another",
	"uq_loyalty_accounts_tenant_company_customer_active": "this customer already has a loyalty account",
	"members_member_number_scope_uidx":                   "a member with this member number already exists",
	"idx_membership_tiers_company_code_unique":           "a membership tier with this code already exists",

	// B2B
	"idx_b2b_tiers_company_code_unique":       "a B2B tier with this code already exists",
	"idx_b2b_contracts_company_number_unique": "a B2B contract with this number already exists",
	"b2b_tiers_currency_iso4217_check":        "currency must be a three-letter ISO code such as EGP or USD",
	"b2b_contracts_currency_iso4217_check":    "currency must be a three-letter ISO code such as EGP or USD",

	// Events
	"idx_issued_tickets_event_code_unique": "a ticket with this code was already issued for this event",
	"idx_events_company_code_unique":       "an event with this code already exists",
	"idx_event_sessions_event_code_unique": "this event already has a session with this code",

	// Support and subscriptions
	"idx_tickets_company_number_unique":                "a ticket with this number already exists",
	"idx_support_cases_company_number_unique":          "a support case with this number already exists",
	"idx_support_articles_company_slug_unique":         "an article with this slug already exists",
	"idx_customer_subscriptions_company_number_unique": "a subscription with this number already exists",

	// Scheduling
	"shifts_employee_no_overlap": "this employee already has a shift that overlaps this time",

	// HR time
	"leave_requests_employee_no_overlap": "the employee already has pending or approved leave overlapping these dates",
	"timesheets_employee_no_overlap":     "the employee already has a timesheet covering part of this period",

	// Payroll
	"employee_salary_components_no_overlap":     "this employee already has this salary component on some of these days; edit that assignment, or give this one other dates",
	"salary_components_dates_check":             "the last day must not be before the first day",
	"employee_salary_components_dates_check":    "the last day must not be before the first day",
	"payroll_pay_items_source_uidx":             "a pay item for this source already exists",
	"payroll_runs_no_overlap":                   "a payroll run already covers part of this period",
	"idx_payroll_tax_brackets_company_up_to":    "another active tax band already ends at this amount; bands may not overlap",
	"idx_payroll_tax_brackets_company_open_top": "only one active tax band may have no upper limit (the top band)",
	"uq_payroll_runs_run_number":                "a payroll run with this run number already exists",

	// Tips
	"idx_tip_entries_sale": "this sale already has a tip entry",

	// Finance and tax
	"ux_chart_of_accounts_company_code": "an account with this code already exists",
	"idx_exchange_rates_pair_date":      "a rate for this currency pair and date already exists; edit that rate instead",
	"ux_currencies_company_code":        "a currency with this code already exists",
	"uq_tax_zones_default_per_company":  "the company already has a default tax zone",
	"ux_tax_zones_company_name":         "a tax zone with this name already exists",
	"ux_tax_rules_zone_name":            "this tax zone already has a rate with this name",
	"ux_cost_centers_company_code":      "a cost center with this code already exists",
	"cost_centers_not_own_parent_chk":   "a cost center cannot be its own parent",
	"ux_fixed_assets_company_code":      "a fixed asset with this code already exists",
	"budgets_fiscal_year_check":         "fiscal year must be a four-digit year, such as 2026",
	"budget_lines_amount_check":         "a budget line amount cannot be negative",
	"leave_types_accrual_method_check":  "accrual method must be none (allowance up front) or monthly",

	// Period and order checks
	"leave_requests_period_check":         "end_date must be on or after start_date",
	"chk_tax_reports_period":              "period_end must be on or after period_start",
	"timesheets_period_check":             "period_end must be on or after period_start",
	"budget_lines_period_check":           "period_end must be on or after period_start",
	"schedules_period_check":              "end_date must be on or after start_date",
	"shifts_time_order_check":             "shift_end must be after shift_start",
	"job_postings_date_range_check":       "closing_date must be on or after posted_date",
	"job_postings_salary_range_check":     "salary_min cannot exceed salary_max",
	"training_enrollments_due_date_check": "due_date cannot be before enrolled_at",
	"timesheet_entries_clock_order_check": "clock_out must be after clock_in, within 24 hours",
	"attendance_clock_order_check":        "clock_out must be after clock_in, within 24 hours",
}

// constraintDetail describes a violated check constraint: its mapped message,
// else the constraint's name in words after prefix.
func constraintDetail(pgErr *pgconn.PgError, prefix string) string {
	if pgErr.ConstraintName != "" {
		if msg, ok := constraintMessages[pgErr.ConstraintName]; ok {
			return msg
		}
		// Strip common index prefixes to avoid leaking raw schema names.
		name := pgErr.ConstraintName
		name = strings.TrimPrefix(name, "idx_")
		name = strings.TrimSuffix(name, "_unique")
		name = strings.ReplaceAll(name, "_", " ")
		return prefix + name
	}
	if pgErr.Detail != "" {
		d := pgErr.Detail
		if len(d) > 120 {
			d = d[:120]
		}
		return strings.ToLower(d)
	}
	return pgErr.Message
}

// ClientMessage returns a safe message for API responses. For AppError it returns
// the public Message; for other errors it returns a generic message to avoid leaking internals.

// ToHTTPError normalizes domain/service errors at the HTTP boundary.
// [AppError] values pass through; other errors are normalized via [Wrap]
// which detects common DB errors (unique violations, FK errors, etc.) and maps them
// to appropriate 4xx statuses instead of unconditionally returning 500.

// InsufficientStock returns a 422 business-logic error indicating that a
// product's available stock is lower than what was requested.
func InsufficientStock(msg string) *AppError {
	return &AppError{
		Code:      CodeValidation,
		ErrorCode: ErrCodeInsufficientStock,
		Message:   msg,
		Status:    http.StatusUnprocessableEntity,
	}
}

// InsufficientBalance returns a 422 business-logic error indicating that a
// customer's account balance is lower than the amount to be debited.
func InsufficientBalance(msg string) *AppError {
	return &AppError{
		Code:      CodeValidation,
		ErrorCode: ErrCodeInsufficientBalance,
		Message:   msg,
		Status:    http.StatusUnprocessableEntity,
	}
}
