package tenant

import (
	"context"
	"testing"
)

func TestResolveScopeChecksBodyCompanyMembership(t *testing.T) {
	base := WithScope(context.Background(), Scope{TenantID: "t1", UserID: "u1", Role: "manager"})
	ctx := WithCompanyAccessChecker(base, func(_ context.Context, companyID string) (bool, error) {
		return companyID == "co-mine", nil
	})
	if got, err := ResolveScope(ctx, "", "co-mine"); err != nil || got.CompanyID != "co-mine" {
		t.Fatalf("own company: got %+v, %v", got, err)
	}
	if _, err := ResolveScope(ctx, "", "co-other"); err == nil {
		t.Fatal("expected a company the user has no access to to be refused")
	}
	// Without an installed checker (jobs, internal calls) behaviour is unchanged.
	if got, err := ResolveScope(base, "", "co-other"); err != nil || got.CompanyID != "co-other" {
		t.Fatalf("no checker: got %+v, %v", got, err)
	}
	// A company already in scope is never re-checked.
	scoped := WithCompanyAccessChecker(WithScope(context.Background(), Scope{TenantID: "t1", CompanyID: "co-x", UserID: "u1"}),
		func(context.Context, string) (bool, error) { return false, nil })
	if got, err := ResolveScope(scoped, "", "co-x"); err != nil || got.CompanyID != "co-x" {
		t.Fatalf("scoped company: got %+v, %v", got, err)
	}
}
