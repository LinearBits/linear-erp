package repository

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	systemtypes "github.com/LinearBits/linear-erp/internal/modules/system/types"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/store"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"go.opentelemetry.io/otel/attribute"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

type PostgresRepository struct {
	postgres.RepoBase
}

func NewRepository(pool db.Pool) *PostgresRepository {
	return &PostgresRepository{
		RepoBase: postgres.RepoBase{Pool: pool},
	}
}

func (r *PostgresRepository) AuditLogs() store.Repository[systemtypes.AuditLog] {
	return postgres.NewBaseRepository[systemtypes.AuditLog](r.Pool, "audit_logs")
}

func (r *PostgresRepository) Settings() store.Repository[systemtypes.SystemSettings] {
	return postgres.NewBaseRepository[systemtypes.SystemSettings](r.Pool, "system_settings")
}

func (r *PostgresRepository) Tenants() store.Repository[systemtypes.Tenant] {
	return postgres.NewBaseRepository[systemtypes.Tenant](r.Pool, "tenants")
}

func (r *PostgresRepository) Companies() store.Repository[systemtypes.Company] {
	return postgres.NewBaseRepository[systemtypes.Company](r.Pool, "companies")
}

func (r *PostgresRepository) GetTenantByHosts(ctx context.Context, hosts []string) (*systemtypes.Tenant, error) {
	ctx = r.ReadCtx(ctx)
	ctx, span := observability.StartSpan(ctx, "db.GetTenantByHost")
	span.SetAttributes(attribute.String("db.entity", "Tenant"), attribute.String("db.operation", "GetTenantByHost"))
	defer span.End()

	for _, candidate := range hosts {
		host := strings.TrimSpace(strings.ToLower(candidate))
		if host == "" {
			continue
		}
		var raw []byte
		err := r.Querier(ctx).QueryRow(ctx, "SELECT row_to_json(t) FROM tenants t WHERE lower(host) = $1 AND deleted_at IS NULL LIMIT 1", host).Scan(&raw)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			logging.LogErrorEvent(ctx, "db.system.get_tenant_by_host.failed", err)
			return nil, err
		}
		var t systemtypes.Tenant
		if err := json.Unmarshal(raw, &t); err != nil {
			return nil, err
		}
		return &t, nil
	}
	return nil, nil
}

func (r *PostgresRepository) GetSettings(ctx context.Context, tenantID, companyID, category string) ([]systemtypes.SystemSettings, error) {
	ctx = r.ReadCtx(ctx)
	if tenantID == "" || companyID == "" || category == "" {
		return nil, errors.New("tenantID, companyID and category are required")
	}
	ctx, span := observability.StartSpan(ctx, "db.GetSettings")
	span.SetAttributes(attribute.String("db.entity", "SystemSetting"), attribute.String("db.operation", "GetSettings"))
	defer span.End()
	rows, err := r.Querier(ctx).Query(ctx, "SELECT row_to_json(t) FROM system_settings t WHERE tenant_id = $1 AND company_id = $2 AND category = $3 AND deleted_at IS NULL ORDER BY setting_key LIMIT 500", tenantID, companyID, category)
	if err != nil {
		logging.LogErrorEvent(ctx, "db.system.get_settings.failed", err)
		return nil, err
	}
	defer rows.Close()
	out := []systemtypes.SystemSettings{}
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var s systemtypes.SystemSettings
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) SetSetting(ctx context.Context, setting *systemtypes.SystemSettings) error {
	if setting == nil {
		return errors.New("setting must not be nil")
	}
	if strings.TrimSpace(setting.Category) == "" || strings.TrimSpace(setting.Key) == "" || !json.Valid(setting.Value) {
		return apperr.Validation("category, setting_key and valid setting_value are required")
	}
	ctx, span := observability.StartSpan(ctx, "db.SetSetting")
	span.SetAttributes(attribute.String("db.entity", "SystemSetting"), attribute.String("db.operation", "SetSetting"))
	defer span.End()
	raw, err := json.Marshal(setting)
	if err != nil {
		return err
	}
	tag, err := r.Querier(ctx).Exec(ctx, `
		INSERT INTO system_settings (id, tenant_id, company_id, category, setting_key, setting_value, raw_payload)
		VALUES ($1,$2,$3,$4,$5,$6::jsonb,$7::jsonb)
		ON CONFLICT (id) DO UPDATE SET
			setting_value = EXCLUDED.setting_value,
			raw_payload = EXCLUDED.raw_payload,
			updated_at = NOW()
		WHERE system_settings.tenant_id IS NOT DISTINCT FROM EXCLUDED.tenant_id
			AND system_settings.company_id IS NOT DISTINCT FROM EXCLUDED.company_id
			AND system_settings.category IS NOT DISTINCT FROM EXCLUDED.category
			AND system_settings.setting_key = EXCLUDED.setting_key
			AND system_settings.deleted_at IS NULL`,
		setting.ID, conv.NullIfEmpty(setting.TenantID), conv.NullIfEmpty(setting.CompanyID),
		setting.Category, setting.Key, string(setting.Value), string(raw))
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return apperr.Conflict("an active setting with this category and key already exists in this scope")
		}
		logging.LogErrorEvent(ctx, "db.system.set_setting.failed", err)
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.Conflict("a setting with this id has a different key or scope, or was deleted")
	}
	return nil
}

func (r *PostgresRepository) GetUnreadNotifications(ctx context.Context, tenantID, companyID, userID string, limit int32) ([]systemtypes.Notification, error) {
	ctx = r.ReadCtx(ctx)
	ctx, span := observability.StartSpan(ctx, "db.GetUnreadNotifications")
	span.SetAttributes(attribute.String("db.entity", "Notification"), attribute.String("db.operation", "GetUnreadNotifications"))
	defer span.End()
	rows, err := r.Querier(ctx).Query(ctx, "SELECT row_to_json(t) FROM notifications t WHERE tenant_id=$1 AND company_id=$2 AND auth_user_id=$3 AND is_read=false AND deleted_at IS NULL ORDER BY created_at DESC LIMIT $4", tenantID, companyID, userID, limit)
	if err != nil {
		logging.LogErrorEvent(ctx, "db.system.get_unread_notifications.failed", err)
		return nil, err
	}
	defer rows.Close()
	out := []systemtypes.Notification{}
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var n systemtypes.Notification
		if err := json.Unmarshal(raw, &n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}
