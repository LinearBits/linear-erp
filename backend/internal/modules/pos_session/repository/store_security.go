package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	platformdb "github.com/LinearBits/linear-erp/internal/platform/db"
)

func (s *Store) TenantSecurityKey(tenantID string) string {
	return fmt.Sprintf("pos:tenant-security:%s", tenantID)
}

// LoadTenantSecurity loads the tenant security config. Redis cache is tried
// first; on a miss, Postgres is queried and the result is cached.
// A missing row returns the default config. A database or CIDR decode error
// is returned so callers fail closed instead of dropping restrictions.
func (s *Store) LoadTenantSecurity(ctx context.Context, tenantID string) (types.TenantSecurityConfig, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.Db)
	defaults := types.DefaultTenantSecurityConfig(tenantID)

	if s.Rdb != nil {
		raw, err := s.Rdb.Get(ctx, s.TenantSecurityKey(tenantID)).Bytes()
		if err == nil {
			var cfg types.TenantSecurityConfig
			if json.Unmarshal(raw, &cfg) == nil {
				return cfg, nil
			}
		}
	}

	const q = `SELECT pairing_mode, device_ttl_days, allowed_cidrs,
		fingerprint_required, updated_at, COALESCE(updated_by, '')
		FROM pos_tenant_security WHERE tenant_id = $1`
	var cfg types.TenantSecurityConfig
	var cidrsRaw []byte
	cfg.TenantID = tenantID
	err := s.Db.QueryRow(ctx, q, tenantID).Scan(
		&cfg.PairingMode, &cfg.DeviceTTLDays, &cidrsRaw,
		&cfg.FingerprintRequired, &cfg.UpdatedAt, &cfg.UpdatedBy,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return defaults, nil
	}
	if err != nil {
		return types.TenantSecurityConfig{}, fmt.Errorf("pos: load tenant security: %w", err)
	}
	if len(cidrsRaw) > 0 {
		if err := json.Unmarshal(cidrsRaw, &cfg.AllowedCIDRs); err != nil {
			return types.TenantSecurityConfig{}, fmt.Errorf("pos: decode allowed_cidrs: %w", err)
		}
	}
	if b, err := json.Marshal(cfg); err == nil && s.Rdb != nil {
		_ = s.Rdb.Set(ctx, s.TenantSecurityKey(tenantID), b, 5*time.Minute).Err()
	}
	return cfg, nil
}

// SaveTenantSecurity persists tenant security config to Postgres and invalidates
// the Redis cache.
func (s *Store) SaveTenantSecurity(ctx context.Context, cfg types.TenantSecurityConfig) error {
	cidrsJSON, err := json.Marshal(cfg.AllowedCIDRs)
	if err != nil {
		return fmt.Errorf("pos: encode allowed_cidrs: %w", err)
	}
	if cidrsJSON == nil {
		cidrsJSON = []byte("[]")
	}

	const q = `INSERT INTO pos_tenant_security
		(tenant_id, pairing_mode, device_ttl_days, allowed_cidrs,
		 fingerprint_required, updated_at, updated_by)
		VALUES ($1, $2, $3, $4, $5, NOW(), $6)
		ON CONFLICT (tenant_id) DO UPDATE SET
			pairing_mode         = EXCLUDED.pairing_mode,
			device_ttl_days      = EXCLUDED.device_ttl_days,
			allowed_cidrs        = EXCLUDED.allowed_cidrs,
			fingerprint_required = EXCLUDED.fingerprint_required,
			updated_at           = NOW(),
			updated_by           = EXCLUDED.updated_by`

	var querier platformdb.DBTX = s.Db
	if tx := platformdb.TxFromContext(ctx); tx != nil {
		querier = tx
	}
	if _, err := querier.Exec(
		ctx, q,
		cfg.TenantID,
		string(cfg.PairingMode),
		cfg.DeviceTTLDays,
		cidrsJSON,
		cfg.FingerprintRequired,
		cfg.UpdatedBy,
	); err != nil {
		return fmt.Errorf("pos: save tenant security: %w", err)
	}

	s.InvalidateTenantSecurity(ctx, cfg.TenantID)
	return nil
}

// InvalidateTenantSecurity drops the cached config. A transactional save
// calls it again after commit: a read between the save's own invalidation
// and the commit cached the old config for the cache's lifetime.
func (s *Store) InvalidateTenantSecurity(ctx context.Context, tenantID string) {
	if s.Rdb != nil {
		_ = s.Rdb.Del(ctx, s.TenantSecurityKey(tenantID)).Err()
	}
}
