package erp

import (
	"context"
	"time"

	"github.com/LinearBits/linear-bits/shared/erpcontract"
	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	"github.com/LinearBits/linear-erp/internal/platform/tenant/erpsecurity"
)

// CheckSignIn refuses, with a ClientError, a member whose LinearBits sign-in
// (erpcontract.WithSignIn) the workspace does not accept. An ERP request is
// checked by its middleware; this is for the host's own routes that read or
// change a workspace for a member.
func (r *Runtime) CheckSignIn(ctx context.Context, tenantID, erpUserID string) error {
	if r == nil || r.app == nil || r.app.ModuleServices() == nil {
		return errRuntimeNotInitialized
	}
	in := erpcontract.SignInFrom(ctx)
	_, err := r.app.ModuleServices().Deps.TenantSecurity.CheckSignIn(ctx, tenantID,
		erpsecurity.SignIn{UserID: erpUserID, Method: in.Method, At: in.At}, time.Now())
	return bridgeClientError(err)
}

// withHostSignIn adds how and when the person signed in to the host to the
// claims of one request. The cached claims leave it out: two sessions of one
// person share those.
func withHostSignIn(identity *PadIdentity) func(*claims.Claims, error) (*claims.Claims, error) {
	return func(cl *claims.Claims, err error) (*claims.Claims, error) {
		if err != nil || cl == nil {
			return nil, err
		}
		cl.SignInMethod, cl.SignedInAt = identity.SignInMethod, identity.SignedInAt
		return cl, nil
	}
}
