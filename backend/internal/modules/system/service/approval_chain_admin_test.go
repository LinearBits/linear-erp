package service

import (
	"context"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A chain decides who approves a record, so only the company's administrators
// change one: the workflow permissions a manager holds are not enough.
func TestMayChangeApprovalChains_IsTheAdministrators(t *testing.T) {
	as := func(scope tenant.Scope) context.Context { return tenant.WithScope(context.Background(), scope) }
	allowed := map[string]tenant.Scope{
		"company administrator":              {UserID: "u1", Role: "company_admin"},
		"tenant administrator":               {UserID: "u1", Role: "tenant_admin"},
		"custom role based on company admin": {UserID: "u1", Role: "regional_lead", BaseRoleType: "company_admin"},
		"the server itself":                  {TenantID: "t1", CompanyID: "c1"},
	}
	for name, scope := range allowed {
		if err := mayChangeApprovalChains(as(scope)); err != nil {
			t.Errorf("%s was refused: %v", name, err)
		}
	}
	refused := map[string]tenant.Scope{
		"manager":                      {UserID: "u2", Role: "manager"},
		"supervisor":                   {UserID: "u2", Role: "supervisor"},
		"custom role based on manager": {UserID: "u2", Role: "floor_lead", BaseRoleType: "manager"},
		"viewer":                       {UserID: "u2", Role: "viewer"},
	}
	for name, scope := range refused {
		if err := mayChangeApprovalChains(as(scope)); !apperr.IsForbidden(err) {
			t.Errorf("%s: err = %v, want forbidden", name, err)
		}
	}
}
