package tenant

import (
	"context"
	"testing"
)

func TestAuditScopeSanitizesIdentifiers(t *testing.T) {
	if got := SanitizeID("  AbC-123 \t"); got != "AbC-123" {
		t.Fatalf("SanitizeID = %q", got)
	}
	scope := FromContext(WithScope(context.Background(), Scope{TenantID: " T1 ", CompanyID: " C1 ", UserID: " U1 "}))
	if scope.TenantID != "T1" || scope.CompanyID != "C1" || scope.UserID != "U1" {
		t.Fatalf("scope = %+v", scope)
	}
}

func TestAuditScopeRejectsMissingRequiredIdentity(t *testing.T) {
	for _, scope := range []Scope{
		{TenantID: "T1", UserID: " \t "},
		{TenantID: " null ", UserID: "U1"},
		{TenantID: " undefined ", UserID: "U1"},
	} {
		if err := scope.Validate(); err == nil {
			t.Fatalf("accepted scope %+v", scope)
		}
	}
}
