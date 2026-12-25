package erp

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-bits/shared/erpcontract"

	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant/erpsecurity"
)

// outsideNetworks is the start of what a member reads when their workspace
// opens only from networks they are not on.
const outsideNetworks = "This workspace opens only from the networks its owner allows."

// CheckSignIn refuses, with a ClientError, a member whose LinearBits sign-in
// (erpcontract.WithSignIn) the workspace does not accept, or whose request
// (erpcontract.WithClientIP) comes from outside the networks the workspace
// opens from. An ERP request is checked by its middleware; this is for the
// host's own routes that read or change a workspace for a member. A call that
// names no address is refused wherever a network list applies.
func (r *Runtime) CheckSignIn(ctx context.Context, tenantID, erpUserID string) error {
	if err := r.checkSignInRules(ctx, tenantID, erpUserID); err != nil {
		return err
	}
	settings, err := r.app.ModuleServices().Deps.TenantSecurity.Get(ctx, tenantID)
	if err != nil {
		return err
	}
	clientIP := erpcontract.ClientIPFrom(ctx)
	if settings.AllowsClientIP(clientIP, "web") {
		return nil
	}
	logging.LogSecurityEvent(ctx, slog.LevelWarn, "tenant.ip_allowlist.denied", "ip_not_allowed",
		slog.String("surface", "host"),
		slog.String("tenant_id", tenantID),
		slog.String("client_ip", clientIP),
	)
	return &ClientError{Status: http.StatusForbidden, Message: outsideNetworks + " Connect from one of them and try again."}
}

func (r *Runtime) checkSignInRules(ctx context.Context, tenantID, erpUserID string) error {
	if r == nil || r.app == nil || r.app.ModuleServices() == nil {
		return errRuntimeNotInitialized
	}
	in := erpcontract.SignInFrom(ctx)
	_, err := r.app.ModuleServices().Deps.TenantSecurity.CheckSignIn(ctx, tenantID,
		erpsecurity.SignIn{UserID: erpUserID, Method: in.Method, At: in.At}, time.Now())
	return bridgeClientError(err)
}

// checkHostAccess is the sign-in check for a call that reads or changes
// records from outside an ERP request: site search, an assistant. Such a call
// does not say which network it comes from, so a workspace that opens only
// from its own networks refuses it.
func (r *Runtime) checkHostAccess(ctx context.Context, tenantID, erpUserID string) error {
	if err := r.checkSignInRules(ctx, tenantID, erpUserID); err != nil {
		return err
	}
	settings, err := r.app.ModuleServices().Deps.TenantSecurity.Get(ctx, tenantID)
	if err != nil {
		return err
	}
	if !settings.AllowsClientIP("", "web") || !settings.AllowsClientIP("", "api") {
		return &ClientError{Status: http.StatusForbidden, Message: outsideNetworks + " Open it in LinearBits ERP instead."}
	}
	return nil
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

// keepSignInTime records when the member last signed in to LinearBits, which is
// how they sign in to the ERP. Nothing is known of an impersonated session or
// one from before sign-ins were dated. A failure is logged only: it must not
// keep a member out.
func (r *Runtime) keepSignInTime(ctx context.Context, tenantID, userID string, at time.Time) {
	if at.IsZero() {
		return
	}
	err := r.inBypassTx(ctx, func(txCtx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(txCtx, `
			UPDATE workspace_members SET last_login_at = $3
			 WHERE tenant_id = $1::uuid AND id = $2 AND (last_login_at IS NULL OR last_login_at < $3)`, tenantID, userID, at)
		return err
	})
	if err != nil {
		logging.LogInfraWarning(ctx, "erp.keep_sign_in_time_failed", "erp.Runtime.keepSignInTime", "update_users", err)
	}
}
