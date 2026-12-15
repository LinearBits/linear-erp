package http

import (
	"net/http/httptest"
	"testing"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A socket opened with a company-bound token stays in that company, whatever
// company the request names.
func TestResolveWSCompanyIDKeepsTheTokensCompany(t *testing.T) {
	r := httptest.NewRequest("GET", "/ws?company_id=company-b", nil)
	bound := &platformauth.Claims{CompanyID: "company-a"}
	if got := resolveWSCompanyID(tenant.Scope{CompanyID: "company-b"}, bound, r); got != "company-a" {
		t.Fatalf("company = %q, want the token's company-a", got)
	}
	if got := resolveWSCompanyID(tenant.Scope{}, &platformauth.Claims{}, r); got != "company-b" {
		t.Fatalf("unbound token: company = %q, want the requested company-b", got)
	}
}
