package erp

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// operatorAccountSQL is true when the account aliased u is an ERP platform
// operator's. Members never act as one: the operator account is reached only
// through the LinearBits platform-owner path (resolvePlatformAdminClaims).
const operatorAccountSQL = `(u.is_platform_operator OR EXISTS (
	SELECT 1 FROM user_roles op
	 WHERE op.member_id = u.id
	   AND op.tenant_id IS NULL
	   AND op.role_type = 'platform_admin'
	   AND op.deleted_at IS NULL))`

type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// emailHasOperatorAccount reports whether email belongs to a legacy standalone
// ERP platform operator's account (is_platform_operator = false). Unified Pad
// platform owners carry is_platform_operator = true and may also open member
// workspaces with their own email.
func emailHasOperatorAccount(ctx context.Context, q rowQuerier, email string) (bool, error) {
	var taken bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS (
		  SELECT 1 FROM workspace_members u
		   WHERE lower(u.email) = $1
		     AND u.deleted_at IS NULL
		     AND NOT u.is_platform_operator
		     AND EXISTS (
		       SELECT 1 FROM user_roles op
		        WHERE op.member_id = u.id
		          AND op.tenant_id IS NULL
		          AND op.role_type = 'platform_admin'
		          AND op.deleted_at IS NULL
		     )
		)`, email).Scan(&taken)
	if err != nil {
		return false, fmt.Errorf("erp check operator account: %w", err)
	}
	return taken, nil
}

func operatorEmailConflict() *ClientError {
	return &ClientError{Status: http.StatusConflict, Message: "This email belongs to an ERP platform administrator account."}
}

// inBypassTx runs fn in one transaction that reads and writes across
// workspaces, as account bookkeeping outside any workspace must.
func (r *Runtime) inBypassTx(ctx context.Context, fn func(ctx context.Context, tx pgx.Tx) error) error {
	return r.inBypassTxWithOptions(ctx, pgx.TxOptions{}, fn)
}

// The transaction begins on the RLS bypass pool: the scope needs every
// tenant's rows, and the RLS pool's BeginTx checks that its role bypasses
// row-level security. It keeps READ COMMITTED unless asked otherwise, as when
// it ran on the host's pool.
func (r *Runtime) inBypassTxWithOptions(ctx context.Context, options pgx.TxOptions, fn func(ctx context.Context, tx pgx.Tx) error) error {
	bctx := tenant.BypassContext(ctx)
	if options.IsoLevel == "" {
		options.IsoLevel = pgx.ReadCommitted
	}
	tx, err := r.app.DBPool().BeginTx(bctx, options)
	if err != nil {
		return fmt.Errorf("erp begin: %w", err)
	}
	defer func() { _ = tx.Rollback(bctx) }()
	if err := fn(bctx, tx); err != nil {
		return err
	}
	return tx.Commit(bctx)
}

func nullableUUID(raw string) any {
	trimmed := strings.TrimSpace(raw)
	if _, err := uuid.Parse(trimmed); err != nil {
		return nil
	}
	return trimmed
}

// memberName is the name a new member account starts with: the member's
// LinearBits name, else the email's local part, as the invitations module does.
func memberName(displayName, email string) string {
	if name := strings.TrimSpace(displayName); name != "" {
		return name
	}
	name, _, _ := strings.Cut(email, "@")
	return name
}
