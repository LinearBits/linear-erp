package tenant

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestRLSSessionConfig_tenantScoped(t *testing.T) {
	mode, tid := rlsModeFor(Scope{TenantID: "tenant-a", UserID: "u1"})
	if mode != rlsTenant || tid != "tenant-a" {
		t.Fatalf("got mode=%v tenant=%q", mode, tid)
	}
}

func TestRLSSessionConfig_platformBypass(t *testing.T) {
	mode, _ := rlsModeFor(Scope{UserID: "admin", Role: "platform_admin"})
	if mode != rlsBypass {
		t.Fatalf("got mode=%v", mode)
	}
}

// Repair 3: a non-impersonating platform_admin with a tenant selected in
// scope (e.g. via URLScopeMiddleware setting TenantID from /t/{tenantID}/...)
// must be scoped to that one tenant, not bypass RLS. IsSuperAdmin() only
// checks the role and used to let this fall through to the bypass branch
// regardless of TenantID, so a bug in any handler that forgot a tenant_id
// predicate became a cross-tenant read or write for this platform admin.
func TestRLSSessionConfig_platformAdminWithTenantDoesNotBypass(t *testing.T) {
	mode, tid := rlsModeFor(Scope{TenantID: "tenant-a", UserID: "admin", Role: "platform_admin"})
	if mode != rlsTenant || tid != "tenant-a" {
		t.Fatalf("got mode=%v tenant=%q, want tenant-scoped to tenant-a", mode, tid)
	}
}

// Impersonation with a tenant selected must also stay tenant-scoped, not
// bypass -- same requirement, exercised through the impersonation path.
func TestRLSSessionConfig_impersonationWithTenantDoesNotBypass(t *testing.T) {
	mode, tid := rlsModeFor(Scope{
		TenantID:       "tenant-a",
		UserID:         "admin",
		Role:           "platform_admin",
		ImpersonatorID: "impersonator-1",
	})
	if mode != rlsTenant || tid != "tenant-a" {
		t.Fatalf("got mode=%v tenant=%q, want tenant-scoped to tenant-a", mode, tid)
	}
}

// A platform admin with no target tenant at all is the only case that may
// bypass RLS.
func TestRLSSessionConfig_platformAdminNoTenantBypasses(t *testing.T) {
	mode, _ := rlsModeFor(Scope{UserID: "admin", Role: "platform_admin", TenantID: ""})
	if mode != rlsBypass {
		t.Fatalf("got mode=%v, want bypass", mode)
	}
}

func TestRLSSessionConfig_emptyScope(t *testing.T) {
	if mode, _ := rlsModeFor(Scope{}); mode != rlsNone {
		t.Fatalf("expected no rls access for empty scope, got mode=%v", mode)
	}
}

// Repair 1: cross-tenant background jobs (outbox poll, retention, archival,
// matview refresh, boot module discovery, logic-process recovery) must get a
// context that runs on the RLS bypass pool, not one with no tenant.Scope at all --
// the latter silently matches zero rows on FORCE ROW LEVEL SECURITY tables.
func TestBypassContext_bypassesRLS(t *testing.T) {
	ctx := BypassContext(context.Background())
	mode, _ := rlsModeFor(FromContext(ctx))
	if mode != rlsBypass {
		t.Fatalf("got mode=%v, want bypass", mode)
	}
}

// A raw background context (logging.RootContext-equivalent) with no scope at
// all must NOT bypass -- this is the exact failure BypassContext exists to
// avoid triggering by accident.
func TestBypassContext_bareContextDoesNotBypass(t *testing.T) {
	if mode, _ := rlsModeFor(FromContext(context.Background())); mode != rlsNone {
		t.Fatalf("expected no rls access for a bare background context, got mode=%v", mode)
	}
}

// Repair 35: detached work (e.g. the plugin-webhook dead-letter enqueue) must
// carry the same tenant.Scope the original request had, not run scope-less
// under FORCE ROW LEVEL SECURITY where that means "insert rejected", not
// "insert allowed everywhere".
func TestPropagateScope_copiesScopeOntoDetachedContext(t *testing.T) {
	src := WithScope(context.Background(), Scope{TenantID: "tenant-a", CompanyID: "company-1", UserID: "u1", Role: "tenant_admin"})
	dst := context.Background() // stands in for logging.DetachedOperationContext's output

	propagated := PropagateScope(dst, src)

	mode, tid := rlsModeFor(FromContext(propagated))
	if mode != rlsTenant || tid != "tenant-a" {
		t.Fatalf("got mode=%v tenant=%q, want tenant-scoped to tenant-a", mode, tid)
	}
	if got := FromContext(propagated).CompanyID; got != "company-1" {
		t.Fatalf("expected company-1 propagated, got %q", got)
	}
}

func TestPropagateScope_nilSrcReturnsDstUnchanged(t *testing.T) {
	dst := WithScope(context.Background(), Scope{TenantID: "tenant-b"})
	got := PropagateScope(dst, nil)
	if FromContext(got).TenantID != "tenant-b" {
		t.Fatalf("expected dst scope preserved when src is nil, got %+v", FromContext(got))
	}
}

func TestContextForOwnRoleRowsLookup_bypassesRLS(t *testing.T) {
	ctx := ContextForOwnRoleRowsLookup(
		context.Background(),
		Scope{UserID: "u1", EmployeeID: "e1", TenantID: "t1", Role: "tenant_admin"},
	)
	mode, _ := rlsModeFor(FromContext(ctx))
	if mode != rlsBypass {
		t.Fatalf("got mode=%v", mode)
	}
	scope := FromContext(ctx)
	if scope.UserID != "u1" || scope.EmployeeID != "e1" {
		t.Fatalf("scope=%+v", scope)
	}
}

type recordingConn struct{ sql []string }

func (c *recordingConn) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	c.sql = append(c.sql, sql)
	return pgconn.CommandTag{}, nil
}

// No session setting lifts tenant isolation any more: a cross-tenant scope
// that reaches a tenant-pool connection is refused before any SQL runs, rather
// than quietly reading zero rows.
func TestApplyRLSSessionConn_refusesCrossTenantScope(t *testing.T) {
	conn := &recordingConn{}
	err := ApplyRLSSessionConn(BypassContext(context.Background()), conn)
	if !errors.Is(err, ErrBypassRoleRequired) {
		t.Fatalf("got err=%v, want ErrBypassRoleRequired", err)
	}
	if len(conn.sql) != 0 {
		t.Fatalf("ran %q on a tenant connection for a cross-tenant scope", conn.sql)
	}
}

func TestApplyRLSSessionConn_setsOnlyTheTenant(t *testing.T) {
	conn := &recordingConn{}
	ctx := WithScope(context.Background(), Scope{TenantID: "tenant-a", UserID: "u1"})
	if err := ApplyRLSSessionConn(ctx, conn); err != nil {
		t.Fatal(err)
	}
	if len(conn.sql) != 1 || conn.sql[0] != tenantRLSSessionSQL {
		t.Fatalf("ran %q", conn.sql)
	}
}

func TestNeedsBypass(t *testing.T) {
	if !NeedsBypass(BypassContext(context.Background())) {
		t.Fatal("BypassContext must need the bypass pool")
	}
	if NeedsBypass(WithScope(context.Background(), Scope{TenantID: "tenant-a", Role: "platform_admin"})) {
		t.Fatal("a platform admin with a selected tenant must stay on the tenant pool")
	}
	if NeedsBypass(context.Background()) {
		t.Fatal("a bare context must not need the bypass pool")
	}
}

// Pinning, clearing or resetting a tenant also handles the host's Pad session
// marker, so an ERP request never matches the Pad-only policy
// pad_platform_session, even when its tenant is the system tenant.
func TestRLSStatementsClearThePadSessionMarker(t *testing.T) {
	for name, sql := range map[string]string{
		"tenant tx": tenantRLSSQL, "clear tx": clearRLSSQL, "bypass tx": bypassRLSSQL,
		"tenant session": tenantRLSSessionSQL, "clear session": clearRLSSessionSQL,
	} {
		if !strings.Contains(sql, "set_config('app.pad_session', ''") {
			t.Errorf("%s: %q leaves app.pad_session set", name, sql)
		}
	}
	if !strings.Contains(resetRLSSessionSQL, "RESET app.pad_session") {
		t.Errorf("reset %q does not restore app.pad_session", resetRLSSessionSQL)
	}
}
