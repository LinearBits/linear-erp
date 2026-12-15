package session

import (
	"testing"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
)

func TestCustomerIdentityIncludedInSessionClaims(t *testing.T) {
	svc := &Service{}
	claims := svc.buildEnrichedClaims(
		&authtypes.User{ID: "user-1", CustomerID: " customer-1 "},
		&Identity{Role: "customer", TenantID: "tenant-1", CompanyID: "company-1"},
	)
	if claims.CustomerID != "customer-1" || claims.Role != "customer" {
		t.Fatalf("customer identity missing from session claims: %+v", claims)
	}
}
