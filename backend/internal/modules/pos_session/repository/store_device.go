package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	platformdb "github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
)

var ErrDeviceLimitReached = errors.New("maximum active devices reached for register")

// ── Device persistence ───────────────────────────────────────────────
//
// Postgres (pos_devices) is the only device store; Redis holds a read-through
// cache of active rows.

// SaveDevice upserts the device record to Postgres and warms Redis for
// autocommit writes. Transactional callers warm it after commit. A revoked
// device is left as it is: a login or verify that loaded it just before the
// unbind must not write it back as active.
func (s *Store) SaveDevice(ctx context.Context, rec types.DeviceRecord) error {
	var querier platformdb.DBTX = s.Db
	tx := platformdb.TxFromContext(ctx)
	if tx != nil {
		querier = tx
	}
	const q = `INSERT INTO pos_devices
			(id, tenant_id, company_id, register_id, site_id, label,
			 status, bound_by, bound_at, last_seen_at, fingerprint_hash,
			 created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,NOW(),NOW())
		ON CONFLICT (id) DO UPDATE SET
			status           = EXCLUDED.status,
			label            = EXCLUDED.label,
			last_seen_at     = EXCLUDED.last_seen_at,
			fingerprint_hash = COALESCE(EXCLUDED.fingerprint_hash, pos_devices.fingerprint_hash),
			updated_at       = NOW()
		WHERE pos_devices.status <> 'revoked'`
	var lastSeen *time.Time
	if !rec.LastSeenAt.IsZero() {
		lastSeen = &rec.LastSeenAt
	}
	tag, err := querier.Exec(
		ctx, q,
		rec.ID, rec.TenantID, NullableStr(rec.CompanyID), rec.RegisterID,
		NullableStr(rec.SiteID), NullableStr(rec.Label),
		rec.Status, NullableStr(rec.BoundBy), rec.BoundAt, lastSeen,
		NullableStr(rec.FingerprintHash),
	)
	if err != nil {
		return fmt.Errorf("pos: persist device to postgres: %w", err)
	}
	if tx == nil && tag.RowsAffected() > 0 {
		s.warmDeviceRedis(ctx, rec.TenantID, &rec)
	}
	return nil
}

// CreateDeviceWithLimit serializes the capacity check and insert per register.
func (s *Store) CreateDeviceWithLimit(ctx context.Context, rec types.DeviceRecord, limit int) error {
	if limit <= 0 || rec.TenantID == "" || rec.RegisterID == "" {
		return fmt.Errorf("pos: invalid device capacity request")
	}
	tx := platformdb.TxFromContext(ctx)
	owned := tx == nil
	if owned {
		var err error
		tx, err = s.Db.Begin(ctx)
		if err != nil {
			return fmt.Errorf("pos: begin device bind: %w", err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "pos:register:"+rec.TenantID+":"+rec.RegisterID); err != nil {
		return fmt.Errorf("pos: lock register device capacity: %w", err)
	}
	// At repeatable read the lock alone does not reveal a device bound after
	// this transaction's snapshot: with the register row written, the later of
	// two concurrent binds fails to serialize, and its retry counts the first.
	if _, err := tx.Exec(ctx, `UPDATE registers SET updated_at = updated_at WHERE id = $1 AND tenant_id::text = $2`, rec.RegisterID, rec.TenantID); err != nil {
		return fmt.Errorf("pos: lock register for device bind: %w", err)
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM pos_devices WHERE tenant_id = $1 AND register_id = $2 AND status = 'active'`, rec.TenantID, rec.RegisterID).Scan(&count); err != nil {
		return fmt.Errorf("pos: count devices for register: %w", err)
	}
	if count >= limit {
		return ErrDeviceLimitReached
	}
	if err := s.SaveDevice(platformdb.ContextWithTx(ctx, tx), rec); err != nil {
		return err
	}
	if !owned {
		return nil
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("pos: commit device bind: %w", err)
	}
	s.warmDeviceRedis(ctx, rec.TenantID, &rec)
	return nil
}

// BindDeviceFingerprint stores hash as the active device's fingerprint unless
// it already has one, and returns the fingerprint the device holds afterwards
// ("" when the device is not active). The first fingerprint presented wins:
// a request that loaded the device before another stored one cannot
// overwrite it.
func (s *Store) BindDeviceFingerprint(ctx context.Context, tenantID, deviceID, hash string) (string, error) {
	const q = `UPDATE pos_devices
		SET fingerprint_hash = COALESCE(NULLIF(fingerprint_hash, ''), $3), updated_at = NOW()
		WHERE id = $1 AND tenant_id = $2 AND status = 'active'
		RETURNING COALESCE(fingerprint_hash, '')`
	var querier platformdb.DBTX = s.Db
	if tx := platformdb.TxFromContext(ctx); tx != nil {
		querier = tx
	}
	var stored string
	err := querier.QueryRow(ctx, q, deviceID, tenantID, hash).Scan(&stored)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("pos: bind device fingerprint: %w", err)
	}
	s.deleteDeviceRedis(ctx, tenantID, deviceID)
	return stored, nil
}

// loadDeviceFromDB returns an active device row from Postgres, or nil when missing/revoked.
// When companyID is non-empty the row must belong to that company.
func (s *Store) loadDeviceFromDB(ctx context.Context, tenantID, companyID, deviceID string) (*types.DeviceRecord, error) {
	const q = `SELECT id, tenant_id, COALESCE(company_id,''), register_id,
			COALESCE(site_id,''), COALESCE(label,''), status,
			COALESCE(bound_by,''), bound_at, COALESCE(last_seen_at, '0001-01-01'),
			COALESCE(fingerprint_hash,'')
		FROM pos_devices
		WHERE id = $1 AND tenant_id = $2 AND status = 'active'
		  AND ($3 = '' OR company_id = $3)
		LIMIT 1`
	var rec types.DeviceRecord
	var lastSeen time.Time
	err := s.Db.QueryRow(ctx, q, deviceID, tenantID, companyID).Scan(
		&rec.ID, &rec.TenantID, &rec.CompanyID, &rec.RegisterID,
		&rec.SiteID, &rec.Label, &rec.Status,
		&rec.BoundBy, &rec.BoundAt, &lastSeen, &rec.FingerprintHash,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("pos: load device from postgres: %w", err)
	}
	if lastSeen.Year() > 1 {
		rec.LastSeenAt = lastSeen
	}
	return &rec, nil
}

func (s *Store) warmDeviceRedis(ctx context.Context, tenantID string, rec *types.DeviceRecord) {
	if s.Rdb == nil || rec == nil {
		return
	}
	if b, err := json.Marshal(rec); err == nil {
		_ = s.Rdb.Set(ctx, s.DeviceKey(tenantID, rec.ID), b, s.DeviceTTL).Err()
	}
}

func (s *Store) deleteDeviceRedis(ctx context.Context, tenantID, deviceID string) {
	if s.Rdb == nil {
		return
	}
	_ = s.Rdb.Del(ctx, s.DeviceKey(tenantID, deviceID)).Err()
}

// purgeOrphanedRedisDevices removes Redis device cache entries that are not
// active in Postgres (e.g. after manual DELETE FROM pos_devices).
func (s *Store) purgeOrphanedRedisDevices(ctx context.Context, tenantID string, active []types.DeviceRecord) error {
	if s.Rdb == nil {
		return nil
	}
	activeIDs := make(map[string]struct{}, len(active))
	for _, rec := range active {
		activeIDs[rec.ID] = struct{}{}
	}
	pattern := fmt.Sprintf("pos:device:%s:*", tenantID)
	var cursor uint64
	for {
		batch, next, err := s.Rdb.Scan(ctx, cursor, pattern, 128).Result()
		if err != nil {
			return err
		}
		for _, key := range batch {
			parts := strings.Split(key, ":")
			if len(parts) < 4 {
				continue
			}
			deviceID := parts[3]
			if _, ok := activeIDs[deviceID]; !ok {
				_ = s.Rdb.Del(ctx, key).Err()
			}
		}
		cursor = next
		if cursor == 0 {
			break
		}
	}
	return nil
}

// LoadDevice loads a device record. Postgres is the source of truth; Redis is
// a cache that is invalidated when Postgres has no active row.
func (s *Store) LoadDevice(ctx context.Context, tenantID, companyID, deviceID string) (*types.DeviceRecord, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.Db)
	rec, err := s.loadDeviceFromDB(ctx, tenantID, companyID, deviceID)
	if err != nil {
		return nil, err
	}
	if rec == nil {
		s.deleteDeviceRedis(ctx, tenantID, deviceID)
		return nil, nil
	}
	s.warmDeviceRedis(ctx, tenantID, rec)
	return rec, nil
}

// RevokeDeviceInDB soft-deletes the device record in Postgres (status='revoked')
// without mutating Redis yet, so transactional callers can commit before
// invalidating epochs and caches.
func (s *Store) RevokeDeviceInDB(ctx context.Context, tenantID, companyID, deviceID string) (string, error) {
	// Postgres soft-delete. When companyID is non-empty (company-scoped caller),
	// the device must belong to that company — prevents a company admin from
	// unbinding another company's terminal (IDOR).
	const q = `UPDATE pos_devices
		SET status = 'revoked', updated_at = NOW()
		WHERE id = $1 AND tenant_id = $2
		  AND ($3 = '' OR company_id = $3)
		RETURNING COALESCE(company_id, '')`
	var querier platformdb.DBTX = s.Db
	if tx := platformdb.TxFromContext(ctx); tx != nil {
		querier = tx
	}
	var deviceCompany string
	err := querier.QueryRow(ctx, q, deviceID, tenantID, companyID).Scan(&deviceCompany)
	if errors.Is(err, pgx.ErrNoRows) {
		// A miss here is a wrong-company IDOR attempt or an id that does
		// not exist in this tenant at all (an already-revoked device
		// still matches and re-affects the row, so this does not break
		// idempotent double-unbind). The caller must not be told the
		// revoke succeeded when nothing was actually touched.
		return "", apperr.NotFoundMsg("device not found")
	}
	if err != nil {
		return "", fmt.Errorf("pos: revoke device in postgres: %w", err)
	}
	return deviceCompany, nil
}

// InvalidateRevokedDevice bumps the device epoch so any outstanding device JWTs
// fail validation and removes the Redis cache entry. Call only after the DB
// revoke has committed.
func (s *Store) InvalidateRevokedDevice(ctx context.Context, tenantID, deviceID string) error {
	if err := s.BumpDeviceEpoch(ctx, deviceID); err != nil {
		return err
	}
	s.deleteDeviceRedis(ctx, tenantID, deviceID)
	return nil
}

// RevokeDevice soft-deletes the device record in Postgres (status='revoked'),
// bumps the device epoch so any outstanding device JWTs fail validation and
// removes the Redis cache entry. It returns the company the device belongs to.
func (s *Store) RevokeDevice(ctx context.Context, tenantID, companyID, deviceID string) (string, error) {
	deviceCompany, err := s.RevokeDeviceInDB(ctx, tenantID, companyID, deviceID)
	if err != nil {
		return "", err
	}
	if err := s.InvalidateRevokedDevice(ctx, tenantID, deviceID); err != nil {
		return "", err
	}
	return deviceCompany, nil
}

// LoadDevicesByTenant returns every active device for the tenant from
// Postgres. Caller may pass a non-empty companyID to filter results.
func (s *Store) LoadDevicesByTenant(ctx context.Context, tenantID, companyID string) ([]types.DeviceRecord, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.Db)
	results, err := s.loadDevicesByTenantFromDB(ctx, tenantID, companyID)
	if err != nil {
		return nil, err
	}
	// Drop stale Redis cache rows removed from Postgres (manual SQL deletes, etc.).
	_ = s.purgeOrphanedRedisDevices(ctx, tenantID, results)
	return results, nil
}

func (s *Store) loadDevicesByTenantFromDB(ctx context.Context, tenantID, companyID string) ([]types.DeviceRecord, error) {
	const base = `SELECT id, tenant_id, COALESCE(company_id,''), register_id,
			COALESCE(site_id,''), COALESCE(label,''), status,
			COALESCE(bound_by,''), bound_at, COALESCE(last_seen_at, '0001-01-01')
		FROM pos_devices
		WHERE tenant_id = $1 AND status = 'active'`

	return pagination.ScanCapped(0, func(limit, offset int32) ([]types.DeviceRecord, error) {
		var (
			rows pgx.Rows
			err  error
		)
		if companyID != "" {
			rows, err = s.Db.Query(ctx, base+" AND company_id = $2 ORDER BY bound_at DESC, id LIMIT $3 OFFSET $4", tenantID, companyID, limit, offset)
		} else {
			rows, err = s.Db.Query(ctx, base+" ORDER BY bound_at DESC, id LIMIT $2 OFFSET $3", tenantID, limit, offset)
		}
		if err != nil {
			return nil, fmt.Errorf("pos: list devices from postgres: %w", err)
		}
		defer rows.Close()

		var results []types.DeviceRecord
		for rows.Next() {
			var rec types.DeviceRecord
			var lastSeen time.Time
			if err := rows.Scan(
				&rec.ID, &rec.TenantID, &rec.CompanyID, &rec.RegisterID,
				&rec.SiteID, &rec.Label, &rec.Status,
				&rec.BoundBy, &rec.BoundAt, &lastSeen,
			); err != nil {
				return nil, err
			}
			if lastSeen.Year() > 1 {
				rec.LastSeenAt = lastSeen
			}
			results = append(results, rec)
		}
		return results, rows.Err()
	})
}

// LoadRegisterCompany returns the company that owns a live register, or nil
// when the register is missing, archived, or belongs to another tenant/company.
func (s *Store) LoadRegisterCompany(ctx context.Context, tenantID, companyID, registerID string) (string, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.Db)
	if s.Db == nil {
		return "", fmt.Errorf("pos: register lookup requires a database")
	}
	const q = `SELECT COALESCE(company_id, '')
		FROM registers
		WHERE id = $1
		  AND tenant_id::text = $2
		  AND company_id = $3
		  AND deleted_at IS NULL
		  AND NOT COALESCE(archived, false)
		LIMIT 1`
	var company string
	err := s.Db.QueryRow(ctx, q, registerID, tenantID, companyID).Scan(&company)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("pos: load register: %w", err)
	}
	return company, nil
}

// LoadRegisterLocation returns the register's warehouse_id and display name.
func (s *Store) LoadRegisterLocation(ctx context.Context, tenantID, companyID, registerID string) (warehouseID, registerName string, err error) {
	ctx = postgres.ReadQueryCtx(ctx, s.Db)
	if s.Db == nil || strings.TrimSpace(registerID) == "" {
		return "", "", nil
	}
	const q = `SELECT COALESCE(warehouse_id, ''), COALESCE(name, '')
		FROM registers
		WHERE id = $1
		  AND tenant_id::text = $2
		  AND company_id = $3
		  AND deleted_at IS NULL
		LIMIT 1`
	err = s.Db.QueryRow(ctx, q, registerID, tenantID, companyID).Scan(&warehouseID, &registerName)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", nil
	}
	if err != nil {
		return "", "", fmt.Errorf("pos: load register location: %w", err)
	}
	return strings.TrimSpace(warehouseID), strings.TrimSpace(registerName), nil
}
