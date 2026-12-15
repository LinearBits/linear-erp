package erp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/identity"
)

// closingMemberAccountsSQL picks (as u) the LinearBits member accounts of a
// LinearBits account being closed: those linked to its profile ($1), or held
// under its verified email ($2) and linked to no other profile. An address
// can pass to someone else's LinearBits account, whose ERP accounts under it
// are not the closing member's.
const closingMemberAccountsSQL = `u.deleted_at IS NULL
	   AND u.linearbits_member
	   AND (
	       ($1::uuid IS NOT NULL AND u.pad_profile_id = $1::uuid)
	       OR ($2 <> '' AND lower(u.email) = $2 AND (u.pad_profile_id IS NULL OR u.pad_profile_id = $1::uuid))
	   )`

// detachPadProfileSQL shuts, unlinks and retires the LinearBits member
// accounts of a closed LinearBits account. Retired (deleted_at), an account no
// longer holds its email, profile or employee record under the users unique
// keys, so the person can be invited back on a new LinearBits account.
// Business records they wrote stay as they are, still naming the retired
// account.
const detachPadProfileSQL = `
	UPDATE users u
	   SET status = 'deactivated',
	       pad_profile_id = NULL,
	       employee_id = NULL,
	       deleted_at = $3,
	       updated_at = $3
	 WHERE ` + closingMemberAccountsSQL + `
	 RETURNING u.id::text`

// releaseClosedEmployeesSQL frees the HR records of retired accounts ($1) so
// a returning person's new account links to them again. The record keeps
// its history but loses the till PIN and badge: an employee with no account
// signs in to the till on those alone.
const releaseClosedEmployeesSQL = `
	UPDATE employees
	   SET user_id = NULL,
	       pos_pin_hash = NULL,
	       pos_pin_fingerprint = NULL,
	       badge_id = NULL,
	       updated_at = $2
	 WHERE user_id = ANY($1::text[])`

// workspacesLeftWithoutAdminSQL names the workspaces where a closing member's
// accounts hold the only workspace-wide admin grant while someone else still
// works there: closing would leave those people with nobody to run it.
var workspacesLeftWithoutAdminSQL = `
	SELECT DISTINCT t.name
	  FROM users u
	  JOIN user_roles ur ON ur.auth_user_id = u.id AND ur.tenant_id = u.tenant_id
	  JOIN tenants t ON t.id = u.tenant_id AND t.deleted_at IS NULL
	 WHERE ` + closingMemberAccountsSQL + `
	   AND ` + workspaceAdminGrantSQL("ur") + `
	   AND NOT EXISTS (
	     SELECT 1 FROM users o
	       JOIN user_roles oar ON oar.auth_user_id = o.id AND oar.tenant_id = o.tenant_id
	      WHERE o.tenant_id = u.tenant_id AND o.id <> u.id AND o.deleted_at IS NULL
	        AND NOT (` + closingMemberAccountsSQLFor("o") + `)
	        AND ` + identity.UsableAccountSQL("o") + `
	        AND ` + workspaceAdminGrantSQL("oar") + `)
	   AND EXISTS (
	     SELECT 1 FROM users m
	      WHERE m.tenant_id = u.tenant_id AND m.id <> u.id AND m.deleted_at IS NULL
	        AND NOT (` + closingMemberAccountsSQLFor("m") + `)
	        AND ` + identity.UsableAccountSQL("m") + `)
	 ORDER BY t.name`

// workspaceAdminGrantSQL holds for an active workspace-wide admin role row.
func workspaceAdminGrantSQL(alias string) string {
	return alias + `.deleted_at IS NULL AND COALESCE(` + alias + `.is_active, true)
	        AND LOWER(COALESCE(` + alias + `.status, 'active')) = 'active'
	        AND NULLIF(BTRIM(COALESCE(` + alias + `.company_id, '')), '') IS NULL
	        AND (LOWER(` + alias + `.role_type) IN ('tenant_admin', 'owner', 'admin')
	             OR LOWER(COALESCE(` + alias + `.base_role_type, '')) IN ('tenant_admin', 'owner', 'admin'))`
}

// closingMemberAccountsSQLFor is closingMemberAccountsSQL for another alias.
func closingMemberAccountsSQLFor(alias string) string {
	return strings.ReplaceAll(closingMemberAccountsSQL, "u.", alias+".")
}

type detachQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// DetachPadProfile shuts the ERP accounts a LinearBits account signed in to,
// for its erasure: every LinearBits member account linked to profileID or
// held under email (pass the verified email only) is deactivated and
// unlinked, and their cached sessions and active WebSockets are dropped.
// ERP ledgers are untouched.
func (r *Runtime) DetachPadProfile(ctx context.Context, profileID, email string) error {
	if r == nil {
		return nil
	}
	normalized := normalizeEmail(email)
	padProfile := nullableUUID(profileID)
	if padProfile == nil && normalized == "" {
		return nil
	}
	var detachedUserIDs []string
	var err error
	if r.app != nil && r.app.PrimaryDB() != nil {
		err = r.inBypassTx(ctx, func(txCtx context.Context, tx pgx.Tx) error {
			var txErr error
			detachedUserIDs, txErr = detachPadProfileAccounts(txCtx, tx, padProfile, normalized, time.Now().UTC())
			return txErr
		})
	}
	// Dropped after the accounts are shut, so none is cached again from the
	// rows as they were. Every entry goes: a linked account may sit under an
	// address the member no longer uses, and closures are rare.
	if r.sessionCache != nil {
		r.sessionCache.forgetAll()
	}
	for _, userID := range detachedUserIDs {
		platformauth.ForgetUserStatus(userID)
		platformauth.DisconnectUserWS(userID)
	}
	return err
}

// WorkspacesLeftWithoutAdmin names the workspaces that closing the LinearBits
// account (profileID, verified email) would leave with nobody to administer
// them: its accounts there hold the only workspace-wide admin grant and other
// people still work there. Closure asks for another admin first.
func (r *Runtime) WorkspacesLeftWithoutAdmin(ctx context.Context, profileID, email string) ([]string, error) {
	if r == nil || r.app == nil || r.app.PrimaryDB() == nil {
		return nil, nil
	}
	normalized := normalizeEmail(email)
	padProfile := nullableUUID(profileID)
	if padProfile == nil && normalized == "" {
		return nil, nil
	}
	var names []string
	err := r.inBypassTx(ctx, func(txCtx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(txCtx, workspacesLeftWithoutAdminSQL, padProfile, normalized)
		if err != nil {
			return fmt.Errorf("erp closure admin check: %w", err)
		}
		names, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	return names, err
}

func detachPadProfileAccounts(ctx context.Context, q detachQuerier, padProfile any, email string, now time.Time) ([]string, error) {
	rows, err := q.Query(ctx, detachPadProfileSQL, padProfile, email, now)
	if err != nil {
		return nil, fmt.Errorf("erp detach pad profile: %w", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("erp detach pad profile scan: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("erp detach pad profile rows: %w", err)
	}
	rows.Close()
	if len(ids) > 0 {
		if _, err := q.Exec(ctx, releaseClosedEmployeesSQL, ids, now); err != nil {
			return nil, fmt.Errorf("erp detach release employees: %w", err)
		}
	}
	return ids, nil
}
