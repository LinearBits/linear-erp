package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// SeverityHigh marks a change to who can reach the workspace or what it runs.
// The audit log screen lists these under High severity.
const SeverityHigh = "high"

// Execer runs a statement: a transaction, or a pool for an action of its own.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Diff lists the fields of after that differ from before, for Entry.Changes.
func Diff(before, after map[string]any) []ChangeSet {
	return computeDiff(before, after)
}

// Insert writes entry on q and returns the error. Pass the transaction that
// makes the change: then a change nobody can account for is not made, which the
// [Writer] (it writes after the fact and drops what fails) cannot promise. Use it
// for who can get in and what is switched on.
//
// The person's name, address and member profile are read from their account, so
// the entry still says who it was once the account is gone, and erasing the
// account finds it.
func Insert(ctx context.Context, q Execer, entry Entry) error {
	entry = RedactEntry(entry)
	if entry.Timestamp.IsZero() {
		// An undated entry is older than any retention period and would be purged.
		entry.Timestamp = time.Now()
	}
	if !hasRequiredAuditScope(entry) {
		return errors.New("audit entry needs a tenant")
	}
	changes, err := jsonOrEmpty(entry.Changes, len(entry.Changes) == 0)
	if err != nil {
		return fmt.Errorf("audit changes: %w", err)
	}
	metadata, err := jsonOrEmpty(entry.Metadata, entry.Metadata == nil)
	if err != nil {
		return fmt.Errorf("audit metadata: %w", err)
	}
	_, err = q.Exec(ctx, `
		INSERT INTO audit_logs (
			id, tenant_id, company_id, entity_type, entity_id, entity_name, action, severity, status,
			changes, metadata, actor_id, user_id, role_type, impersonator_id, impersonator_role,
			request_id, ip_address, created_at, user_email, user_name, actor_profile_id)
		SELECT $1, $2, NULLIF($3, ''), $4, NULLIF($5, ''), NULLIF($6, ''), $7, NULLIF($8, ''), 'success',
			$9::jsonb, $10::jsonb, NULLIF($11, ''), NULLIF($11, ''), NULLIF($12, ''), NULLIF($13, ''), NULLIF($14, ''),
			NULLIF($15, ''), NULLIF($16, ''), $17, u.email, u.full_name, u.user_id
		FROM (SELECT 1) one
		LEFT JOIN workspace_members u ON u.id::text = NULLIF($11, '')`,
		uuid.NewString(), entry.TenantID, entry.CompanyID, entry.EntityType, entry.EntityID, entry.EntityName,
		entry.Action, entry.Severity, changes, metadata, entry.UserID, tenant.FromContext(ctx).Role,
		entry.ImpersonatorID, entry.ImpersonatorRole, entry.RequestID, entry.IPAddress, entry.Timestamp)
	if err != nil {
		return fmt.Errorf("write audit entry: %w", err)
	}
	return nil
}

func jsonOrEmpty(v any, empty bool) (string, error) {
	if empty {
		return "{}", nil
	}
	raw, err := json.Marshal(v)
	return string(raw), err
}
