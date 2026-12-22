// Package identity serves the employee records linked to user accounts to the
// rest of the ERP (plugincaps.HRAccountsPort and plugincaps.HRTillStaffPort):
// the names sessions are listed under, the POS credentials a deleted account
// leaves behind, the workspace owner's employee record, the till roster.
package identity

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	platformidentity "github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// Port implements the hr.accounts and hr.till_staff capabilities over the
// employees table. Every statement runs in the transaction ctx carries, if
// any.
type Port struct {
	pool db.Pool
}

// New returns the employee identity port over pool.
func New(pool db.Pool) *Port {
	return &Port{pool: pool}
}

var (
	_ plugincaps.HRAccountsPort  = (*Port)(nil)
	_ plugincaps.HRTillStaffPort = (*Port)(nil)
)

const employeeIdentitiesSQL = `
	SELECT id, COALESCE(user_id, ''), COALESCE(full_name, ''), COALESCE(email, '')
	FROM employees
	WHERE tenant_id = $1::uuid AND company_id = $2
		AND deleted_at IS NULL AND NOT COALESCE(archived, false)
		AND ($3 = '' OR id = $3)
		AND ($4 = '' OR created_by_id = $4)
		AND (id = ANY($5::text[]) OR user_id = ANY($5::text[]))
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

// ClearAccountCredentials implements plugincaps.HRAccountsPort.
func (p *Port) ClearAccountCredentials(ctx context.Context, tenantID, userID, employeeID string) error {
	_, err := postgres.Querier(ctx, p.pool).Exec(ctx, `UPDATE employees SET pos_pin_hash = NULL, pos_pin_fingerprint = NULL, badge_id = NULL, updated_at = NOW()
		WHERE (user_id = $1 OR id = NULLIF($2, '')) AND ($3 = '' OR tenant_id = NULLIF($3, '')::uuid)`, userID, employeeID, tenantID)
	return err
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
	var employeeID string
	if err := q.QueryRow(ctx, `SELECT COALESCE((SELECT e.id FROM employees e
		WHERE e.user_id = $1 AND e.company_id = $2 AND e.deleted_at IS NULL LIMIT 1), '')`,
		owner.UserID, owner.CompanyID,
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
	employeeID = uuid.New().String()
	firstName, lastName, _ := strings.Cut(owner.FullName, " ")
	if _, err := q.Exec(ctx, `
		INSERT INTO employees (id, tenant_id, company_id, user_id, email, first_name, last_name, full_name,
			employment_status, pos_role, pos_pin_hash, is_tenant_admin, created_at, updated_at)
		VALUES ($1, $2, $3, $4, NULLIF(LOWER(BTRIM($5)), ''), NULLIF($6, ''), NULLIF(BTRIM($7), ''), NULLIF($8, ''),
			'active', 'tenant_admin', NULLIF($9, ''), true, NOW(), NOW())`,
		employeeID, owner.TenantID, owner.CompanyID, owner.UserID, owner.Email, firstName, lastName, owner.FullName, owner.PINHash,
	); err != nil {
		return "", false, fmt.Errorf("seed owner employee: %w", err)
	}
	return employeeID, true, nil
}

// AccountEmployments implements plugincaps.HRAccountsPort.
func (p *Port) AccountEmployments(ctx context.Context, tenantID, userID, linkedEmployeeID string) ([]plugincaps.AccountEmployment, error) {
	rows, err := postgres.Querier(ctx, p.pool).Query(ctx, `
		SELECT id, COALESCE(company_id, ''), LOWER(COALESCE(employment_status, 'active'))
		FROM employees
		WHERE tenant_id = $1::uuid AND deleted_at IS NULL AND NOT COALESCE(archived, false)
			AND (user_id = NULLIF($2, '') OR id = NULLIF($3, ''))
		ORDER BY company_id, id`, tenantID, userID, linkedEmployeeID)
	if err != nil {
		return nil, fmt.Errorf("list account employments: %w", err)
	}
	defer rows.Close()
	var out []plugincaps.AccountEmployment
	for rows.Next() {
		var e plugincaps.AccountEmployment
		if err := rows.Scan(&e.ID, &e.CompanyID, &e.EmploymentStatus); err != nil {
			return nil, fmt.Errorf("list account employments: %w", err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list account employments: %w", err)
	}
	return out, nil
}

var tillStaffSQL = `
	SELECT id, COALESCE(user_id, ''), COALESCE(tenant_id::text, ''), COALESCE(company_id, ''),
		COALESCE(full_name, ''), COALESCE(pos_role, ''), COALESCE(pos_pin_hash, ''),
		COALESCE(badge_id, ''), COALESCE(employment_status, 'active'),
		COALESCE(allowed_warehouse_ids, '{}'::text[]),
		COALESCE(allowed_register_ids, '{}'::text[]), last_pos_login_at
	FROM employees
	WHERE tenant_id = $1 AND deleted_at IS NULL AND COALESCE(user_id, '') <> ''
		AND ` + platformidentity.EmploymentWorksTillSQL("employment_status") + `
		AND ($2 = '' OR company_id = $2)
		AND ($3 = '' OR user_id = $3)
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
		if err := rows.Scan(&r.ID, &r.UserID, &r.TenantID, &r.CompanyID, &r.FullName, &r.POSRole, &r.PINHash, &r.BadgeID, &r.EmploymentStatus, &r.AllowedWarehouseIDs, &r.AllowedRegisterIDs, &r.LastPOSLoginAt); err != nil {
			return nil, fmt.Errorf("list till staff: %w", err)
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
	if badgeID == "" || companyID == "" {
		return "", nil
	}
	ctx = postgres.ReadQueryCtx(ctx, p.pool)
	var userID string
	err := postgres.Querier(ctx, p.pool).QueryRow(ctx, `SELECT COALESCE(user_id,'')
		FROM employees
		WHERE badge_id = $1 AND tenant_id = $2 AND company_id = $3 AND deleted_at IS NULL
			AND NOT COALESCE(archived, false)
			AND `+platformidentity.EmploymentWorksTillSQL("employment_status")+`
		LIMIT 1`, badgeID, tenantID, companyID).Scan(&userID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	return userID, nil
}

// UserIDByPINFingerprint implements plugincaps.HRTillStaffPort. PIN
// fingerprints are unique per company among working employees
// (employees_pos_pin_fingerprint_uidx); a leaver's fingerprint is cleared on
// exit and filtered here as well.
func (p *Port) UserIDByPINFingerprint(ctx context.Context, tenantID, companyID, fingerprint string) (string, error) {
	if fingerprint == "" || companyID == "" {
		return "", nil
	}
	ctx = postgres.ReadQueryCtx(ctx, p.pool)
	var userID string
	err := postgres.Querier(ctx, p.pool).QueryRow(ctx, `SELECT COALESCE(user_id,'')
		FROM employees
		WHERE pos_pin_fingerprint = $1 AND tenant_id = $2 AND company_id = $3 AND deleted_at IS NULL
			AND NOT COALESCE(archived, false)
			AND `+platformidentity.EmploymentWorksTillSQL("employment_status")+`
		LIMIT 1`, fingerprint, tenantID, companyID).Scan(&userID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	return userID, nil
}
