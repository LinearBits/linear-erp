package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	platformdb "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

const (
	MaxAttemptsBeforeLk = 5
	// PINAttemptWindow is how long a user's PIN attempt count lasts.
	PINAttemptWindow = time.Hour
	// A user's PIN lockouts escalate: the first locks for FirstPINLockout, a
	// second before PINLockoutWindow has passed since the previous lock ended
	// for SecondPINLockout, any further one for PINLockoutWindow.
	FirstPINLockout  = 15 * time.Minute
	SecondPINLockout = time.Hour
	PINLockoutWindow = 24 * time.Hour
)

// Store wraps the persistence layer for the POS session module: Postgres is
// the source of truth, Redis (when configured) caches devices and holds PIN
// attempt counters. DeviceTTL is how long a cached device record lives.
type Store struct {
	Rdb       *redis.Client
	Db        platformdb.Pool
	DeviceTTL time.Duration
	// Staff resolves HR's till staff (hr.till_staff) for one call: the
	// employee records cashiers sign in with. Nil, or ok false (HR not
	// available to the tenant), means nobody can sign in with a PIN or badge.
	Staff TillStaffSource
}

// TillStaffSource resolves HR's till staff port for one call; ok is false
// when HR is not available to the tenant in ctx.
type TillStaffSource func(ctx context.Context) (port plugincaps.HRTillStaffPort, ok bool, err error)

// tillStaff returns the till staff HR lists for q, or none when HR is not
// available.
func (s *Store) tillStaff(ctx context.Context, q plugincaps.TillStaffQuery) ([]plugincaps.TillStaffRecord, error) {
	if s.Staff == nil {
		return nil, nil
	}
	staff, ok, err := s.Staff(ctx)
	if err != nil || !ok {
		return nil, err
	}
	return staff.TillStaff(ctx, q)
}

// RecordSignIn notes on the staff record that the person signed in just now.
func (s *Store) RecordSignIn(ctx context.Context, tenantID, employeeID string) error {
	if s.Staff == nil {
		return nil
	}
	staff, ok, err := s.Staff(ctx)
	if err != nil || !ok {
		return err
	}
	return staff.RecordTillSignIn(ctx, tenantID, employeeID)
}

// tillStaffRecordsetSQL turns the HR rows (a JSON array, as tillStaff returns
// them) into e, the employees relation the till SQL reads.
const tillStaffRecordsetSQL = `jsonb_to_recordset(%s::jsonb) AS e(
		id text, user_id text, tenant_id text, company_id text, full_name text,
		pos_role text, pos_pin_hash text, badge_id text, employment_status text,
		allowed_warehouse_ids text[], allowed_register_ids text[], deleted_at timestamptz, till_warehouse_id text)`

type tillStaffRow struct {
	plugincaps.TillStaffRecord
	TillWarehouseID *string `json:"till_warehouse_id"`
}

// staffAtTill is the staff as the till in warehouseID reads them; nil asks for
// no till in particular.
func staffAtTill(staff []plugincaps.TillStaffRecord, warehouseID *string) []tillStaffRow {
	rows := make([]tillStaffRow, len(staff))
	for i, rec := range staff {
		rows[i] = tillStaffRow{TillStaffRecord: rec, TillWarehouseID: warehouseID}
	}
	return rows
}

func NewStore(rdb *redis.Client, db platformdb.Pool, deviceTTL time.Duration) *Store {
	return &Store{Rdb: rdb, Db: db, DeviceTTL: deviceTTL}
}

// ── Key helpers ──────────────────────────────────────────────────────

func (s *Store) DeviceKey(tenantID, deviceID string) string {
	return fmt.Sprintf("pos:device:%s:%s", tenantID, deviceID)
}

// PIN attempts and lockouts are counted per user across every device: a
// guesser with several linked tills shares one budget.
func (s *Store) LockoutKey(tenantID, userID string) string {
	return fmt.Sprintf("pos:pin:lockout:%s:%s", tenantID, userID)
}

func (s *Store) AttemptsKey(tenantID, userID string) string {
	return fmt.Sprintf("pos:pin:attempts:%s:%s", tenantID, userID)
}

func (s *Store) LockoutsKey(tenantID, userID string) string {
	return fmt.Sprintf("pos:pin:lockouts:%s:%s", tenantID, userID)
}

// ── Rate-limit counters ───────────────────────────────────────────────

// countInWindowScript counts one event on a fixed-window counter and sets the
// window's expiry in the same step. As INCR then EXPIRE, a request cancelled
// between the two left a counter that never expired, and the limiter reading
// it (PIN lockout, pairing-code generation, pairing claims) stayed tripped for
// good. A counter already left without an expiry gets one here.
var countInWindowScript = redis.NewScript(`
local count = redis.call('INCR', KEYS[1])
if count == 1 or redis.call('PTTL', KEYS[1]) < 0 then
	redis.call('PEXPIRE', KEYS[1], ARGV[1])
end
return count
`)

func countInWindow(ctx context.Context, rdb *redis.Client, key string, window time.Duration) (int64, error) {
	return countInWindowScript.Run(ctx, rdb, []string{key}, window.Milliseconds()).Int64()
}

// ── PIN helpers ───────────────────────────────────────────────────────

// VerifyPIN compares a PIN against a stored bcrypt hash.
func VerifyPIN(stored, pin string) bool {
	if stored == "" || pin == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(stored), []byte(pin)) == nil
}

// LoadTenantHost returns the host field for the given tenant, or an empty
// string if the tenant is not found. The result is
// used to derive the tenant slug returned to the POS terminal during pairing.
func (s *Store) LoadTenantHost(ctx context.Context, tenantID string) string {
	ctx = postgres.ReadQueryCtx(ctx, s.Db)
	if strings.TrimSpace(tenantID) == "" {
		return ""
	}
	var host string
	if err := s.Db.QueryRow(
		ctx,
		"SELECT COALESCE(host, '') FROM tenants WHERE id = $1 AND deleted_at IS NULL LIMIT 1",
		tenantID,
	).Scan(&host); err != nil {
		return ""
	}
	return host
}

// ── SQL helpers ───────────────────────────────────────────────────────

// NullableStr returns nil when s is empty, otherwise a pointer to s.
// Used to map empty strings → NULL for NULLABLE Postgres columns.
func NullableStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
