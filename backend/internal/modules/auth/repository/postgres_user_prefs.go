package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const userPreferencesSelectCols = `id, tenant_id, user_id, theme_preferences, layout_settings, table_columns, page_visits, view_preferences, app_settings, notification_preferences, security_settings, profile_settings, current_session, pos_config, created_at, updated_at, created_by_id, created_by, is_sample, version, deleted_at`

func coalesceRawJSON(raw json.RawMessage) json.RawMessage {
	b := bytes.TrimSpace(raw)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		return json.RawMessage(`{}`)
	}
	return raw
}

func scanUserPreferences(row pgx.Row) (*types.UserPreferences, error) {
	var p types.UserPreferences
	var createdByID, createdBy pgtype.Text
	err := row.Scan(
		&p.ID, &p.TenantID, &p.UserID,
		&p.ThemePreferences, &p.LayoutSettings, &p.TableColumns, &p.PageVisits,
		&p.ViewPreferences, &p.AppSettings, &p.NotificationPreferences,
		&p.SecuritySettings, &p.ProfileSettings, &p.CurrentSession, &p.PosConfig,
		&p.CreatedAt, &p.UpdatedAt,
		&createdByID, &createdBy,
		&p.IsSample, &p.Version, &p.DeletedAt,
	)
	if err != nil {
		return nil, err
	}
	if createdByID.Valid {
		p.CreatedByID = createdByID.String
	}
	if createdBy.Valid {
		p.CreatedBy = createdBy.String
	}
	return &p, nil
}

// preferenceColumn is one JSON column of user_preferences in patch order.
type preferenceColumn struct {
	name  string
	value *json.RawMessage
	// merge: the column is a key/value map merged top-level (patch keys
	// overwrite, a key set to null is deleted, other keys are kept). Otherwise
	// the patch replaces the column (security_settings, current_session,
	// pos_config are written whole by their owners).
	merge bool
}

func preferencePatchColumns(patch types.UserPreferencesPatch) []preferenceColumn {
	return []preferenceColumn{
		{name: "theme_preferences", value: patch.ThemePreferences, merge: true},
		{name: "layout_settings", value: patch.LayoutSettings, merge: true},
		{name: "table_columns", value: patch.TableColumns, merge: true},
		{name: "page_visits", value: patch.PageVisits, merge: true},
		{name: "view_preferences", value: patch.ViewPreferences, merge: true},
		{name: "app_settings", value: patch.AppSettings, merge: true},
		{name: "notification_preferences", value: patch.NotificationPreferences, merge: true},
		{name: "profile_settings", value: patch.ProfileSettings, merge: true},
		{name: "security_settings", value: patch.SecuritySettings},
		{name: "current_session", value: patch.CurrentSession},
		{name: "pos_config", value: patch.PosConfig},
	}
}

func isJSONNull(raw json.RawMessage) bool {
	b := bytes.TrimSpace(raw)
	return len(b) == 0 || bytes.Equal(b, []byte("null"))
}

// buildPreferencesUpsert renders one INSERT ... ON CONFLICT DO UPDATE that
// applies patch atomically: merged columns combine with the locked row's
// current value in SQL, so concurrent writers of different keys keep each
// other's keys. A merged column sent as JSON null resets it to {}.
func buildPreferencesUpsert(tenantID, userID string, patch types.UserPreferencesPatch, now time.Time) (string, []any, error) {
	args := []any{tenantID, userID, now}
	var cols, values, sets []string
	for _, c := range preferencePatchColumns(patch) {
		if c.value == nil {
			continue
		}
		cols = append(cols, c.name)
		switch {
		case !c.merge:
			args = append(args, coalesceRawJSON(*c.value))
			values = append(values, fmt.Sprintf("$%d::jsonb", len(args)))
			sets = append(sets, fmt.Sprintf("%[1]s = EXCLUDED.%[1]s", c.name))
		case isJSONNull(*c.value):
			values = append(values, "'{}'::jsonb")
			sets = append(sets, fmt.Sprintf("%s = '{}'::jsonb", c.name))
		default:
			if b := bytes.TrimSpace(*c.value); b[0] != '{' || !json.Valid(b) {
				return "", nil, apperr.Validation(c.name + " must be a JSON object")
			}
			args = append(args, *c.value)
			n := len(args)
			col := pgkit.LiteralSQL(c.name)
			idx := pgkit.LiteralSQL(strconv.Itoa(n))
			values = append(values, pgkit.FormatSQL(
				"COALESCE((SELECT jsonb_object_agg(key, value) FROM jsonb_each($%s::jsonb) WHERE value <> 'null'::jsonb), '{}'::jsonb)", idx).SQL())
			sets = append(sets, pgkit.FormatSQL(
				"%[1]s = (user_preferences.%[1]s - ARRAY(SELECT key FROM jsonb_each($%[2]s::jsonb) WHERE value = 'null'::jsonb)) || EXCLUDED.%[1]s",
				col, idx).SQL())
		}
	}
	colList, valueList := "", ""
	if len(cols) > 0 {
		colList = ", " + strings.Join(cols, ", ")
		valueList = ", " + strings.Join(values, ", ")
	}
	sets = append(sets, "updated_at = EXCLUDED.updated_at")
	q := `INSERT INTO user_preferences (tenant_id, user_id, updated_at` + colList + `)
	VALUES ($1, $2, $3` + valueList + `)
	ON CONFLICT (tenant_id, user_id) DO UPDATE SET ` + strings.Join(sets, ", ") + `
	RETURNING ` + userPreferencesSelectCols
	return q, args, nil
}

func (r *postgresUserRepository) GetUserPreferences(ctx context.Context, tenantID, userID string) (*types.UserPreferences, error) {
	// Sign-in is anonymous: without a tenant in scope row security hides
	// every preferences row, and the user would sign in without their saved
	// settings and past their authenticator. Scope the read to the tenant
	// asked for; the query selects only this user's row in it.
	if scope := tenant.FromContext(ctx); scope.TenantID == "" && !scope.IsSuperAdmin() {
		ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, UserID: userID})
	}
	ctx = postgres.ReadQueryCtx(ctx, r.db)
	q := `SELECT ` + userPreferencesSelectCols + ` FROM user_preferences WHERE tenant_id = $1 AND user_id = $2 AND deleted_at IS NULL`
	row := r.querier(ctx).QueryRow(ctx, q, tenantID, userID)

	p, err := scanUserPreferences(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("scan user preferences: %w", err)
	}
	return p, nil
}

func (r *postgresUserRepository) SeedUserPreferencesFromUser(ctx context.Context, tenantID, userID string, u *types.User) error {
	if u == nil {
		return nil
	}
	const q = `INSERT INTO user_preferences (
		tenant_id, user_id,
		theme_preferences, layout_settings, table_columns, page_visits,
		view_preferences, app_settings, notification_preferences,
		current_session, pos_config
	) VALUES (
		$1, $2,
		$3, $4, $5, $6,
		$7, $8, $9,
		$10, $11
	) ON CONFLICT (tenant_id, user_id) DO NOTHING`
	_, err := r.querier(ctx).Exec(
		ctx, q,
		tenantID, userID,
		coalesceRawJSON(u.ThemePreferences),
		coalesceRawJSON(u.LayoutSettings),
		coalesceRawJSON(u.TableColumns),
		coalesceRawJSON(u.PageVisits),
		coalesceRawJSON(u.ViewPreferences),
		coalesceRawJSON(u.AppSettings),
		coalesceRawJSON(u.NotificationPreferences),
		coalesceRawJSON(u.CurrentSession),
		coalesceRawJSON(u.PosConfig),
	)
	if err != nil {
		return fmt.Errorf("seed user preferences: %w", err)
	}
	return nil
}

// MergeUserPreferences applies patch in one upsert (see buildPreferencesUpsert).
//
// Pool statements run at REPEATABLE READ, so two writers of the same row racing
// each other (a POS session save and a layout save on one boot) make one fail
// with a serialization error and PATCH /auth/me answer 500. The upsert is
// idempotent, so it is retried here. Inside a caller's transaction that
// transaction is already aborted, so its owner retries instead.
func (r *postgresUserRepository) MergeUserPreferences(
	ctx context.Context,
	tenantID, userID string,
	patch types.UserPreferencesPatch,
) (*types.UserPreferences, error) {
	attempt := func() (*types.UserPreferences, error) {
		q, args, err := buildPreferencesUpsert(tenantID, userID, patch, time.Now())
		if err != nil {
			return nil, err
		}
		return scanUserPreferences(r.querier(ctx).QueryRow(ctx, q, args...))
	}

	if db.TxFromContext(ctx) != nil {
		out, err := attempt()
		if err != nil {
			return nil, fmt.Errorf("merge user preferences: %w", err)
		}
		return out, nil
	}

	var out *types.UserPreferences
	if err := postgres.RetryOnSerializationFailure(ctx, func() error {
		merged, err := attempt()
		if err != nil {
			return err
		}
		out = merged
		return nil
	}); err != nil {
		return nil, fmt.Errorf("merge user preferences: %w", err)
	}
	return out, nil
}
