package session

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
)

func TestApplyLoginCompanyFallback(t *testing.T) {
	t.Parallel()

	t.Run("preserves resolved company", func(t *testing.T) {
		t.Parallel()
		identity := &Identity{CompanyID: "company-from-role"}
		applyLoginCompanyFallback(identity, "company-default")
		if identity.CompanyID != "company-from-role" {
			t.Fatalf("got %q want company-from-role", identity.CompanyID)
		}
	})

	t.Run("uses default when role company empty", func(t *testing.T) {
		t.Parallel()
		identity := &Identity{}
		applyLoginCompanyFallback(identity, "company-default")
		if identity.CompanyID != "company-default" {
			t.Fatalf("got %q want company-default", identity.CompanyID)
		}
	})

	t.Run("ignores blank default", func(t *testing.T) {
		t.Parallel()
		identity := &Identity{}
		applyLoginCompanyFallback(identity, "   ")
		if identity.CompanyID != "" {
			t.Fatalf("got %q want empty", identity.CompanyID)
		}
	})
}

func TestApplySingleCompanyFallback(t *testing.T) {
	t.Parallel()

	t.Run("uses sole company", func(t *testing.T) {
		t.Parallel()
		identity := &Identity{
			Companies: []claims.CompanyClaim{{ID: "only-company"}},
		}
		applySingleCompanyFallback(identity)
		if identity.CompanyID != "only-company" {
			t.Fatalf("got %q want only-company", identity.CompanyID)
		}
	})

	t.Run("skips when multiple companies", func(t *testing.T) {
		t.Parallel()
		identity := &Identity{
			Companies: []claims.CompanyClaim{{ID: "c1"}, {ID: "c2"}},
		}
		applySingleCompanyFallback(identity)
		if identity.CompanyID != "" {
			t.Fatalf("got %q want empty", identity.CompanyID)
		}
	})
}

func TestTenantWorkspaceHostCandidates(t *testing.T) {
	candidates := tenantWorkspaceHostCandidates("acme", "https://app-dev.erpescape.com")
	expected := map[string]bool{
		"acme":                true,
		"acme.localhost":      true,
		"acme.erpescape.com":  true,
		"acme.linearbits.com": true, // legacy
	}
	for _, candidate := range candidates {
		delete(expected, candidate)
	}
	if len(expected) != 0 {
		t.Fatalf("missing expected host candidates: %v (got %v)", expected, candidates)
	}
}
