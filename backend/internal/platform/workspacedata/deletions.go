package workspacedata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Deletion is one deleted workspace, from the day it was deleted to the day it
// is restored or its data is erased.
type Deletion struct {
	ID           string           `json:"id"`
	TenantID     string           `json:"tenant_id"`
	Name         string           `json:"name"`
	Status       string           `json:"status"`
	DeletedAt    time.Time        `json:"deleted_at"`
	DeletedBy    string           `json:"deleted_by,omitempty"`
	EraseAfter   time.Time        `json:"erase_after"`
	Erasable     bool             `json:"erasable"`
	OnHold       bool             `json:"on_hold"`
	HoldReason   string           `json:"hold_reason,omitempty"`
	Planned      map[string]int64 `json:"planned,omitempty"`
	Removed      map[string]int64 `json:"removed,omitempty"`
	FilesPlanned *int             `json:"files_planned,omitempty"`
	FilesRemoved int              `json:"files_removed"`
	EraseStarted *time.Time       `json:"erase_started_at,omitempty"`
	ErasedAt     *time.Time       `json:"erased_at,omitempty"`
	Error        string           `json:"error,omitempty"`
}

const deletionColumns = `d.id, d.tenant_id::text, t.name, d.status, d.deleted_at,
	COALESCE((SELECT COALESCE(NULLIF(u.full_name, ''), u.email) FROM workspace_members u WHERE u.id::text = d.deleted_by_id), ''),
	d.erase_after, t.tenant_type = 'organization' AND NOT COALESCE(t.is_system, false), d.on_hold, COALESCE(d.hold_reason, ''),
	COALESCE(d.planned, '{}'::jsonb), d.removed, d.files_planned, d.files_removed, d.erase_started_at, d.erased_at, COALESCE(d.error, '')`

func scanDeletion(row pgx.Row) (Deletion, error) {
	var d Deletion
	var planned, removed []byte
	err := row.Scan(&d.ID, &d.TenantID, &d.Name, &d.Status, &d.DeletedAt, &d.DeletedBy, &d.EraseAfter, &d.Erasable,
		&d.OnHold, &d.HoldReason, &planned, &removed, &d.FilesPlanned, &d.FilesRemoved, &d.EraseStarted, &d.ErasedAt, &d.Error)
	if err != nil {
		return d, err
	}
	return d, errors.Join(json.Unmarshal(planned, &d.Planned), json.Unmarshal(removed, &d.Removed))
}

// Delete closes a workspace and records until when it can be restored. It runs
// in the caller's transaction, if there is one, and returns the name of the
// workspace. confirmation is the typed name.
func (s *Service) Delete(ctx context.Context, tenantID, confirmation, userID string) (name string, eraseAfter time.Time, err error) {
	now := s.now()
	eraseAfter = now.Add(time.Duration(s.graceDays) * 24 * time.Hour)
	err = s.tx.WithTx(ctx, func(ctx context.Context, _ dbpkg.Tx) error {
		q := s.querier(ctx)
		var active, system bool
		err := q.QueryRow(ctx, `
			SELECT name, is_active, COALESCE(is_system, false) FROM tenants
			 WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, tenantID).Scan(&name, &active, &system)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return apperr.NotFound("Tenant", tenantID)
		case err != nil:
			return err
		case system:
			return apperr.Validation("the system workspace cannot be suspended or deleted")
		case strings.TrimSpace(confirmation) == "" || strings.TrimSpace(confirmation) != strings.TrimSpace(name):
			return apperr.BadRequest("confirmation name does not match workspace name")
		}
		if _, err := q.Exec(ctx, `
			INSERT INTO workspace_deletions (tenant_id, deleted_at, deleted_by_id, erase_after, was_active)
			VALUES ($1, $2, NULLIF($3, ''), $4, $5)`, tenantID, now, userID, eraseAfter, active); err != nil {
			return err
		}
		if _, err := q.Exec(ctx,
			`UPDATE tenants SET deleted_at = $2, is_active = FALSE, updated_at = now() WHERE id = $1`, tenantID, now); err != nil {
			return err
		}
		return s.audit(ctx, tenantID, "workspace_deleted", map[string]any{
			"name": name, "deleted_by": userID, "can_be_restored_until": eraseAfter.UTC().Format(time.RFC3339),
		})
	})
	return name, eraseAfter, err
}

// recordUnrecorded gives a workspace that was deleted without a record (every
// one, when tenantID is empty) its record: a server of the release before this
// one deletes workspaces too while it is being replaced. The time to restore it
// counts from now.
func (s *Service) recordUnrecorded(ctx context.Context, tenantID string) error {
	_, err := s.querier(ctx).Exec(ctx, `
		INSERT INTO workspace_deletions (tenant_id, deleted_at, erase_after)
		SELECT t.id, t.deleted_at, greatest(t.deleted_at, now()) + make_interval(hours => $2 * 24)
		  FROM tenants t
		 WHERE t.deleted_at IS NOT NULL AND ($1 = '' OR t.id::text = $1)
		   AND t.tenant_type = 'organization' AND NOT COALESCE(t.is_system, false)
		   AND NOT EXISTS (SELECT 1 FROM workspace_deletions d WHERE d.tenant_id = t.id AND d.status <> 'restored')
		ON CONFLICT DO NOTHING`, tenantID, s.graceDays)
	return err
}

// Restored is a workspace brought back. LostHost is the web address another
// workspace took in the meantime: it comes back without one.
type Restored struct {
	TenantID string `json:"tenant_id"`
	Name     string `json:"name"`
	LostHost string `json:"lost_host,omitempty"`
}

// DeletedByMemberSQL holds for a row d of workspace_deletions that somebody of
// the workspace itself deleted. Its owner may undo that, and not what an
// operator of the platform did.
const DeletedByMemberSQL = `EXISTS (SELECT 1 FROM workspace_members u WHERE u.id::text = d.deleted_by_id AND (u.tenant_id = d.tenant_id
	OR EXISTS (SELECT 1 FROM user_roles r WHERE r.member_id = u.id AND r.tenant_id = d.tenant_id)))`

// Restore brings a deleted workspace back as it was. An owner can do it until
// the grace period ends, when it was deleted from inside; an operator until
// erasing starts. The deletion record
// is locked, so a restore and the start of an erasure cannot both happen.
func (s *Service) Restore(ctx context.Context, tenantID, restoredBy string, asOwner bool) (Restored, error) {
	out := Restored{TenantID: tenantID}
	err := s.tx.WithTx(tenant.BypassContext(ctx), func(ctx context.Context, _ dbpkg.Tx) error {
		q := s.querier(ctx)
		out.LostHost = ""
		if err := s.recordUnrecorded(ctx, tenantID); err != nil {
			return err
		}
		var id, status, host string
		var eraseAfter time.Time
		var wasActive, byMember bool
		err := q.QueryRow(ctx, `
			SELECT d.id, d.status, d.erase_after, d.was_active, t.name, COALESCE(t.host, ''), `+DeletedByMemberSQL+`
			  FROM workspace_deletions d JOIN tenants t ON t.id = d.tenant_id
			 WHERE d.tenant_id = $1 AND d.status <> 'restored' AND t.deleted_at IS NOT NULL
			 ORDER BY d.created_at DESC LIMIT 1 FOR UPDATE`, tenantID).Scan(&id, &status, &eraseAfter, &wasActive, &out.Name, &host, &byMember)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return apperr.NotFound("deleted workspace", tenantID)
		case err != nil:
			return err
		case asOwner && !byMember:
			return apperr.NotFound("deleted workspace", tenantID)
		case status != "deleted":
			return apperr.Conflict("the data of this workspace is being erased or is gone; it cannot be restored")
		case asOwner && !s.now().Before(eraseAfter):
			return apperr.Conflict("the time to restore this workspace is over")
		}
		if host != "" {
			var taken bool
			if err := q.QueryRow(ctx, `
				SELECT EXISTS (SELECT 1 FROM tenants WHERE lower(host) = lower($2) AND deleted_at IS NULL AND id <> $1)`,
				tenantID, host).Scan(&taken); err != nil {
				return err
			}
			if taken {
				out.LostHost = host
			}
		}
		if _, err := q.Exec(ctx, `
			UPDATE tenants SET deleted_at = NULL, is_active = $2, host = CASE WHEN $3 THEN NULL ELSE host END, updated_at = now()
			 WHERE id = $1`, tenantID, wasActive, out.LostHost != ""); err != nil {
			if pgerr.IsUniqueViolation(err) {
				return dbpkg.ErrStaleSnapshot // the address was taken a moment ago
			}
			return err
		}
		if _, err := q.Exec(ctx, `
			UPDATE workspace_deletions SET status = 'restored', restored_at = now(), restored_by_id = NULLIF($2, ''),
			       on_hold = false, updated_at = now() WHERE id = $1`, id, restoredBy); err != nil {
			return err
		}
		return s.audit(ctx, tenantID, "workspace_restored", map[string]any{
			"name": out.Name, "restored_by": restoredBy, "by_operator": !asOwner, "lost_web_address": out.LostHost,
		})
	})
	return out, err
}

// Hold stops the erasure of a deleted workspace, or lets it go on: a dispute or
// a request from an authority can need the data longer. It also stops an
// erasure that is running.
func (s *Service) Hold(ctx context.Context, tenantID, operatorID string, hold bool, reason string) error {
	reason = strings.TrimSpace(reason)
	if hold && reason == "" {
		return apperr.Validation("say why the data has to be kept")
	}
	if len(reason) > 500 {
		return apperr.Validation("the reason can have at most 500 characters")
	}
	return s.tx.WithTx(tenant.BypassContext(ctx), func(ctx context.Context, _ dbpkg.Tx) error {
		tag, err := s.querier(ctx).Exec(ctx, `
			UPDATE workspace_deletions SET on_hold = $2, hold_reason = NULLIF($3, ''), held_by_id = CASE WHEN $2 THEN NULLIF($4, '') END,
			       updated_at = now()
			 WHERE tenant_id = $1 AND status IN ('deleted', 'erasing')`, tenantID, hold, reason, operatorID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return apperr.NotFound("deleted workspace", tenantID)
		}
		action := "workspace_erasure_held"
		if !hold {
			action = "workspace_erasure_released"
		}
		return s.audit(ctx, tenantID, action, map[string]any{"reason": reason, "changed_by": operatorID})
	})
}

// Deletions lists the deleted workspaces and the ones already erased, the next
// to be erased first.
func (s *Service) Deletions(ctx context.Context) ([]Deletion, error) {
	if err := s.recordUnrecorded(tenant.BypassContext(ctx), ""); err != nil {
		return nil, err
	}
	rows, err := s.db.Query(tenant.BypassContext(ctx), `
		SELECT `+deletionColumns+`
		  FROM workspace_deletions d JOIN tenants t ON t.id = d.tenant_id
		 WHERE d.status <> 'restored'
		 ORDER BY d.status = 'erased', CASE WHEN d.status = 'erased' THEN NULL ELSE d.erase_after END, d.erased_at DESC
		 LIMIT 500`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Deletion{}
	for rows.Next() {
		d, err := scanDeletion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// Contents is what a workspace holds right now, by table.
type Contents struct {
	Rows  map[string]int64 `json:"rows"`
	Total int64            `json:"total"`
	Files int              `json:"files"`
}

// Preview counts what erasing a workspace would remove. It changes nothing.
func (s *Service) Preview(ctx context.Context, tenantID string) (Contents, error) {
	ctx = tenant.BypassContext(ctx)
	tables, err := workspaceTables(ctx, s.db)
	if err != nil {
		return Contents{}, err
	}
	rows, total, err := countRows(ctx, s.db, tenantID, tables)
	if err != nil {
		return Contents{}, err
	}
	files, err := s.workspaceFiles(ctx, tenantID)
	return Contents{Rows: rows, Total: total, Files: len(files)}, err
}

// countRows counts the workspace's rows in every table that has some.
func countRows(ctx context.Context, q dbpkg.DBTX, tenantID string, tables []table) (map[string]int64, int64, error) {
	out := map[string]int64{}
	var total int64
	for _, t := range tables {
		var n int64
		if err := q.QueryRow(ctx, pgkit.FormatSQL(`SELECT count(*) FROM %s WHERE tenant_id = $1`,
			pgkit.LiteralSQL(quotedTable(t.Name))).SQL(), tenantID).Scan(&n); err != nil {
			return nil, 0, fmt.Errorf("count %s: %w", t.Name, err)
		}
		if n > 0 {
			out[t.Name] = n
			total += n
		}
	}
	return out, total, nil
}
