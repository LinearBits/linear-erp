package seed

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// RequireRLSBypassRole fails unless q's session role bypasses row-level
// security. Seed and platform-operator rows span tenants on tables under FORCE
// ROW LEVEL SECURITY, and no session setting lifts tenant isolation, so they
// run as the schema owner (superuser or BYPASSRLS) or the RLS bypass role. A
// role subject to RLS would otherwise read and write nothing without an error.
func RequireRLSBypassRole(ctx context.Context, q rowQuerier) error {
	var role string
	var bypasses bool
	if err := q.QueryRow(ctx,
		`SELECT rolname::text, rolsuper OR rolbypassrls FROM pg_roles WHERE rolname = current_user`,
	).Scan(&role, &bypasses); err != nil {
		return fmt.Errorf("inspect database role: %w", err)
	}
	if !bypasses {
		return fmt.Errorf("database role %q is subject to row-level security; seed as a role that bypasses it: the schema owner (OWNER_DATABASE_URL, a superuser or BYPASSRLS) or the RLS bypass role (RLS_BYPASS_DATABASE_URL)", role)
	}
	return nil
}
