package session

import (
	"context"
	"testing"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
)

// The token's employee is the person's record in the token's company, not the
// account's first link: own-records filters (payslips, till sessions) match it.
func TestAlignCompanyEmployee(t *testing.T) {
	svc := serviceWithEmployees(
		map[string]any{"id": "emp-a", "tenant_id": "t-1", "company_id": "co-a", "user_id": "u-1"},
		map[string]any{"id": "emp-b", "tenant_id": "t-1", "company_id": "co-b", "user_id": "u-1"},
		map[string]any{"id": "emp-linked", "tenant_id": "t-1", "company_id": "co-d"},
	)
	user := &authtypes.User{ID: "u-1", EmployeeID: "emp-a"}
	cases := []struct {
		company, claim, want string
	}{
		{"co-a", "emp-a", "emp-a"},
		{"co-b", "emp-a", "emp-b"},
		{"co-c", "emp-a", ""},
		{"co-d", "emp-linked", "emp-linked"},
	}
	for _, c := range cases {
		id := &Identity{TenantID: "t-1", CompanyID: c.company, Role: "cashier", EmployeeID: c.claim}
		svc.alignCompanyEmployee(context.Background(), user, id)
		if id.EmployeeID != c.want {
			t.Errorf("company %s: employee %q, want %q", c.company, id.EmployeeID, c.want)
		}
	}
}
