//go:build integration

package http_test

import (
	"net/http"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// flowEntityHandler serves the generic entity API for an admin of the given
// company, as the flow integration tests drive it.
func flowEntityHandler(tenantID, companyID string, repo repository.EntityRepository) http.Handler {
	h := adaptershttp.NewEntityHandler(crud.NewCRUDPort(repo), testutil.NoOpTxManager{}, nil, testutil.BusOutbox{}, testPlatformAuthPort{}).Routes()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope := tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-flow-user", Role: "admin"}
		ctx := tenant.WithScope(r.Context(), scope)
		ctx = platformhttp.WithClaimsForTest(
			ctx,
			&platformauth.Claims{UserID: scope.UserID, TenantID: scope.TenantID, Role: scope.Role},
		)
		h.ServeHTTP(w, r.WithContext(ctx))
	})
}
