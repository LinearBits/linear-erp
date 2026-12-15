package http

import (
	"context"
	"net/http"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// allowed is a small helper so predicates read as an OR-chain of permission
// checks against the injected AuthorizationPort, mirroring the old
// platformauth.HasPermissionCtx boolean convenience without calling the
// authcore package directly.
func allowed(ctx context.Context, authz plugincaps.AuthorizationPort, resource, action string) bool {
	return authz.CheckPermission(ctx, resource, action) == nil
}

func allowIntegrationLLM(ctx context.Context, authz plugincaps.AuthorizationPort) bool {
	return allowed(ctx, authz, "integration", plugincaps.ActionCreate) ||
		allowed(ctx, authz, "report", plugincaps.ActionView)
}

func allowIntegrationGenerateImage(ctx context.Context, authz plugincaps.AuthorizationPort) bool {
	return allowed(ctx, authz, "integration", plugincaps.ActionCreate) ||
		allowed(ctx, authz, "product", plugincaps.ActionEdit)
}

// allowIntegrationMessaging admits integration:manage only (owners and
// admins), for SendEmail and SendSMS: the raw endpoints send any body to any
// address or number from the platform's own sender and SMS account, so a
// manager or supervisor (integration:create) could phish or run up SMS cost.
// No page calls them; sale receipts go through emailSaleReceipt and workflow
// messages through their own nodes.
func allowIntegrationMessaging(ctx context.Context, authz plugincaps.AuthorizationPort) bool {
	return allowed(ctx, authz, "integration", plugincaps.ActionManage)
}

// RequireIntegrationCapability returns middleware that allows the request only if pred(ctx) is true.
func RequireIntegrationCapability(pred func(context.Context) bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !pred(r.Context()) {
				platformhttp.RespondError(
					w,
					r,
					apperr.Forbidden("insufficient permissions for this integration endpoint"),
				)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
