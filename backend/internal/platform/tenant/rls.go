package tenant

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

type rlsExecConn interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

// ErrBypassRoleRequired reports a scope that needs every tenant's rows on a
// connection whose role is subject to row-level security. No session setting
// lifts tenant isolation: cross-tenant work must run on the RLS bypass pool
// (RLS_BYPASS_DATABASE_URL), whose role has BYPASSRLS.
var ErrBypassRoleRequired = errors.New("tenant: cross-tenant scope on a connection subject to row-level security; use the RLS bypass pool")

// Every statement that pins or clears the tenant also clears app.pad_session,
// the marker the LinearBits host sets on its shared pool's connections for
// Pad's own queries: the policy pad_platform_session grants Pad's cross-tenant
// view only while that marker is on, so an ERP request never inherits it, even
// one whose tenant is the system tenant. The reset restores both defaults.
const (
	tenantRLSSQL        = `SELECT set_config('app.tenant_id', $1, true), set_config('app.pad_session', '', true)`
	clearRLSSQL         = `SELECT set_config('app.tenant_id', '', true), set_config('app.pad_session', '', true)`
	tenantRLSSessionSQL = `SELECT set_config('app.tenant_id', $1, false), set_config('app.pad_session', '', false)`
	clearRLSSessionSQL  = `SELECT set_config('app.tenant_id', '', false), set_config('app.pad_session', '', false)`
	// resetRLSSessionSQL has no parameters, so pgx sends it with the simple
	// protocol, which runs both statements.
	resetRLSSessionSQL = `RESET app.tenant_id; RESET app.pad_session`
	// bypassRLSSQL clears the tenant and reports, in the same round trip,
	// whether the session's role ignores row-level security.
	bypassRLSSQL = `SELECT set_config('app.tenant_id', '', true), set_config('app.pad_session', '', true), ` +
		`(SELECT rolsuper OR rolbypassrls FROM pg_roles WHERE rolname = current_user)`
)

// rlsMode is how a scope reaches tenant rows.
type rlsMode int

const (
	// rlsNone: no tenant and no cross-tenant role, so policies match no rows.
	rlsNone rlsMode = iota
	// rlsTenant: app.tenant_id confines the session to one tenant.
	rlsTenant
	// rlsBypass: the scope needs every tenant's rows, which only a role with
	// BYPASSRLS can read.
	rlsBypass
)

// rlsModeFor decides how scope reaches tenant rows, and for rlsTenant which tenant.
func rlsModeFor(scope Scope) (rlsMode, string) {
	tenantID := SanitizeID(strings.TrimSpace(scope.TenantID))
	// A selected tenant always confines the session to it, whatever the role:
	// an impersonating or tenant-selecting platform_admin must never see other
	// tenants' rows at the database. Only a platform admin with no target
	// tenant (IsPlatformSuperUser) crosses tenants.
	if tenantID != "" {
		return rlsTenant, tenantID
	}
	if scope.IsPlatformSuperUser() || scope.IsSuperAdmin() {
		return rlsBypass, ""
	}
	// A tenant-less setup_admin (pre-onboarding) reads its own user/role rows
	// and creates its tenant; the HTTP and scope layers do not treat it as a
	// platform operator.
	if scope.IsSetupAdmin() {
		return rlsBypass, ""
	}
	return rlsNone, ""
}

// NeedsBypass reports whether ctx's scope reads across tenants, so its database
// work must run on the RLS bypass pool rather than the tenant pool.
func NeedsBypass(ctx context.Context) bool {
	mode, _ := rlsModeFor(FromContext(ctx))
	return mode == rlsBypass
}

// QueueRLS queues the statement that pins batch to ctx's tenant. The setting is
// transaction-local, and a batch is one implicit transaction, so it covers the
// statements queued after it and ends with the batch: there is nothing to reset
// before the connection returns to the pool. A cross-tenant scope is refused.
func QueueRLS(ctx context.Context, batch *pgx.Batch) error {
	switch mode, tenantID := rlsModeFor(FromContext(ctx)); mode {
	case rlsTenant:
		batch.Queue(tenantRLSSQL, tenantID)
	case rlsBypass:
		logging.LogInfraFailure(ctx, "tenant.rls.session_apply_failed", "tenant.QueueRLS", "bypass_on_tenant_pool", ErrBypassRoleRequired)
		return ErrBypassRoleRequired
	default:
		batch.Queue(clearRLSSQL)
	}
	return nil
}

// ApplyRLSSessionConn sets session-level GUCs on a pooled tenant connection for
// autocommit queries outside an explicit transaction. Call ResetRLSSessionConn
// before release. A cross-tenant scope is refused: it belongs on the bypass pool.
func ApplyRLSSessionConn(ctx context.Context, conn rlsExecConn) error {
	mode, tenantID := rlsModeFor(FromContext(ctx))
	switch mode {
	case rlsTenant:
		if _, err := conn.Exec(ctx, tenantRLSSessionSQL, tenantID); err != nil {
			err = fmt.Errorf("set tenant_id rls session: %w", err)
			logging.LogInfraFailure(ctx, "tenant.rls.session_apply_failed", "tenant.ApplyRLSSessionConn", "set_tenant_id", err)
			return err
		}
		return nil
	case rlsBypass:
		logging.LogInfraFailure(ctx, "tenant.rls.session_apply_failed", "tenant.ApplyRLSSessionConn", "bypass_on_tenant_pool", ErrBypassRoleRequired)
		return ErrBypassRoleRequired
	default:
		if _, err := conn.Exec(ctx, clearRLSSessionSQL); err != nil {
			err = fmt.Errorf("clear rls session: %w", err)
			logging.LogInfraFailure(ctx, "tenant.rls.session_apply_failed", "tenant.ApplyRLSSessionConn", "clear_rls", err)
			return err
		}
		return nil
	}
}

// ResetRLSSessionConn clears RLS GUCs on a pooled connection before returning it.
func ResetRLSSessionConn(ctx context.Context, conn rlsExecConn) error {
	if _, err := conn.Exec(ctx, resetRLSSessionSQL); err != nil {
		err = fmt.Errorf("reset rls session: %w", err)
		logging.LogInfraFailure(ctx, "tenant.rls.session_reset_failed", "tenant.ResetRLSSessionConn", "reset", err)
		return err
	}
	return nil
}

// ContextForOwnRoleRowsLookup returns a context whose next DB operation runs on
// the RLS bypass pool so bootstrap can load every active user_roles row for the
// authenticated subject. Callers MUST still filter by auth_user_id in SQL — this
// only lifts the tenant_id predicate that would hide cross-tenant memberships.
func ContextForOwnRoleRowsLookup(ctx context.Context, scope Scope) context.Context {
	return WithScope(ctx, Scope{
		UserID:     scope.UserID,
		EmployeeID: scope.EmployeeID,
		Role:       "platform_admin",
		TenantID:   "",
	})
}

// BypassContext returns a context whose database work runs on the RLS bypass
// pool, for platform-level, cross-tenant work that must see every tenant's rows
// by design: the outbox poller, retention/archival sweeps, materialized-view
// refresh, boot-time module discovery, and logic-process recovery.
//
// Those jobs start from logging.RootContext, which carries no tenant.Scope;
// without this every tenant table, all under FORCE ROW LEVEL SECURITY, would
// silently match zero rows and the job would log a clean "empty backlog" run.
//
// Only the packages internal/quality/rls_bypass_test.go allowlists may call
// it. Every caller MUST still treat a query error on this context as a real
// failure and must not swallow it: bypass removes the tenant safety net
// entirely, so an unreported failure here can corrupt or lose data across
// every tenant, not just one.
func BypassContext(ctx context.Context) context.Context {
	return WithScope(ctx, Scope{Role: "platform_admin"})
}

// PropagateScope copies the RLS-relevant tenant.Scope from src onto dst, for
// detached/background work that must outlive the original request context
// (e.g. logging.DetachedOperationContext, which preserves audit/log fields
// but not tenant.Scope).
//
// Repair 35: work queued from a request but executed later/elsewhere (e.g.
// the plugin-webhook dead-letter enqueue on saturation or retry exhaustion)
// used to run under a context with no tenant.Scope at all. Under FORCE ROW
// LEVEL SECURITY, that is not "see everything" -- it is "see and write
// nothing" (no tenant GUC, no bypass), so every such insert was silently
// rejected by PostgreSQL and the event was lost with no error surfaced past
// the enqueue-failed log line. Call this right after
// logging.DetachedOperationContext so the detached context carries the same
// tenant/company/role the original request had.
func PropagateScope(dst, src context.Context) context.Context {
	if src == nil {
		return dst
	}
	return WithScope(dst, FromContext(src))
}

// ApplyRLSSession sets the transaction-local tenant GUC consumed by the
// tenant_isolation policies. Call at the start of every database transaction.
// A cross-tenant scope only clears the tenant, and fails with
// ErrBypassRoleRequired unless the transaction's role bypasses row-level
// security: work that reached the tenant pool by mistake fails loudly instead of
// reading zero rows.
func ApplyRLSSession(ctx context.Context, tx pgx.Tx) error {
	if tx == nil {
		return nil
	}
	mode, tenantID := rlsModeFor(FromContext(ctx))
	switch mode {
	case rlsTenant:
		if _, err := tx.Exec(ctx, tenantRLSSQL, tenantID); err != nil {
			return fmt.Errorf("set tenant_id rls: %w", err)
		}
		return nil
	case rlsBypass:
		var cleared, clearedPad string
		var bypasses bool
		if err := tx.QueryRow(ctx, bypassRLSSQL).Scan(&cleared, &clearedPad, &bypasses); err != nil {
			return fmt.Errorf("check bypass role: %w", err)
		}
		if !bypasses {
			return ErrBypassRoleRequired
		}
		return nil
	default:
		if _, err := tx.Exec(ctx, clearRLSSQL); err != nil {
			return fmt.Errorf("clear rls: %w", err)
		}
		return nil
	}
}
