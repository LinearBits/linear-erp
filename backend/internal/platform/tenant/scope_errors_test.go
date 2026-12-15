package tenant

import (
	"context"
	"net/http"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestScopeErrorCodes(t *testing.T) {
	scoped := WithScope(context.Background(), Scope{TenantID: "t1", CompanyID: "co-token", UserID: "u1"})
	unscoped := WithCompanyAccessChecker(
		WithScope(context.Background(), Scope{TenantID: "t1", UserID: "u1", Role: "manager"}),
		func(context.Context, string) (bool, error) { return false, nil },
	)
	_, bodyCompanyDrift := ResolveScope(scoped, "", "co-other")
	_, bodyTenantDrift := ResolveScope(scoped, "t2", "")
	_, bodyCompanyDenied := ResolveScope(unscoped, "", "co-other")

	cases := []struct {
		name string
		err  error
		code apperr.Code
	}{
		{"company scope mismatch helper", CompanyScopeMismatchError(""), apperr.CodeCompanyScopeMismatch},
		{"company_id scope mismatch", ScopeMismatchError("company_id"), apperr.CodeCompanyScopeMismatch},
		{"body company differs from token company", bodyCompanyDrift, apperr.CodeCompanyScopeMismatch},
		{"tenant_id scope mismatch stays forbidden", ScopeMismatchError("tenant_id"), apperr.CodeForbidden},
		{"body tenant drift stays forbidden", bodyTenantDrift, apperr.CodeForbidden},
		{"per-resource company access denied", CompanyAccessDeniedError(), apperr.CodeForbidden},
		{"body-named company without access", bodyCompanyDenied, apperr.CodeForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.err == nil {
				t.Fatal("expected an error")
			}
			if got := apperr.ToCode(tc.err); got != tc.code {
				t.Fatalf("code = %q, want %q", got, tc.code)
			}
			if got := apperr.HTTPStatus(tc.err); got != http.StatusForbidden {
				t.Fatalf("status = %d, want 403", got)
			}
			if !apperr.IsForbidden(tc.err) || !apperr.IsClientStatus(tc.err) {
				t.Fatal("scope errors must stay forbidden client errors")
			}
		})
	}
}
