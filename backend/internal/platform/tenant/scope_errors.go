package tenant

import (
	"fmt"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// MissingTenantScopeError returns the canonical error for tenant-scoped requests
// that are missing tenant context.
func MissingTenantScopeError(entity string) error {
	if strings.TrimSpace(entity) == "" {
		return apperr.BadRequest("tenant scope is required")
	}
	return apperr.BadRequest(fmt.Sprintf("tenant scope is required for %s", strings.TrimSpace(entity)))
}

// MissingCompanyScopeError returns the canonical error for company-scoped requests
// that are missing company context.
func MissingCompanyScopeError(entity string) error {
	if strings.TrimSpace(entity) == "" {
		return apperr.BadRequest("company scope is required")
	}
	return apperr.BadRequest(fmt.Sprintf("company scope is required for %s", strings.TrimSpace(entity)))
}

// ScopeMismatchError returns the canonical error when payload/query scope does not
// match authenticated request scope. A company_id mismatch means the client is
// acting in a different company than its token and is a CompanyScopeMismatchError.
func ScopeMismatchError(field string) error {
	name := strings.TrimSpace(field)
	if name == "" {
		name = "scope"
	}
	msg := fmt.Sprintf("%s mismatch with request scope", name)
	if name == "company_id" {
		return CompanyScopeMismatchError(msg)
	}
	return apperr.Forbidden(msg)
}

// CompanyAccessDeniedError is the per-resource company authz failure (403
// forbidden): the caller's workspace scope is fine but this resource or
// body-named company is not accessible. Clients must not re-scope on it.
func CompanyAccessDeniedError() error {
	return apperr.Forbidden("company access denied")
}

// CompanyScopeMismatchError is the workspace-scope failure (403
// company_scope_mismatch): the company the request asked to act in (header, URL
// scope, or body company_id vs token company) is not the caller's valid scope.
// Clients re-scope their workspace on it.
func CompanyScopeMismatchError(msg string) error {
	if strings.TrimSpace(msg) == "" {
		msg = "company scope mismatch"
	}
	return apperr.CompanyScopeMismatch(msg)
}
