package repository

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A company_id filter on User lists the users holding a role in the company
// (or a tenant-wide role), not every user of the tenant.
func TestCompileUserCompanyFilterIsMembership(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "company_admin", UserID: "u1"})
	filters := map[string]any{"company_id": "c1", "status": "active"}
	whereSQL, args, err := compileEntityFilterQuery(ctx, "User", filters, 1)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if !strings.Contains(whereSQL, "EXISTS (") || !strings.Contains(whereSQL, "FROM user_roles ur") {
		t.Fatalf("expected the membership predicate, got %s", whereSQL)
	}
	if strings.Contains(whereSQL, "company_id = $1") || strings.Contains(whereSQL, userMemberOfCompanyFilterKey) {
		t.Fatalf("company_id must not be compared on users: %s", whereSQL)
	}
	last := args[len(args)-1]
	if last != "c1" || !strings.Contains(whereSQL, "ur.company_id = $"+strconv.Itoa(len(args))) {
		t.Fatalf("company arg must bind the membership placeholder: %s %#v", whereSQL, args)
	}
	if _, still := filters["company_id"]; !still {
		t.Fatal("the caller's filter map must not be mutated")
	}
}

func TestCompileUserWithoutCompanyFilterListsTenant(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "company_admin", UserID: "u1"})
	whereSQL, _, err := compileEntityFilterQuery(ctx, "User", map[string]any{"id": "x"}, 1)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if strings.Contains(whereSQL, "user_roles") {
		t.Fatalf("no membership predicate without a company filter: %s", whereSQL)
	}
}
