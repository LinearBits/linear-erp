package seed

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/validation"
)

// loadAllUsers merges users from three scopes for the active profile:
//
//  1. <profile>/platform/users.json                                    — cross-tenant platform admins
//  2. <profile>/tenants/<tenant>/auth/users.json                       — tenant-admin level users
//  3. <profile>/tenants/<tenant>/companies/<company>/auth/users.json   — company-specific users
//
// Tenants and companies are auto-discovered (sorted). Deduplication by email is handled downstream.
func loadAllUsers(seedDataDir, profile string) ([]map[string]any, error) {
	return loadAuthRecords(seedDataDir, profile, "users.json", false, nil)
}

// buildSeedUserIDToEmail maps JSON auth_user_id → normalized email from all user seed scopes.
func buildSeedUserIDToEmail(seedDataDir, profile string) (map[string]string, error) {
	idToEmail := map[string]string{}
	allUsers, err := loadAllUsers(seedDataDir, profile)
	if err != nil {
		return nil, err
	}
	for _, u := range allUsers {
		id := strVal(u["id"])
		email := normalizeEmail(strVal(u["email"]))
		if id != "" && email != "" {
			idToEmail[id] = email
		}
	}
	return idToEmail, nil
}

// resolveSeedAuthUserID returns the actual users.id for a JSON auth_user_id. When the JSON id
// is absent from the DB (common when users were skipped due to duplicate email), falls back to
// the users.json email, looked up only among the live accounts of tenantID (none for a platform
// role): a member's email names accounts in other workspaces too.
func resolveSeedAuthUserID(ctx context.Context, q sqlExecutor, idToEmail map[string]string, jsonUserID, tenantID string) (string, bool) {
	if jsonUserID == "" {
		return "", false
	}
	var exists bool
	if err := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM workspace_members WHERE id = $1)`, jsonUserID).Scan(&exists); err != nil {
		lctx := logging.WithOperation(ctx, "seed", "auth_user")
		logging.InfraEvent(
			lctx, slog.LevelWarn, "seed.auth_user_id.check_failed",
			slog.String("json_auth_user_id", jsonUserID),
			logging.ErrorAttr(err),
		)
		return jsonUserID, false
	}
	if exists {
		return jsonUserID, true
	}
	email, ok := idToEmail[jsonUserID]
	if !ok || email == "" {
		return jsonUserID, false
	}
	var resolvedID string
	if err := q.QueryRow(ctx, `SELECT id FROM workspace_members
		WHERE lower(email) = lower($1) AND deleted_at IS NULL AND tenant_id IS NOT DISTINCT FROM $2::uuid
		ORDER BY created_at LIMIT 1`, email, nullableString(tenantID)).Scan(&resolvedID); err == nil &&
		resolvedID != "" {
		lctx := logging.WithOperation(ctx, "seed", "auth_user")
		logging.InfraEvent(
			lctx, slog.LevelWarn, "seed.auth_user_id.resolved_by_email",
			slog.String("json_auth_user_id", jsonUserID),
			slog.String("resolved_id", resolvedID),
			slog.String("email_hash", logging.EventID(email)),
		)
		return resolvedID, true
	}
	return jsonUserID, false
}

// runUsersSeed loads users from platform, tenant, and company scopes (see
// loadAllUsers), skipping the shared bundles in skip, then upserts the merged
// set into the users table (rows of an insert-only scope are only inserted).
// Passwords are hashed with bcrypt. SEED_DEV_USER_PASSWORD overrides every row; for seed_role
// tenant_demo, SEED_DEMO_USER_PASSWORD takes precedence. A linearbits_member row never
// gets a password: its account is signed in to through LinearBits only.
// Deploy-grade runs (SecretsRequired) require one of those env passwords, or a strong password in
// users.json — there is no built-in default password.
func runUsersSeed(ctx context.Context, db sqlExecutor, seedDataDir, profile string, skip map[string]bool) error {
	raw, err := loadAuthRecords(seedDataDir, profile, "users.json", true, skip)
	if err != nil {
		return fmt.Errorf("users seed: %w", err)
	}
	if err := applyPlatformOperatorEnvToRecords(raw); err != nil {
		return fmt.Errorf("users seed: %w", err)
	}

	if err := ValidateUsersJSON(raw); err != nil {
		return err
	}

	overrideDemo := ResolveSeedDemoPassword()
	overrideDevPassword := ResolveDevSeedUserPassword()
	strict := os.Getenv("SEED_STRICT") == "1"

	const upsertQ = `
		INSERT INTO workspace_members (
			id, tenant_id, email, password_hash, full_name, status,
			default_tenant_id, default_company_id,
			onboarding_completed, is_verified, employee_id,
			position, department_name, employee_number,
			badge_id, barcode, hire_date,
			mobile, current_session,
			created_at, updated_at, avatar_url, linearbits_member
		) VALUES (
			$1, $2, $3, $4, $5, $6,
			$7, $8,
			$9, $10, $11,
			$12, $13, $14,
			$15, $16, $17,
			$18, $19,
			$20, $21, $22, $23
		)
		ON CONFLICT (id) DO UPDATE SET
			tenant_id = EXCLUDED.tenant_id,
			email = EXCLUDED.email,
			password_hash = EXCLUDED.password_hash,
			linearbits_member = EXCLUDED.linearbits_member,
			full_name = EXCLUDED.full_name,
			status = EXCLUDED.status,
			default_tenant_id = EXCLUDED.default_tenant_id,
			default_company_id = EXCLUDED.default_company_id,
			onboarding_completed = EXCLUDED.onboarding_completed,
			is_verified = EXCLUDED.is_verified,
			employee_id = COALESCE(EXCLUDED.employee_id, workspace_members.employee_id),
			position = COALESCE(EXCLUDED.position, workspace_members.position),
			department_name = COALESCE(EXCLUDED.department_name, workspace_members.department_name),
			employee_number = COALESCE(EXCLUDED.employee_number, workspace_members.employee_number),
			badge_id = COALESCE(EXCLUDED.badge_id, workspace_members.badge_id),
			barcode = COALESCE(EXCLUDED.barcode, workspace_members.barcode),
			hire_date = COALESCE(EXCLUDED.hire_date, workspace_members.hire_date),
			mobile = COALESCE(EXCLUDED.mobile, workspace_members.mobile),
			current_session = COALESCE(EXCLUDED.current_session, workspace_members.current_session),
			avatar_url = COALESCE(EXCLUDED.avatar_url, workspace_members.avatar_url),
			updated_at = EXCLUDED.updated_at`
	insertOnlyQ := upsertQ[:strings.Index(upsertQ, "ON CONFLICT")] + "ON CONFLICT (id) DO NOTHING"

	// Deduplicate by email using deterministic best-record selection.
	// Priority order: scope completeness (tenant/company IDs).
	emailOrder := make([]string, 0, len(raw))
	bestByEmail := make(map[string]map[string]any, len(raw))
	dups := 0
	for _, r := range raw {
		email := normalizeEmail(strVal(r["email"]))
		r["email"] = email
		if _, exists := bestByEmail[email]; !exists {
			emailOrder = append(emailOrder, email)
			bestByEmail[email] = r
			continue
		}
		dups++
		bestByEmail[email] = choosePreferredUserRecord(bestByEmail[email], r)
	}
	deduped := make([]map[string]any, 0, len(bestByEmail))
	for _, email := range emailOrder {
		deduped = append(deduped, bestByEmail[email])
	}
	if dups > 0 {
		uctx := logging.WithOperation(ctx, "seed", "users")
		logging.InfraEvent(
			uctx, slog.LevelInfo, "seed.users.deduplicated",
			slog.Int("original", len(raw)),
			slog.Int("kept", len(deduped)),
			slog.Int("skipped", dups),
		)
	}

	if err := validateDeployGradePasswords(raw, overrideDemo, overrideDevPassword); err != nil {
		return err
	}

	var upserted, skippedDup int
	for i, r := range deduped {
		u, err := mapRawUserToModel(r, overrideDemo, overrideDevPassword, strict)
		if err != nil {
			return fmt.Errorf("users seed: user %d (%v): %w", i, r["id"], err)
		}
		// A member's email may name its accounts in other workspaces; it
		// is a duplicate only for another account in the same one.
		duplicateQ := `SELECT EXISTS(SELECT 1 FROM workspace_members WHERE email = $1 AND id <> $2)`
		dupArgs := []any{u.Email, u.ID}
		if u.LinearBitsMember {
			duplicateQ = `SELECT EXISTS(SELECT 1 FROM workspace_members WHERE lower(email) = lower($1) AND id <> $2
				AND tenant_id IS NOT DISTINCT FROM $3::uuid AND deleted_at IS NULL)`
			dupArgs = append(dupArgs, nullableString(u.TenantID))
		}
		var duplicateEmail bool
		if err := db.QueryRow(ctx, duplicateQ, dupArgs...).Scan(&duplicateEmail); err != nil {
			return fmt.Errorf("users seed: check email for user %s: %w", u.ID, err)
		}
		if duplicateEmail {
			uctx := logging.WithOperation(ctx, "seed", "users")
			logging.InfraEvent(
				uctx, slog.LevelInfo, "seed.users.skip_dup_email",
				slog.String("id", u.ID),
				slog.String("email_hash", logging.EventID(strings.ToLower(strings.TrimSpace(u.Email)))),
			)
			skippedDup++
			continue
		}
		employeeIDVal := nullableString(u.EmployeeID)
		if u.EmployeeID != "" {
			var empExists bool
			if err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM employees WHERE id = $1)`, u.EmployeeID).Scan(&empExists); err != nil {
				return fmt.Errorf("users seed: check employee_id for user %s: %w", u.ID, err)
			}
			if !empExists {
				employeeIDVal = nil
			}
		}
		tenantVal := any(u.TenantID)
		if u.TenantID == "" {
			tenantVal = nil
		}
		stmt := upsertQ
		if isInsertOnlyRecord(r) {
			stmt = insertOnlyQ
		}
		_, err = db.Exec(
			ctx,
			stmt,
			u.ID,
			tenantVal,
			u.Email,
			nullableString(u.PasswordHash),
			u.FullName,
			u.Status,
			nullableString(u.DefaultTenantID),
			nullableString(u.DefaultCompanyID),
			u.OnboardingCompleted,
			u.IsVerified,
			employeeIDVal,
			nullableString(u.Position),
			nullableString(u.DepartmentName),
			nullableString(u.EmployeeNumber),
			nullableString(u.BadgeID),
			nullableString(u.Barcode),
			u.HireDate,
			nullableString(u.Mobile),
			nullableJSON(u.CurrentSession),
			u.CreatedAt,
			u.UpdatedAt,
			nullableString(u.AvatarURL),
			u.LinearBitsMember,
		)
		if err != nil {
			return fmt.Errorf("users seed: upsert user %s: %w", u.ID, err)
		}
		upserted++
		uctx := logging.WithOperation(ctx, "seed", "users")
		logging.InfraEvent(
			uctx, slog.LevelInfo, "seed.users.upserted",
			slog.String("id", u.ID),
			slog.String("email_hash", logging.EventID(strings.ToLower(strings.TrimSpace(u.Email)))),
		)
	}

	uctx := logging.WithOperation(ctx, "seed", "users")
	logging.InfraEvent(
		uctx, slog.LevelInfo, "seed.users.complete",
		slog.Int("upserted", upserted),
		slog.Int("skipped_dup", skippedDup),
		slog.Int("total_input", len(raw)),
	)
	return nil
}

// validateDeployGradePasswords enforces credential rules for hosted / staging / prod runs.
// Those runs seed the same accounts as development, but never with a built-in
// default password: SEED_DEV_USER_PASSWORD supplies the password for every row, and
// without it each non-demo row must carry a strong password in users.json.
// It is a no-op when SecretsRequired is false.
func validateDeployGradePasswords(raw []map[string]any, overrideDemo, overrideDevPassword string) error {
	if !SecretsRequired() {
		return nil
	}
	if overrideDevPassword != "" {
		if err := validation.PasswordStrength(overrideDevPassword); err != nil {
			return fmt.Errorf(
				"SEED_DEV_USER_PASSWORD does not meet deploy-grade strength requirements: %w",
				err,
			)
		}
	} else {
		// Validate password strength on the full raw (pre-dedup) slice so that weaker-password
		// duplicates that were dropped during deduplication are not silently skipped.
		for i, r := range raw {
			seedRole := strings.ToLower(strings.TrimSpace(strVal(r["seed_role"])))
			if seedRole == "tenant_demo" || isLinearBitsMemberRecord(r) {
				continue
			}
			pw := strVal(r["password"])
			if pw == "" || pw == "REPLACE_ME" {
				return fmt.Errorf(
					"users seed: user %q (index %d): set SEED_DEV_USER_PASSWORD, or a password in users.json, for deploy-grade seeding (non-demo users)",
					strVal(r["id"]),
					i,
				)
			}
			if err := validation.PasswordStrength(pw); err != nil {
				return fmt.Errorf(
					"users seed: user %q (index %d): deploy-grade password in users.json: %w",
					strVal(r["id"]),
					i,
					err,
				)
			}
		}
	}
	if hasTenantDemoSeedUser(raw) {
		switch {
		case overrideDemo != "":
			if err := validation.PasswordStrength(overrideDemo); err != nil {
				return fmt.Errorf("SEED_DEMO_USER_PASSWORD does not meet deploy-grade strength requirements: %w", err)
			}
		case overrideDevPassword == "":
			return fmt.Errorf(
				"SEED_DEMO_USER_PASSWORD or SEED_DEV_USER_PASSWORD must be set when deploy-grade seeding includes seed_role=tenant_demo",
			)
		}
	}
	return nil
}
