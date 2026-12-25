package seed

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/validation"
)

const (
	platformUsernameEnv = "PLATFORM_USERNAME"
	platformPasswordEnv = "PLATFORM_PASSWORD"
)

// PlatformOperatorCredentials is the env-configured platform admin login.
type PlatformOperatorCredentials struct {
	Email    string
	Password string
}

// ResolvePlatformOperatorCredentials reads PLATFORM_USERNAME and PLATFORM_PASSWORD.
// Both empty is a no-op. One set without the other is a configuration error.
func ResolvePlatformOperatorCredentials() (PlatformOperatorCredentials, error) {
	email := normalizeEmail(os.Getenv(platformUsernameEnv))
	password := strings.TrimSpace(os.Getenv(platformPasswordEnv))
	if email == "" && password == "" {
		return PlatformOperatorCredentials{}, nil
	}
	if email == "" || password == "" {
		return PlatformOperatorCredentials{}, fmt.Errorf(
			"%s and %s must be set together",
			platformUsernameEnv,
			platformPasswordEnv,
		)
	}
	if !validation.EmailRegexp.MatchString(email) {
		return PlatformOperatorCredentials{}, fmt.Errorf("%s is not a valid email", platformUsernameEnv)
	}
	if err := validation.PasswordStrength(password); err != nil {
		return PlatformOperatorCredentials{}, fmt.Errorf("%s: %w", platformPasswordEnv, err)
	}
	return PlatformOperatorCredentials{Email: email, Password: password}, nil
}

// applyPlatformOperatorEnvToRecords overlays PLATFORM_* onto existing
// platform_bootstrap seed rows so a seed run uses the same login as boot.
func applyPlatformOperatorEnvToRecords(raw []map[string]any) error {
	creds, err := ResolvePlatformOperatorCredentials()
	if err != nil {
		return err
	}
	if creds.Email == "" {
		return nil
	}
	for _, r := range raw {
		if !strings.EqualFold(strings.TrimSpace(strVal(r["seed_role"])), "platform_bootstrap") {
			continue
		}
		r["email"] = creds.Email
		r["password"] = creds.Password
	}
	return nil
}

// EnsurePlatformOperator upserts the unscoped platform_admin user from
// PLATFORM_USERNAME / PLATFORM_PASSWORD. No-op when both env vars are empty.
func EnsurePlatformOperator(ctx context.Context, db *pgxpool.Pool) error {
	if db == nil {
		return fmt.Errorf("platform operator: database is required")
	}
	creds, err := ResolvePlatformOperatorCredentials()
	if err != nil {
		return err
	}
	if creds.Email == "" {
		return nil
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(creds.Password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("platform operator: hash password: %w", err)
	}

	tx, err := db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("platform operator: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := RequireRLSBypassRole(ctx, tx); err != nil {
		return fmt.Errorf("platform operator: %w", err)
	}

	now := time.Now().UTC()
	userID, created, err := upsertPlatformOperatorUser(ctx, tx, creds.Email, string(hash), now)
	if err != nil {
		return err
	}
	if err := upsertPlatformOperatorRole(ctx, tx, userID, creds.Email, now); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("platform operator: commit: %w", err)
	}

	lctx := logging.WithOperation(ctx, "seed", "platform_operator")
	event := "seed.platform_operator.updated"
	if created {
		event = "seed.platform_operator.created"
	}
	logging.InfraEvent(
		lctx, slog.LevelInfo, event,
		slog.String("email_hash", logging.EventID(creds.Email)),
	)
	return nil
}

func upsertPlatformOperatorUser(
	ctx context.Context,
	tx pgx.Tx,
	email, passwordHash string,
	now time.Time,
) (string, bool, error) {
	// The account found must be the operator's own: one outside every tenant
	// that is already a platform admin (or has no role yet). Any other account
	// with this email belongs to someone else, a workspace user or a signup;
	// taking it over would hand its signed-in owner the operator role and pull
	// a workspace user out of their workspace.
	var existingID string
	var operatorOwned bool
	err := tx.QueryRow(ctx, `
		SELECT u.id, u.tenant_id IS NULL AND NOT EXISTS (
			SELECT 1 FROM user_roles r
			WHERE r.member_id = u.id AND r.deleted_at IS NULL
			  AND (r.tenant_id IS NOT NULL OR r.company_id IS NOT NULL OR r.role_type <> 'platform_admin'))
		FROM workspace_members u WHERE lower(u.email) = $1
		ORDER BY (u.tenant_id IS NULL) DESC LIMIT 1`, email).Scan(&existingID, &operatorOwned)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", false, fmt.Errorf("platform operator: lookup user: %w", err)
	}
	if existingID != "" && !operatorOwned {
		return "", false, errors.New("platform operator: PLATFORM_USERNAME is the email of an existing account that is not the platform operator; choose another email")
	}
	if existingID != "" {
		_, err = tx.Exec(ctx, `
			UPDATE workspace_members
			SET password_hash = $2,
			    full_name = COALESCE(NULLIF(full_name, ''), 'Platform Admin'),
			    status = 'active',
			    is_active = true,
			    deleted_at = NULL,
			    tenant_id = NULL,
			    updated_at = $3
			WHERE id = $1
		`, existingID, passwordHash, now)
		if err != nil {
			return "", false, fmt.Errorf("platform operator: update user: %w", err)
		}
		return existingID, false, nil
	}

	userID := uuid.NewSHA1(uuid.NameSpaceOID, []byte("linearbits.platform_operator.user:"+email)).String()
	_, err = tx.Exec(ctx, `
		INSERT INTO workspace_members (
			id, tenant_id, email, password_hash, full_name,
			status, created_at, updated_at
		) VALUES (
			$1, NULL, $2, $3, 'Platform Admin',
			'active', $4, $4
		)
	`, userID, email, passwordHash, now)
	if err != nil {
		return "", false, fmt.Errorf("platform operator: insert user: %w", err)
	}
	return userID, true, nil
}

func upsertPlatformOperatorRole(ctx context.Context, tx pgx.Tx, userID, email string, now time.Time) error {
	var roleID string
	err := tx.QueryRow(ctx, `
		SELECT id
		FROM user_roles
		WHERE member_id = $1
		  AND tenant_id IS NULL
		  AND company_id IS NULL
		  AND deleted_at IS NULL
		LIMIT 1
	`, userID).Scan(&roleID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("platform operator: lookup role: %w", err)
	}
	if roleID != "" {
		_, err = tx.Exec(ctx, `
			UPDATE user_roles
			SET role_type = 'platform_admin',
			    is_active = true,
			    is_default = true,
			    status = 'active',
			    updated_at = $2
			WHERE id = $1
		`, roleID, now)
		if err != nil {
			return fmt.Errorf("platform operator: update role: %w", err)
		}
		return nil
	}

	roleID = uuid.NewSHA1(uuid.NameSpaceOID, []byte("linearbits.platform_operator.role:"+email)).String()
	_, err = tx.Exec(ctx, `
		INSERT INTO user_roles (
			id, member_id, tenant_id, company_id, role_type,
			is_default, is_active, status, created_at, updated_at
		) VALUES (
			$1, $2, NULL, NULL, 'platform_admin',
			true, true, 'active', $3, $3
		)
		-- The id is derived from the email, so the operator's role row may
		-- already exist soft-deleted (the lookup above skips it), or another
		-- replica booting at the same moment may have just inserted it. Either
		-- way it is brought back as the active operator role instead of failing
		-- the boot on a duplicate key.
		ON CONFLICT (id) DO UPDATE SET
			member_id = EXCLUDED.member_id,
			role_type = 'platform_admin',
			is_default = true,
			is_active = true,
			status = 'active',
			deleted_at = NULL,
			updated_at = EXCLUDED.updated_at
		WHERE user_roles.tenant_id IS NULL AND user_roles.company_id IS NULL
	`, roleID, userID, now)
	if err != nil {
		return fmt.Errorf("platform operator: insert role: %w", err)
	}
	return nil
}
