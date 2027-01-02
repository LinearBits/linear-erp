// Package identity serves the employee records linked to user accounts to the
// rest of the ERP (plugincaps.HRAccountsPort and plugincaps.HRTillStaffPort):
// the names sessions are listed under, the POS credentials a deleted account
// leaves behind, the workspace owner's employee record, the till roster.
package identity

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	platformidentity "github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Port implements the hr.accounts and hr.till_staff capabilities over the
// employees table. Every statement runs in the transaction ctx carries, if
// any.
type Port struct {
	pool db.Pool
	now  func() time.Time
}

// New returns the employee identity port over pool.
func New(pool db.Pool) *Port {
	return &Port{pool: pool, now: time.Now}
}

// companyTimezoneSQL reads the timezone of the employee's company. The last
// working day is compared in Go: a name PostgreSQL does not know would fail
// the whole query.
const companyTimezoneSQL = `COALESCE((SELECT c.timezone FROM companies c
		WHERE c.id = employees.company_id AND c.tenant_id = employees.tenant_id), '')`

// employmentEnd is when the last working day ends for the company (nil without
// one), and whether that has passed. As for the job that ends employments, an
// old day nobody marked as a departure says nothing: they stayed, or the record
// is untidy, and a person decides.
func (p *Port) employmentEnd(lastDay *time.Time, leaving bool, timezone string) (*time.Time, bool) {
	if lastDay == nil {
		return nil, false
	}
	end := companyday.End(*lastDay, companyday.LocationNamed(timezone))
	if !leaving && p.now().After(end.AddDate(0, 0, types.UnmarkedLastDayDays)) {
		return nil, false
	}
	return &end, !p.now().Before(end)
}

var (
	_ plugincaps.HRAccountsPort  = (*Port)(nil)
	_ plugincaps.HRTillStaffPort = (*Port)(nil)
)

const employeeIdentitiesSQL = `
	SELECT id, COALESCE(user_id::text, ''), COALESCE(full_name, ''), COALESCE(email, '')
	FROM employees
	WHERE tenant_id = $1::uuid AND company_id = $2
		AND deleted_at IS NULL AND NOT COALESCE(archived, false)
		AND ($3 = '' OR id = $3)
		AND ($4 = '' OR created_by_id = $4)
		AND (id = ANY($5::text[]) OR user_id::text = ANY($5::text[]))
	ORDER BY id`

// EmployeeIdentities implements plugincaps.HRAccountsPort.
func (p *Port) EmployeeIdentities(ctx context.Context, q plugincaps.EmployeeIdentityQuery) ([]plugincaps.EmployeeIdentity, error) {
	if len(q.OwnerIDs) == 0 {
		return nil, nil
	}
	ctx = postgres.ReadQueryCtx(ctx, p.pool)
	rows, err := postgres.Querier(ctx, p.pool).Query(ctx, employeeIdentitiesSQL,
		q.TenantID, q.CompanyID, q.EmployeeID, q.CreatedBy, q.OwnerIDs)
	if err != nil {
		return nil, fmt.Errorf("list employee identities: %w", err)
	}
	defer rows.Close()
	var out []plugincaps.EmployeeIdentity
	for rows.Next() {
		var e plugincaps.EmployeeIdentity
		if err := rows.Scan(&e.ID, &e.UserID, &e.FullName, &e.Email); err != nil {
			return nil, fmt.Errorf("list employee identities: %w", err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list employee identities: %w", err)
	}
	return out, nil
}

// ClearAccountCredentials implements plugincaps.HRAccountsPort. No rule of a
// company is asked: the account is deleted, whatever a rule says of its till
// PIN.
func (p *Port) ClearAccountCredentials(ctx context.Context, tenantID, userID, employeeID string) error {
	rows, err := postgres.Querier(ctx, p.pool).Query(ctx, `UPDATE employees SET pos_pin_hash = NULL, pos_pin_fingerprint = NULL, badge_id = NULL, updated_at = NOW()
		WHERE (user_id::text = $1 OR id = NULLIF($2, '')) AND ($3 = '' OR tenant_id = NULLIF($3, '')::uuid)
			AND (pos_pin_hash IS NOT NULL OR pos_pin_fingerprint IS NOT NULL OR badge_id IS NOT NULL)
		RETURNING row_to_json(employees.*)`, userID, employeeID, tenantID)
	if err != nil {
		return err
	}
	cleared, err := pgx.CollectRows(rows, pgx.RowTo[map[string]any])
	if err != nil {
		return err
	}
	for _, employee := range cleared {
		ctx := rulehooks.Settled(tenant.WithRowScope(ctx, employee))
		if err := crud.PublishUpdated(ctx, "Employee", conv.AsString(employee["id"]), nil, employee); err != nil {
			return err
		}
	}
	return nil
}

// ActiveEmployeeCounts implements plugincaps.HRAccountsPort.
func (p *Port) ActiveEmployeeCounts(ctx context.Context) (map[string]int64, error) {
	rows, err := postgres.Querier(ctx, p.pool).Query(ctx, `SELECT tenant_id::text, COUNT(*)
		FROM employees WHERE deleted_at IS NULL AND employment_status = 'active'
		GROUP BY tenant_id`)
	if err != nil {
		return nil, fmt.Errorf("count active employees: %w", err)
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var tenantID *string
		var n int64
		if err := rows.Scan(&tenantID, &n); err != nil {
			return nil, fmt.Errorf("count active employees: %w", err)
		}
		if tenantID != nil {
			out[*tenantID] = n
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("count active employees: %w", err)
	}
	return out, nil
}

// EnsureOwnerEmployee implements plugincaps.HRAccountsPort.
func (p *Port) EnsureOwnerEmployee(ctx context.Context, owner plugincaps.OwnerEmployee) (string, bool, error) {
	q := postgres.Querier(ctx, p.pool)
	if db.TxFromContext(ctx) != nil {
		if _, err := q.Exec(ctx,
			`SELECT pg_advisory_xact_lock(hashtextextended('hr:owner_employee:' || $1 || ':' || $2 || ':' || $3, 0))`,
			owner.TenantID, owner.CompanyID, owner.UserID,
		); err != nil {
			return "", false, fmt.Errorf("lock owner employee: %w", err)
		}
	}
	var employeeID string
	if err := q.QueryRow(ctx, `SELECT COALESCE((SELECT e.id FROM employees e
		WHERE e.tenant_id = $1::uuid AND e.company_id = $2 AND e.user_id::text = $3 AND e.deleted_at IS NULL LIMIT 1), '')`,
		owner.TenantID, owner.CompanyID, owner.UserID,
	).Scan(&employeeID); err != nil {
		return "", false, fmt.Errorf("find owner employee: %w", err)
	}
	if employeeID != "" {
		if owner.PINHash == "" {
			return employeeID, false, nil
		}
		if _, err := q.Exec(ctx,
			`UPDATE employees SET pos_pin_hash = $2, updated_at = NOW() WHERE id = $1 AND COALESCE(pos_pin_hash, '') = ''`,
			employeeID, owner.PINHash,
		); err != nil {
			return "", false, fmt.Errorf("set owner till PIN: %w", err)
		}
		return employeeID, false, nil
	}

	insertEmail := strings.ToLower(strings.TrimSpace(owner.Email))
	if insertEmail != "" {
		var existingByEmailID, existingUserID string
		if err := q.QueryRow(ctx, `
			SELECT COALESCE(e.id, ''), COALESCE(e.user_id::text, '')
			  FROM employees e
			 WHERE e.tenant_id = $1::uuid
			   AND e.company_id = $2
			   AND lower(btrim(e.email)) = $3
			   AND e.deleted_at IS NULL
			 LIMIT 1`,
			owner.TenantID, owner.CompanyID, insertEmail,
		).Scan(&existingByEmailID, &existingUserID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return "", false, fmt.Errorf("find owner employee by email: %w", err)
		}
		if existingByEmailID != "" {
			if existingUserID == "" || existingUserID == owner.UserID {
				if _, err := q.Exec(ctx, `
					UPDATE employees
					   SET user_id = $2,
					       pos_pin_hash = CASE WHEN COALESCE(pos_pin_hash, '') = '' AND $3 <> '' THEN $3 ELSE pos_pin_hash END,
					       pos_role = CASE WHEN COALESCE(pos_role, '') = '' THEN 'tenant_admin' ELSE pos_role END,
					       is_tenant_admin = true,
					       updated_at = NOW()
					 WHERE id = $1`,
					existingByEmailID, owner.UserID, owner.PINHash,
				); err != nil {
					return "", false, fmt.Errorf("link owner employee: %w", err)
				}
				return existingByEmailID, false, nil
			}
			// Another user already owns an employee row with this email in this
			// company; insert the owner's row without colliding on the unique
			// company-email index.
			insertEmail = ""
		}
	}

	employeeID = uuid.New().String()
	firstName, lastName, _ := strings.Cut(owner.FullName, " ")
	var employee map[string]any
	if err := q.QueryRow(ctx, `
		INSERT INTO employees (id, tenant_id, company_id, user_id, email, first_name, last_name, full_name,
			employment_status, pos_role, pos_pin_hash, is_tenant_admin, created_at, updated_at)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''), NULLIF($6, ''), NULLIF(BTRIM($7), ''), NULLIF($8, ''),
			'active', 'tenant_admin', NULLIF($9, ''), true, NOW(), NOW())
		RETURNING row_to_json(employees.*)`,
		employeeID, owner.TenantID, owner.CompanyID, owner.UserID, insertEmail, firstName, lastName, owner.FullName, owner.PINHash,
	).Scan(&employee); err != nil {
		return "", false, fmt.Errorf("seed owner employee: %w", err)
	}
	// The company is being set up, and its owner is there whatever a rule of
	// the workspace says of new staff.
	if err := crud.PublishCreated(rulehooks.Settled(tenant.WithRowScope(ctx, employee)), "Employee", employeeID, employee); err != nil {
		return "", false, err
	}
	return employeeID, true, nil
}

// AccountEmployments implements plugincaps.HRAccountsPort.
func (p *Port) AccountEmployments(ctx context.Context, tenantID, userID, linkedEmployeeID string) ([]plugincaps.AccountEmployment, error) {
	rows, err := postgres.Querier(ctx, p.pool).Query(ctx, `
		SELECT id, COALESCE(company_id, ''), LOWER(COALESCE(employment_status, 'active')), termination_date, leaving_status IS NOT NULL, `+companyTimezoneSQL+`
		FROM employees
		WHERE tenant_id = $1::uuid AND deleted_at IS NULL AND NOT COALESCE(archived, false)
			AND (user_id::text = NULLIF($2, '') OR id = NULLIF($3, ''))
		ORDER BY company_id, id`, tenantID, userID, linkedEmployeeID)
	if err != nil {
		return nil, fmt.Errorf("list account employments: %w", err)
	}
	defer rows.Close()
	var out []plugincaps.AccountEmployment
	for rows.Next() {
		var e plugincaps.AccountEmployment
		var lastDay *time.Time
		var leaving bool
		var timezone string
		if err := rows.Scan(&e.ID, &e.CompanyID, &e.EmploymentStatus, &lastDay, &leaving, &timezone); err != nil {
			return nil, fmt.Errorf("list account employments: %w", err)
		}
		_, e.Over = p.employmentEnd(lastDay, leaving, timezone)
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list account employments: %w", err)
	}
	return out, nil
}

var tillStaffSQL = `
	SELECT id, COALESCE(user_id::text, ''), COALESCE(tenant_id::text, ''), COALESCE(company_id, ''),
		COALESCE(full_name, ''), COALESCE(pos_role, ''), COALESCE(pos_pin_hash, ''),
		COALESCE(badge_id, ''), COALESCE(employment_status, 'active'),
		COALESCE(allowed_warehouse_ids, '{}'::text[]),
		COALESCE(allowed_register_ids, '{}'::text[]), last_pos_login_at,
		termination_date, leaving_status IS NOT NULL, ` + companyTimezoneSQL + `
	FROM employees
	WHERE tenant_id = $1 AND deleted_at IS NULL AND NOT COALESCE(archived, false) AND user_id IS NOT NULL
		AND ` + platformidentity.EmploymentWorksTillSQL("employment_status") + `
		AND ($2 = '' OR company_id = $2)
		AND ($3 = '' OR user_id::text = $3)
	ORDER BY id`

// TillStaff implements plugincaps.HRTillStaffPort.
func (p *Port) TillStaff(ctx context.Context, q plugincaps.TillStaffQuery) ([]plugincaps.TillStaffRecord, error) {
	ctx = postgres.ReadQueryCtx(ctx, p.pool)
	rows, err := postgres.Querier(ctx, p.pool).Query(ctx, tillStaffSQL, q.TenantID, q.CompanyID, q.UserID)
	if err != nil {
		return nil, fmt.Errorf("list till staff: %w", err)
	}
	defer rows.Close()
	var out []plugincaps.TillStaffRecord
	for rows.Next() {
		var r plugincaps.TillStaffRecord
		var lastDay *time.Time
		var leaving bool
		var timezone string
		if err := rows.Scan(&r.ID, &r.UserID, &r.TenantID, &r.CompanyID, &r.FullName, &r.POSRole, &r.PINHash, &r.BadgeID, &r.EmploymentStatus, &r.AllowedWarehouseIDs, &r.AllowedRegisterIDs, &r.LastPOSLoginAt, &lastDay, &leaving, &timezone); err != nil {
			return nil, fmt.Errorf("list till staff: %w", err)
		}
		var over bool
		if r.AccessEndsAt, over = p.employmentEnd(lastDay, leaving, timezone); over {
			continue
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list till staff: %w", err)
	}
	return out, nil
}

// RecordTillSignIn implements plugincaps.HRTillStaffPort. updated_at stays as it
// is: somebody editing the record meanwhile has lost nothing.
func (p *Port) RecordTillSignIn(ctx context.Context, tenantID, employeeID string) error {
	_, err := postgres.Querier(ctx, p.pool).Exec(ctx,
		`UPDATE employees SET last_pos_login_at = now() WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL`,
		employeeID, tenantID)
	if err != nil {
		return fmt.Errorf("record till sign-in: %w", err)
	}
	return nil
}

// UserIDByBadge implements plugincaps.HRTillStaffPort. Badge uniqueness is
// (tenant, company, badge). A leaver keeps their badge on record, but it
// signs no one in: only a working employee's badge resolves, as on the till
// roster (TillStaff).
func (p *Port) UserIDByBadge(ctx context.Context, tenantID, companyID, badgeID string) (string, error) {
	return p.workingUserID(ctx, "badge_id", tenantID, companyID, []string{badgeID})
}

// UserIDByPINFingerprint implements plugincaps.HRTillStaffPort. PIN
// fingerprints are unique per company among working employees
// (employees_pos_pin_fingerprint_uidx); a leaver's fingerprint is cleared on
// exit and filtered here as well.
func (p *Port) UserIDByPINFingerprint(ctx context.Context, tenantID, companyID string, fingerprints []string) (string, error) {
	return p.workingUserID(ctx, "pos_pin_fingerprint", tenantID, companyID, fingerprints)
}

// workingUserID is the account of the working employee whose credential column
// holds one of values: their status works a till and their last working day, if
// any, has not passed. Two people matching is nobody: a credential that does not
// say who it is signs no one in.
func (p *Port) workingUserID(ctx context.Context, column, tenantID, companyID string, values []string) (string, error) {
	values = slices.DeleteFunc(slices.Clone(values), func(v string) bool { return v == "" })
	if len(values) == 0 || companyID == "" {
		return "", nil
	}
	ctx = postgres.ReadQueryCtx(ctx, p.pool)
	rows, err := postgres.Querier(ctx, p.pool).Query(ctx, `SELECT COALESCE(user_id::text,''), termination_date, leaving_status IS NOT NULL, `+companyTimezoneSQL+`
		FROM employees
		WHERE `+column+` = ANY($1::text[]) AND tenant_id = $2 AND company_id = $3 AND deleted_at IS NULL
			AND NOT COALESCE(archived, false)
			AND `+platformidentity.EmploymentWorksTillSQL("employment_status")+`
		LIMIT $4`, values, tenantID, companyID, len(values)+1)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	found, people := "", 0
	for rows.Next() {
		var userID, timezone string
		var lastDay *time.Time
		var leaving bool
		if err := rows.Scan(&userID, &lastDay, &leaving, &timezone); err != nil {
			return "", err
		}
		if _, over := p.employmentEnd(lastDay, leaving, timezone); !over {
			found, people = userID, people+1
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if people > 1 {
		return "", nil
	}
	return found, nil
}
