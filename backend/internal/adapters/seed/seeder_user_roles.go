package seed

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// SeedUserRoles seeds user_roles from <profile>/user_roles.json. Must run after SeedUsers
// so that auth_user_id references exist.
//
// ID mismatch handling: if an auth_user_id in user_roles.json does not match any row in the
// users table (e.g. because the DB already has a user with the same email but a different id),
// the seeder resolves the correct user id by email (looked up from users.json). This prevents
// silent failures where user_roles point to non-existent users, leaving the app without roles.
//
// It follows this seeder's shared-bundle decision, so it skips the bundles the
// run did not import.
func (s *Seeder) SeedUserRoles(ctx context.Context, seedDataDir string) error {
	if err := s.decideSharedTenants(ctx); err != nil {
		return fmt.Errorf("user_roles seed: %w", err)
	}
	if seedDataDir == "" {
		seedDataDir = s.seedDataRoot()
	}
	return runUserRolesSeed(ctx, s.db, seedDataDir, dataProfile(s.profile), s.skipTenants)
}

// SeedUsers seeds users (see runUsersSeed) with this seeder's shared-bundle
// decision.
func (s *Seeder) SeedUsers(ctx context.Context, seedDataDir string) error {
	if err := s.decideSharedTenants(ctx); err != nil {
		return fmt.Errorf("users seed: %w", err)
	}
	if seedDataDir == "" {
		seedDataDir = s.seedDataRoot()
	}
	return runUsersSeed(ctx, s.db, seedDataDir, dataProfile(s.profile), s.skipTenants)
}

func runUserRolesSeed(ctx context.Context, db *pgxpool.Pool, seedDataDir, profile string, skip map[string]bool) error {

	idToEmail, err := buildSeedUserIDToEmail(seedDataDir, profile)
	if err != nil {
		return fmt.Errorf("user_roles seed: load users: %w", err)
	}

	records, err := loadAuthRecords(seedDataDir, profile, "user_roles.json", true, skip)
	if err != nil {
		return fmt.Errorf("user_roles seed: user_roles.json: %w", err)
	}

	if len(records) == 0 {
		urctx := logging.WithOperation(ctx, "seed", "user_roles")
		logging.InfraEvent(urctx, slog.LevelInfo, "seed.user_roles.empty")
		return nil
	}

	const upsertQ = `
		INSERT INTO user_roles (
			id, auth_user_id, tenant_id, company_id, role_type,
			is_default, is_active, status, assigned_by, assigned_date,
			created_at, updated_at, created_by_id
		) VALUES (
			$1, $2, $3, $4, $5,
			$6, $7, $8, $9, $10,
			$11, $12, $13
		)
		ON CONFLICT (id) DO UPDATE SET
			auth_user_id  = EXCLUDED.auth_user_id,
			tenant_id     = EXCLUDED.tenant_id,
			company_id    = EXCLUDED.company_id,
			role_type     = EXCLUDED.role_type,
			is_default    = EXCLUDED.is_default,
			is_active     = EXCLUDED.is_active,
			status        = EXCLUDED.status,
			assigned_by   = EXCLUDED.assigned_by,
			updated_at    = EXCLUDED.updated_at`
	insertOnlyQ := upsertQ[:strings.Index(upsertQ, "ON CONFLICT")] + "ON CONFLICT (id) DO NOTHING"

	now := time.Now()
	strict := os.Getenv("SEED_STRICT") == "1" || profile == "development"
	var upserted, present int
	for _, r := range records {
		err := func() error {
			tx, err := db.Begin(ctx)
			if err != nil {
				return err
			}
			defer func() { _ = tx.Rollback(ctx) }()
			// users and user_roles are under FORCE ROW LEVEL SECURITY; seed
			// rows name their own tenant, as in the main seed transaction.
			if err := RequireRLSBypassRole(ctx, tx); err != nil {
				return err
			}

			id, _ := r["id"].(string)
			if id == "" {
				urctx := logging.WithOperation(ctx, "seed", "user_roles")
				logging.InfraEvent(urctx, slog.LevelWarn, "seed.user_roles.skip_empty_id")
				return nil
			}
			rawAuthUserID, _ := r["auth_user_id"].(string)
			authUserID, resolved := resolveSeedAuthUserID(ctx, tx, idToEmail, rawAuthUserID, strVal(r["tenant_id"]))
			if authUserID == "" || !resolved {
				err := fmt.Errorf("unresolved auth_user_id for role %s (input auth_user_id=%q)", id, rawAuthUserID)
				if strict {
					return err
				}
				urctx := logging.WithOperation(ctx, "seed", "user_roles")
				logging.InfraEvent(
					urctx, slog.LevelWarn, "seed.user_roles.unresolved_auth_user",
					slog.String("id", id),
					slog.String("auth_user_id", rawAuthUserID),
				)
				return nil
			}

			tenantID := nullableString(strVal(r["tenant_id"]))
			companyID := nullableString(strVal(r["company_id"]))
			roleType := strVal(r["role_type"])
			isDefault, _ := r["is_default"].(bool)
			isActive, _ := r["is_active"].(bool)
			if !isActive {
				// default is_active to true when not explicitly set
				if _, ok := r["is_active"]; !ok {
					isActive = true
				}
			}
			status := strVal(r["status"])
			if status == "" {
				status = "active"
			}
			assignedBy := nullableString(strVal(r["assigned_by"]))
			assignedDate, err := parseAssignedDateWithPolicy(r["assigned_date"], now, strict, "assigned_date")
			if err != nil {
				return fmt.Errorf("id=%s: %w", id, err)
			}
			createdAt, err := parseAssignedDateWithPolicy(r["created_at"], now, strict, "created_at")
			if err != nil {
				return fmt.Errorf("id=%s: %w", id, err)
			}
			updatedAt, err := parseAssignedDateWithPolicy(r["updated_at"], now, strict, "updated_at")
			if err != nil {
				return fmt.Errorf("id=%s: %w", id, err)
			}
			createdByID := nullableString(strVal(r["created_by_id"]))

			stmt := upsertQ
			if isInsertOnlyRecord(r) {
				stmt = insertOnlyQ
			} else if err := clearConflictingUserRoles(ctx, tx, id, authUserID, tenantID, companyID, isDefault); err != nil {
				return err
			}

			tag, err := tx.Exec(
				ctx, stmt,
				id, authUserID, tenantID, companyID, roleType,
				isDefault, isActive, status, assignedBy, assignedDate,
				createdAt, updatedAt, createdByID,
			)
			if err != nil {
				return fmt.Errorf("upsert failed for id=%s auth_user_id=%s: %w", id, authUserID, err)
			}

			if err := tx.Commit(ctx); err != nil {
				return fmt.Errorf("commit tx for id=%s: %w", id, err)
			}
			if tag.RowsAffected() > 0 {
				upserted++
			} else {
				present++
			}
			return nil
		}()
		if err != nil {
			if strict {
				return fmt.Errorf("user_roles seed: %w", err)
			}
			urctx := logging.WithOperation(ctx, "seed", "user_roles")
			logging.InfraEvent(
				urctx, slog.LevelWarn, "seed.user_roles.row_failed",
				logging.ErrorAttr(err),
			)
		}
	}
	urctx := logging.WithOperation(ctx, "seed", "user_roles")
	logging.InfraEvent(
		urctx, slog.LevelInfo, "seed.user_roles.complete",
		slog.Int("upserted", upserted),
		slog.Int("already_present", present),
		slog.Int("total_input", len(records)),
	)
	return nil
}

func clearConflictingUserRoles(ctx context.Context, tx pgx.Tx, id, authUserID string, tenantID, companyID any, isDefault bool) error {
	if authUserID == "" {
		return nil
	}
	switch {
	case companyID != nil:
		if _, err := tx.Exec(
			ctx,
			`DELETE FROM user_roles WHERE auth_user_id = $1 AND company_id = $2 AND id != $3`,
			authUserID, companyID, id,
		); err != nil {
			return fmt.Errorf("cleanup stale company role for id=%s: %w", id, err)
		}
	case tenantID != nil:
		if _, err := tx.Exec(
			ctx,
			`DELETE FROM user_roles WHERE auth_user_id = $1 AND tenant_id = $2 AND company_id IS NULL AND id != $3`,
			authUserID, tenantID, id,
		); err != nil {
			return fmt.Errorf("cleanup stale tenant role for id=%s: %w", id, err)
		}
	default:
		if _, err := tx.Exec(
			ctx,
			`DELETE FROM user_roles WHERE auth_user_id = $1 AND tenant_id IS NULL AND company_id IS NULL AND id != $2`,
			authUserID, id,
		); err != nil {
			return fmt.Errorf("cleanup stale global role for id=%s: %w", id, err)
		}
	}

	if !isDefault {
		return nil
	}
	if tenantID != nil {
		if _, err := tx.Exec(ctx, `
			UPDATE user_roles
			SET is_default = false, updated_at = NOW()
			WHERE auth_user_id = $1
			  AND tenant_id = $2
			  AND id <> $3
			  AND deleted_at IS NULL
			  AND COALESCE(is_default, false) = true
		`, authUserID, tenantID, id); err != nil {
			return fmt.Errorf("clear other tenant defaults for id=%s: %w", id, err)
		}
		return nil
	}
	if _, err := tx.Exec(ctx, `
		UPDATE user_roles
		SET is_default = false, updated_at = NOW()
		WHERE auth_user_id = $1
		  AND tenant_id IS NULL
		  AND id <> $2
		  AND deleted_at IS NULL
		  AND COALESCE(is_default, false) = true
	`, authUserID, id); err != nil {
		return fmt.Errorf("clear other global defaults for id=%s: %w", id, err)
	}
	return nil
}

func parseAssignedDateWithPolicy(v any, def time.Time, strict bool, field string) (time.Time, error) {
	if v == nil {
		return def, nil
	}
	switch x := v.(type) {
	case string:
		if strings.TrimSpace(x) == "" {
			return def, nil
		}
		for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999", "2006-01-02"} {
			if t, err := time.Parse(layout, x); err == nil {
				return t, nil
			}
		}
		if strict {
			return time.Time{}, fmt.Errorf("invalid datetime for %s: %q", field, x)
		}
		return def, nil
	case time.Time:
		return x, nil
	default:
		if strict {
			return time.Time{}, fmt.Errorf("invalid type for %s", field)
		}
		return def, nil
	}
}

// LinkEmployeeUsers updates employees.user_id from employees.json for records whose
// user_id was deferred during entity seeding (to avoid FK violations before users exist).
// Call after SeedUsers. Outside the development profile it links only the
// employees of the shared bundles this run imports. An employee whose account
// the profile does not seed (a development-only fixture) stays unlinked. It
// runs in one transaction that bypasses row-level security, like the main one.
func (s *Seeder) LinkEmployeeUsers(ctx context.Context) error {
	var records []map[string]any
	loaded, err := s.loadMergedJSON("hr/employees.json", &records)
	if err != nil {
		return fmt.Errorf("link employees: load seed records: %w", err)
	}
	if !loaded || len(records) == 0 {
		return nil
	}
	idToEmail, err := buildSeedUserIDToEmail(s.seedDataRoot(), s.profile)
	if err != nil {
		return fmt.Errorf("link employees: load users: %w", err)
	}
	strict := os.Getenv("SEED_STRICT") == "1"
	linkable := func(string) bool { return true }
	if filter, ok := s.seededRowFilter("employees").([]string); ok {
		inserted := make(map[string]bool, len(filter))
		for _, id := range filter {
			inserted[id] = true
		}
		linkable = func(id string) bool { return inserted[id] }
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("link employees: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := RequireRLSBypassRole(ctx, tx); err != nil {
		return fmt.Errorf("link employees: %w", err)
	}
	var linked, skipped, notSeeded int
	for _, rec := range records {
		id, _ := rec["id"].(string)
		jsonUID, _ := rec["user_id"].(string)
		if id == "" || jsonUID == "" {
			continue
		}
		if !linkable(id) {
			continue
		}
		if _, seeded := idToEmail[jsonUID]; !seeded {
			notSeeded++
			continue
		}
		resolvedUID, ok := resolveSeedAuthUserID(ctx, tx, idToEmail, jsonUID, strVal(rec["tenant_id"]))
		if !ok || resolvedUID == "" {
			if strict {
				return fmt.Errorf("link employees: unresolved user %q for employee %q", jsonUID, id)
			}
			lctx := logging.WithOperation(ctx, "seed", "link_employees")
			logging.InfraEvent(
				lctx, slog.LevelWarn, "seed.link_employee.unresolved_user",
				slog.String("employee_id", id),
				slog.String("json_user_id", jsonUID),
			)
			skipped++
			continue
		}
		tag, err := tx.Exec(ctx,
			`UPDATE employees SET user_id = $1 WHERE id = $2 AND (user_id IS NULL OR user_id = '')`,
			resolvedUID, id)
		if err != nil {
			return fmt.Errorf("link employees: update employee %q: %w", id, err)
		}
		if tag.RowsAffected() > 0 {
			linked++
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("link employees: commit: %w", err)
	}
	lctx := logging.WithOperation(ctx, "seed", "link_employees")
	logging.InfraEvent(
		lctx, slog.LevelInfo, "seed.link_employees.complete",
		slog.Int("linked", linked),
		slog.Int("skipped", skipped),
		slog.Int("account_not_seeded", notSeeded),
	)
	return nil
}
