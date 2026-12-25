package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	"github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// accountRoleInSQL is true when the person's account (u) holds, in e's company
// or tenant-wide, an assignment in force whose role (the custom role's base, or
// the role type) is one of roles. Roles are assigned per company on the account,
// so a cashier's HR record usually carries no pos_role; the account role counts
// at the till exactly as at password sign-in. Only an assignment in force
// counts: a scheduled one (valid_from ahead) does not.
func accountRoleInSQL(roles string) string {
	return `EXISTS (
			SELECT 1 FROM user_roles ur
			WHERE ur.member_id = u.id AND ur.tenant_id = u.tenant_id AND ur.deleted_at IS NULL
				AND COALESCE(ur.is_active, true)
				AND LOWER(COALESCE(NULLIF(ur.status, ''), 'active')) = 'active'
				AND (ur.valid_from IS NULL OR ur.valid_from <= NOW())
				AND (ur.expires_at IS NULL OR ur.expires_at > NOW())
				AND (COALESCE(ur.company_id, '') = '' OR ur.company_id = e.company_id)
				AND ` + roleReachesTillSQL + `
				AND LOWER(COALESCE(NULLIF(ur.base_role_type, ''), ur.role_type, '')) IN (` + roles + `)
		)`
}

// roleReachesTillSQL is true for an assignment that covers the branch of the
// till asking (e.till_warehouse_id, null when no till is asking): a role
// limited to other branches gives nothing here.
const roleReachesTillSQL = `(cardinality(ur.warehouse_ids) = 0 OR e.till_warehouse_id IS NULL
				OR e.till_warehouse_id = ANY(ur.warehouse_ids))`

// staffElsewhereSQL is true when every role in force the person's account (u)
// holds in e's company covers other branches only. The HR record's pos_role
// does not let such a person in either.
const staffElsewhereSQL = `COALESCE((
		SELECT NOT bool_or(` + roleReachesTillSQL + `) FROM user_roles ur
		WHERE ur.member_id = u.id AND ur.tenant_id = u.tenant_id AND ur.deleted_at IS NULL
			AND COALESCE(ur.is_active, true)
			AND LOWER(COALESCE(NULLIF(ur.status, ''), 'active')) = 'active'
			AND (ur.valid_from IS NULL OR ur.valid_from <= NOW())
			AND (ur.expires_at IS NULL OR ur.expires_at > NOW())
			AND (COALESCE(ur.company_id, '') = '' OR ur.company_id = e.company_id)
	), false)`

const (
	posAdminRolesSQL      = `'platform_admin', 'tenant_admin', 'company_admin', 'owner', 'admin'`
	posSupervisorRolesSQL = `'manager', 'supervisor', 'inventory_manager'`
	posStaffRolesSQL      = `'platform_admin', 'company_admin', 'tenant_admin', 'admin',
		'manager', 'supervisor', 'cashier', 'sales_rep', 'inventory_staff', 'inventory_clerk', 'inventory_manager'`
)

// neverGrantedSQL is true when the person's account (u) was never given a role
// in the workspace. Only then does the HR record's pos_role say what they may
// do at the till.
const neverGrantedSQL = `NOT EXISTS (
			SELECT 1 FROM user_roles ur WHERE ur.member_id = u.id AND ur.tenant_id = u.tenant_id
		)`

// posRoleTierSQL maps an employee to the PIN role tier: pos_admin, supervisor
// or cashier. The account's role in that company decides it (u and e are the
// users and employees rows of the query). The HR record's pos_role is a copy
// made when the person joined: reading it as a rank of its own kept a demoted
// manager approving at the till. For an account with a role it only lets the
// person in, as a cashier. It compares the role trimmed and lower-cased, as
// activeEmployeeSQL does.
var posRoleTierSQL = `CASE
	WHEN ` + accountRoleInSQL(posAdminRolesSQL) + `
		OR (` + neverGrantedSQL + ` AND LOWER(TRIM(COALESCE(e.pos_role, ''))) IN (` + posAdminRolesSQL + `)) THEN 'pos_admin'
	WHEN ` + accountRoleInSQL(posSupervisorRolesSQL) + `
		OR (` + neverGrantedSQL + ` AND LOWER(TRIM(COALESCE(e.pos_role, ''))) IN (` + posSupervisorRolesSQL + `)) THEN 'supervisor'
	ELSE 'cashier'
END`

// tillRoleOrderSQL ranks the roles a person may work the till with, the ones
// above every other first (array_position is null for the rest, which come
// last).
const tillRoleOrderSQL = `ARRAY['platform_admin', 'tenant_admin', 'owner', 'admin', 'company_admin', 'manager',
	'supervisor', 'inventory_manager', 'sales_rep', 'cashier', 'inventory_staff', 'inventory_clerk']`

// tillAssignmentSQL reads column from the assignment the person's account (u)
// works the till with in e's company, empty without one: the strongest till
// role they hold there or across the workspace, else any role in force. The
// same assignment gives the role and its name.
func tillAssignmentSQL(column string) string {
	return `COALESCE((
		SELECT ` + column + ` FROM user_roles ur
		LEFT JOIN roles r ON r.id = ur.role_id AND r.deleted_at IS NULL
		WHERE ur.member_id = u.id AND ur.tenant_id = u.tenant_id AND ur.deleted_at IS NULL
			AND COALESCE(ur.is_active, true)
			AND LOWER(COALESCE(NULLIF(ur.status, ''), 'active')) = 'active'
			AND (ur.valid_from IS NULL OR ur.valid_from <= NOW())
			AND (ur.expires_at IS NULL OR ur.expires_at > NOW())
			AND (COALESCE(ur.company_id, '') = '' OR ur.company_id = e.company_id)
			AND ` + roleReachesTillSQL + `
		ORDER BY array_position(` + tillRoleOrderSQL + `, LOWER(COALESCE(NULLIF(ur.base_role_type, ''), ur.role_type, ''))),
			(COALESCE(ur.company_id, '') = ''), ur.created_at, ur.id
		LIMIT 1
	), '')`
}

// accountRoleNameSQL is the name of the custom role the person works the till
// with, empty for a built-in role type: the till shows "Shift lead", not its
// base tier.
var accountRoleNameSQL = tillAssignmentSQL(`NULLIF(TRIM(r.name), '')`)

// accountRoleTypeSQL is the built-in role type of that same assignment, empty
// without one: the tier alone calls a manager "supervisor" on the till's own
// list of staff.
var accountRoleTypeSQL = tillAssignmentSQL(`LOWER(COALESCE(NULLIF(ur.base_role_type, ''), ur.role_type, ''))`)

// tillRoleSQL is the role the till names a person by: the account's when that
// role works a till, else what the HR record admits them as.
var tillRoleSQL = `CASE
	WHEN ` + accountRoleTypeSQL + ` IN (` + posAdminRolesSQL + `, ` + posStaffRolesSQL + `) THEN ` + accountRoleTypeSQL + `
	WHEN ` + neverGrantedSQL + ` THEN LOWER(TRIM(COALESCE(e.pos_role, '')))
	ELSE 'cashier'
END`

// heldRolesSQL lists the roles in force the person's account (u) holds in e's
// company, strongest first, as tenant.RoleGrant reads them.
const heldRolesSQL = `COALESCE((
		SELECT json_agg(json_build_object('r', COALESCE(ur.role_type, ''), 'rid', COALESCE(ur.role_id, ''), 'b', COALESCE(ur.base_role_type, ''),
				'c', COALESCE(ur.company_id, ''), 'w', ur.warehouse_ids)
			ORDER BY array_position(` + tillRoleOrderSQL + `, LOWER(COALESCE(NULLIF(ur.base_role_type, ''), ur.role_type, ''))), ur.created_at, ur.id)
		FROM user_roles ur
		WHERE ur.member_id = u.id AND ur.tenant_id = u.tenant_id AND ur.deleted_at IS NULL
			AND COALESCE(ur.is_active, true)
			AND LOWER(COALESCE(NULLIF(ur.status, ''), 'active')) = 'active'
			AND (ur.valid_from IS NULL OR ur.valid_from <= NOW())
			AND (ur.expires_at IS NULL OR ur.expires_at > NOW())
			AND (COALESCE(ur.company_id, '') = '' OR ur.company_id = e.company_id)
	), '[]'::json)`

// activeEmployeeSQL restricts e to employees that may sign in at a till: working
// (identity.EmploymentWorksTill), with a POS staff role on the HR record or on
// the account in that company (the roster the terminal lists, pos
// isPosTerminalStaffRole and auth posAllowedRoles).
// Without the role check a viewer or an accountant with a PIN signed in at the
// till as a cashier. u must be the employee's account.
var activeEmployeeSQL = `e.deleted_at IS NULL
	AND ` + identity.EmploymentWorksTillSQL("e.employment_status") + `
	AND ((LOWER(TRIM(COALESCE(e.pos_role, ''))) IN (` + posStaffRolesSQL + `) AND NOT ` + staffElsewhereSQL + `)
		OR ` + accountRoleInSQL(posStaffRolesSQL) + `)`

// activeUserSQL restricts u to accounts that may still sign in: not deleted
// and usable under the rule every sign-in applies (identity.AccountUsable).
var activeUserSQL = `u.deleted_at IS NULL AND ` + identity.UsableAccountSQL("u")

// LoadPin loads the POS PIN of the user's active employee record in the
// company (set through HR). It is read from Postgres on every login, so a PIN
// change, a role change, a termination or a suspended account applies at once.
// Returns nil when the user has no active employee in the company, may not
// sign in, or has no PIN.
//
// warehouseID is the branch of the till asking: only the roles that cover it
// count. It is empty for a till that stands in none, where a role limited to
// some branches does not count.
func (s *Store) LoadPin(ctx context.Context, tenantID, companyID, userID, warehouseID string) (*types.PinRecord, error) {
	if companyID == "" || userID == "" {
		return nil, nil
	}
	ctx = postgres.ReadQueryCtx(ctx, s.Db)
	staff, err := s.tillStaff(ctx, plugincaps.TillStaffQuery{TenantID: tenantID, CompanyID: companyID, UserID: userID})
	if err != nil {
		return nil, fmt.Errorf("pos: load pin: %w", err)
	}
	if len(staff) == 0 {
		return nil, nil
	}
	staffJSON, err := json.Marshal(staffAtTill(staff, &warehouseID))
	if err != nil {
		return nil, fmt.Errorf("pos: load pin: %w", err)
	}
	var pinHash, roleTier, employeeID, roleName string
	var allowedWarehouses, allowedRegisters []string
	var roles []tenant.RoleGrant
	err = s.Db.QueryRow(ctx, `SELECT COALESCE(e.pos_pin_hash, ''), `+posRoleTierSQL+`, e.id, `+accountRoleNameSQL+`,
			COALESCE(e.allowed_warehouse_ids, '{}'::text[]), COALESCE(e.allowed_register_ids, '{}'::text[]),
			`+heldRolesSQL+`
		FROM `+fmt.Sprintf(tillStaffRecordsetSQL, "$4")+`
		JOIN workspace_members u ON u.id::text = e.user_id AND u.tenant_id::text = e.tenant_id AND `+activeUserSQL+`
		JOIN companies c ON c.id = e.company_id AND c.tenant_id::text = e.tenant_id
			AND c.deleted_at IS NULL AND COALESCE(c.is_active, true) AND NOT COALESCE(c.archived, false)
		WHERE e.user_id = $1 AND e.tenant_id = $2 AND e.company_id = $3 AND `+activeEmployeeSQL+`
		LIMIT 1`, userID, tenantID, companyID, staffJSON).Scan(&pinHash, &roleTier, &employeeID, &roleName, &allowedWarehouses, &allowedRegisters, &roles)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("pos: load pin: %w", err)
	}
	if pinHash == "" {
		return nil, nil
	}
	return &types.PinRecord{
		UserID:              userID,
		EmployeeID:          employeeID,
		TenantID:            tenantID,
		RoleTier:            roleTier,
		RoleName:            roleName,
		Roles:               roles,
		Branches:            tillBranches(roles, warehouseID),
		PinHash:             pinHash,
		AllowedWarehouseIDs: allowedWarehouses,
		AllowedRegisterIDs:  allowedRegisters,
	}, nil
}

// tillBranches are the branches of the strongest of roles (strongest first) that
// covers the till's branch: a PIN reaches no other branch than that role does.
// Nil when it is not limited, or when the person holds it for every branch too.
func tillBranches(roles []tenant.RoleGrant, warehouseID string) []string {
	var base string
	var branches []string
	for _, g := range roles {
		if len(g.WarehouseIDs) > 0 && !slices.Contains(g.WarehouseIDs, warehouseID) {
			continue
		}
		if base == "" {
			base = strings.ToLower(g.Base())
		}
		if strings.ToLower(g.Base()) != base {
			continue
		}
		if len(g.WarehouseIDs) == 0 {
			return nil
		}
		branches = append(branches, g.WarehouseIDs...)
	}
	return branches
}

// ── Rate-limit helpers (Redis-only, ephemeral by design) ─────────────

// beginPINAttemptScript counts one PIN attempt unless the user is locked out
// (-1). Past the attempt limit it locks the user and returns the lockout's
// number: the attempt count starts over for when the lock ends, the lockout
// count lasts until a lockout window has passed after the lock.
var beginPINAttemptScript = redis.NewScript(`
if redis.call('EXISTS', KEYS[1]) == 1 then
	return -1
end
local count = redis.call('INCR', KEYS[2])
if count == 1 or redis.call('PTTL', KEYS[2]) < 0 then
	redis.call('PEXPIRE', KEYS[2], ARGV[2])
end
if count <= tonumber(ARGV[1]) then
	return 0
end
local lockouts = redis.call('INCR', KEYS[3])
local lock = tonumber(ARGV[3])
if lockouts == 1 then
	lock = tonumber(ARGV[4])
elseif lockouts == 2 then
	lock = tonumber(ARGV[5])
end
redis.call('PEXPIRE', KEYS[3], lock + tonumber(ARGV[3]))
redis.call('SET', KEYS[1], '1', 'PX', lock)
redis.call('DEL', KEYS[2])
return lockouts
`)

// BeginPINAttempt counts one PIN attempt before the PIN is verified, so
// concurrent guesses cannot overrun the limit. The attempt past
// MaxAttemptsBeforeLk within PINAttemptWindow locks the user out, for longer
// at each repeated lockout (FirstPINLockout, SecondPINLockout, then
// PINLockoutWindow): with the hourly attempt count alone a guesser had five
// PIN checks per user every hour. A successful login clears the attempt count
// (ClearAttempts), not the lockout count. It fails closed: a store error
// rejects the attempt.
func (s *Store) BeginPINAttempt(ctx context.Context, tenantID, userID string) error {
	if s.Rdb == nil {
		if s.Db != nil {
			return s.pgBeginPINAttempt(ctx, tenantID, userID)
		}
		return errors.New("pos: pin attempt store unavailable")
	}
	keys := []string{s.LockoutKey(tenantID, userID), s.AttemptsKey(tenantID, userID), s.LockoutsKey(tenantID, userID)}
	res, err := beginPINAttemptScript.Run(ctx, s.Rdb, keys, MaxAttemptsBeforeLk,
		PINAttemptWindow.Milliseconds(), PINLockoutWindow.Milliseconds(),
		FirstPINLockout.Milliseconds(), SecondPINLockout.Milliseconds(),
	).Int64()
	if err != nil {
		return fmt.Errorf("pos: count pin attempt: %w", err)
	}
	if res != 0 {
		return types.ErrLockedOut
	}
	return nil
}

// uncountPINAttemptScript takes one attempt off a count that still holds one.
// DECR keeps the key's expiry, so the window does not move.
var uncountPINAttemptScript = redis.NewScript(`
local count = tonumber(redis.call('GET', KEYS[1]) or '0')
if count > 0 then
	return redis.call('DECR', KEYS[1])
end
return 0
`)

// UncountPINAttempt takes back the one attempt BeginPINAttempt counted for a
// PIN that turned out right, and leaves the wrong ones before it counted. It is
// for a counter several people share, such as a till's: ClearAttempts there
// would let anyone with a PIN of their own reset the limit between guesses. It
// never lifts a lockout. On a store error the attempt stays counted.
func (s *Store) UncountPINAttempt(ctx context.Context, tenantID, key string) {
	var err error
	switch {
	case s.Rdb != nil:
		err = uncountPINAttemptScript.Run(ctx, s.Rdb, []string{s.AttemptsKey(tenantID, key)}).Err()
	case s.Db != nil:
		err = pgKVUncount(ctx, s.Db, s.AttemptsKey(tenantID, key))
	}
	if err != nil {
		logging.InfraEvent(
			ctx,
			slog.LevelError,
			"pos_session.pin.uncount_attempt_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "pos_session.repository.UncountPINAttempt"),
			slog.String(logging.FieldFailureStep, "uncount_attempt"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
			slog.String("module", "pos_session"),
			slog.String("operation", "uncount_pin_attempt"),
		)
	}
}

func (s *Store) ClearAttempts(ctx context.Context, tenantID, userID string) {
	if s.Rdb == nil {
		if s.Db != nil {
			_, _ = pgKVDelete(ctx, s.Db, s.AttemptsKey(tenantID, userID), s.LockoutKey(tenantID, userID))
		}
		return
	}
	if err := s.Rdb.Del(
		ctx,
		s.AttemptsKey(tenantID, userID),
		s.LockoutKey(tenantID, userID),
	).Err(); err != nil {
		logging.InfraEvent(
			ctx,
			slog.LevelError,
			"pos_session.pin.clear_attempts_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "pos_session.repository.ClearAttempts"),
			slog.String(logging.FieldFailureStep, "redis_del"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
			slog.String("module", "pos_session"),
			slog.String("operation", "clear_attempts"),
		)
	}
}
