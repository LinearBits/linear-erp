package service

import (
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	authclaims "github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func TestIssueSessionToken_RejectsMissingCompany(t *testing.T) {
	svc := &service{deps: pluginkit.ServiceDeps{JWT: newStubJWTManager()}, sessionTTL: 30 * time.Minute}
	for _, role := range []string{types.RoleCashier, types.RoleSupervisor, types.RolePosAdmin} {
		for _, companyID := range []string{"", " \t "} {
			token, err := svc.signSessionToken(&authclaims.Claims{UserID: "cashier", TenantID: "tenant", CompanyID: companyID, Role: role})
			if token != "" || apperr.ToCode(err) != apperr.CodeUnauthorized {
				t.Fatalf("role %s company %q: token must be empty and issuance unauthorized, got %v", role, companyID, err)
			}
		}
	}
}
