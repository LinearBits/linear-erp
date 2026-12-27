package service

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// entityEmployeeCertification is a row of employee_certifications, as the
// workflows of the company hear of it. Linear Learn issues what it says.
const entityEmployeeCertification = "EmployeeCertification"

// ExecQuerier executes a SQL statement inside a transaction or pool.
type ExecQuerier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// EmployeeLink identifies an active employee record matched to a profile.
type EmployeeLink struct {
	TenantID   string
	CompanyID  string
	EmployeeID string
}

// EmployeeCertificationUpsertParams holds the columns upserted into
// employee_certifications for a synced Learn credential.
type EmployeeCertificationUpsertParams struct {
	TenantID         string
	CompanyID        string
	EmployeeID       string
	ProfileID        string
	CredentialID     any
	Slug             string
	Title            string
	Issuer           string
	VerificationCode string
	IssuedAt         time.Time
	ExpiresAt        *time.Time
	Status           string
	Metadata         []byte
}

// EmployeeCertificationRow is one scanned employee_certifications row joined
// with tenant, company, and employee display names.
type EmployeeCertificationRow struct {
	ID                string
	TenantID          string
	TenantName        string
	CompanyID         string
	CompanyName       string
	EmployeeID        string
	EmployeeName      string
	ProfileID         string
	CredentialID      string
	CertificationSlug string
	Title             string
	Issuer            string
	VerificationCode  string
	IssuedAt          time.Time
	ExpiresAt         *time.Time
	Status            string
	Metadata          []byte
	UpdatedAt         time.Time
}

// MemberEmployeeRef is an employee record linked to an ERP user account.
type MemberEmployeeRef struct {
	ID          string
	CompanyID   string
	CompanyName string
	Name        string
	Status      string
}

// ReleaseClosedEmployeesSQL frees the HR records of retired accounts ($1) so
// a returning person's new account links to them again. The record keeps
// its history but loses the till PIN and badge: an employee with no account
// signs in to the till on those alone.
const ReleaseClosedEmployeesSQL = `
	UPDATE employees
	   SET user_id = NULL,
	       pos_pin_hash = NULL,
	       pos_pin_fingerprint = NULL,
	       badge_id = NULL,
	       updated_at = $2
	 WHERE user_id::text = ANY($1::text[])`

// ReleaseClosedEmployees frees the employee records linked to retired user IDs.
// In a transaction it also tells the workflows of each workspace, which ask no
// rule: the person has closed their account.
func ReleaseClosedEmployees(ctx context.Context, q ExecQuerier, userIDs []string, now time.Time) error {
	if len(userIDs) == 0 {
		return nil
	}
	tx, ok := q.(pgx.Tx)
	if !ok {
		if _, err := q.Exec(ctx, ReleaseClosedEmployeesSQL, userIDs, now); err != nil {
			return fmt.Errorf("hr release closed employees: %w", err)
		}
		return nil
	}
	rows, err := tx.Query(ctx, ReleaseClosedEmployeesSQL+` RETURNING row_to_json(employees.*)`, userIDs, now)
	if err != nil {
		return fmt.Errorf("hr release closed employees: %w", err)
	}
	released, err := pgx.CollectRows(rows, pgx.RowTo[map[string]any])
	if err != nil {
		return fmt.Errorf("hr release closed employees: %w", err)
	}
	ctx = rulehooks.Settled(db.ContextWithTx(ctx, tx))
	for _, employee := range released {
		if err := crud.PublishUpdated(tenant.WithRowScope(ctx, employee), "Employee", conv.AsString(employee["id"]), nil, employee); err != nil {
			return fmt.Errorf("hr release closed employees: %w", err)
		}
	}
	return nil
}

// FindActiveEmployeesForProfile returns active employee links matched to a
// LinearBits profile ID across workspaces. The caller controls bypass scope via ctx.
func FindActiveEmployeesForProfile(ctx context.Context, pool db.Pool, profileID string) ([]EmployeeLink, error) {
	rows, err := pool.Query(ctx, `
		SELECT DISTINCT e.tenant_id::text, COALESCE(e.company_id, ''), e.id
		  FROM employees e
		  LEFT JOIN workspace_members u
		    ON u.tenant_id = e.tenant_id
		   AND u.deleted_at IS NULL
		   AND COALESCE(u.status, 'active') = 'active'
		   AND (u.employee_id = e.id OR e.user_id = u.id)
		 WHERE e.deleted_at IS NULL
		   AND COALESCE(e.employment_status, 'active') NOT IN ('terminated', 'resigned')
		   AND (e.profile_id = $1::uuid OR u.user_id = $1::uuid)
		 ORDER BY e.tenant_id::text, e.id`, profileID)
	if err != nil {
		return nil, fmt.Errorf("erp sync cert lookup employees: %w", err)
	}
	defer rows.Close()
	var links []EmployeeLink
	for rows.Next() {
		var l EmployeeLink
		if err := rows.Scan(&l.TenantID, &l.CompanyID, &l.EmployeeID); err != nil {
			return nil, fmt.Errorf("erp sync cert scan employee: %w", err)
		}
		links = append(links, l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("erp sync cert iterate employees: %w", err)
	}
	return links, nil
}

// UpsertEmployeeCertification upserts one synced certification row under the
// caller's tenant-scoped context. The workflows of the workspace hear of a new
// one and of one that changed, not of a sync that finds it as it was.
func UpsertEmployeeCertification(ctx context.Context, pool db.Pool, p EmployeeCertificationUpsertParams) error {
	err := postgres.NewTxManager(pool).WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		var before, after map[string]any
		if err := db.TxFromContext(txCtx).QueryRow(txCtx, `
		WITH was AS (
			SELECT to_jsonb(c) AS row FROM employee_certifications c
			 WHERE c.tenant_id = $1::uuid AND c.employee_id = $3 AND c.certification_slug = $6
		)
		INSERT INTO employee_certifications (
			tenant_id, company_id, employee_id, profile_id, credential_id,
			certification_slug, title, issuer, verification_code,
			issued_at, expires_at, status, metadata, updated_at
		)
		VALUES ($1::uuid, $2, $3, $4::uuid, $5::uuid, $6, $7, $8, $9, $10, $11, $12, $13::jsonb, now())
		ON CONFLICT (tenant_id, employee_id, certification_slug)
		DO UPDATE SET
			profile_id        = COALESCE(EXCLUDED.profile_id, employee_certifications.profile_id),
			credential_id     = COALESCE(EXCLUDED.credential_id, employee_certifications.credential_id),
			title             = EXCLUDED.title,
			issuer            = EXCLUDED.issuer,
			verification_code = CASE WHEN EXCLUDED.verification_code <> '' THEN EXCLUDED.verification_code ELSE employee_certifications.verification_code END,
			issued_at         = EXCLUDED.issued_at,
			expires_at        = EXCLUDED.expires_at,
			status            = EXCLUDED.status,
			metadata          = employee_certifications.metadata || EXCLUDED.metadata,
			updated_at        = now()
		RETURNING (SELECT row FROM was), to_jsonb(employee_certifications)`,
			p.TenantID, p.CompanyID, p.EmployeeID, p.ProfileID, p.CredentialID,
			p.Slug, p.Title, p.Issuer, p.VerificationCode,
			p.IssuedAt, p.ExpiresAt, p.Status, p.Metadata,
		).Scan(&before, &after); err != nil {
			return err
		}
		id := conv.AsString(after["id"])
		if before == nil {
			return crud.PublishCreated(txCtx, entityEmployeeCertification, id, after)
		}
		if before["updated_at"] = after["updated_at"]; reflect.DeepEqual(before, after) {
			return nil
		}
		return crud.PublishUpdated(txCtx, entityEmployeeCertification, id, before, after)
	})
	if err != nil {
		return fmt.Errorf("erp upsert employee certification (%s/%s): %w", p.TenantID, p.EmployeeID, err)
	}
	return nil
}

// ListEmployeeCertificationsForProfile lists all HR certification rows synced
// for profileID. The caller controls bypass scope via ctx.
func ListEmployeeCertificationsForProfile(ctx context.Context, pool db.Pool, profileID string) ([]EmployeeCertificationRow, error) {
	rows, err := pool.Query(ctx, `
		SELECT ec.id::text,
		       ec.tenant_id::text,
		       COALESCE(t.name, ''),
		       ec.company_id,
		       COALESCE(c.name, ''),
		       ec.employee_id,
		       COALESCE(NULLIF(e.full_name, ''), btrim(COALESCE(e.first_name, '') || ' ' || COALESCE(e.last_name, '')), ''),
		       COALESCE(ec.profile_id::text, ''),
		       COALESCE(ec.credential_id::text, ''),
		       ec.certification_slug,
		       ec.title,
		       ec.issuer,
		       ec.verification_code,
		       ec.issued_at,
		       ec.expires_at,
		       ec.status,
		       ec.metadata,
		       ec.updated_at
		  FROM employee_certifications ec
		  JOIN tenants t ON t.id = ec.tenant_id AND t.deleted_at IS NULL
		  JOIN employees e ON e.id = ec.employee_id AND e.tenant_id = ec.tenant_id AND e.deleted_at IS NULL
		  LEFT JOIN companies c ON c.id = ec.company_id AND c.tenant_id = ec.tenant_id
		 WHERE ec.profile_id = $1::uuid
		 ORDER BY ec.issued_at DESC, ec.title ASC`, profileID)
	if err != nil {
		return nil, fmt.Errorf("erp list profile certifications: %w", err)
	}
	defer rows.Close()
	return scanEmployeeCertificationRows(rows)
}

// ListWorkspaceEmployeeCertifications lists HR certification rows within the
// caller's tenant-scoped context, optionally filtered by employeeID and
// companyIDs (nil means unrestricted).
func ListWorkspaceEmployeeCertifications(ctx context.Context, pool db.Pool, employeeID string, companyIDs []string) ([]EmployeeCertificationRow, error) {
	if companyIDs == nil {
		rows, err := pool.Query(ctx, `
			SELECT ec.id::text,
			       ec.tenant_id::text,
			       COALESCE(t.name, ''),
			       ec.company_id,
			       COALESCE(c.name, ''),
			       ec.employee_id,
			       COALESCE(NULLIF(e.full_name, ''), btrim(COALESCE(e.first_name, '') || ' ' || COALESCE(e.last_name, '')), ''),
			       COALESCE(ec.profile_id::text, ''),
			       COALESCE(ec.credential_id::text, ''),
			       ec.certification_slug,
			       ec.title,
			       ec.issuer,
			       ec.verification_code,
			       ec.issued_at,
			       ec.expires_at,
			       ec.status,
			       ec.metadata,
			       ec.updated_at
			  FROM employee_certifications ec
			  JOIN tenants t ON t.id = ec.tenant_id AND t.deleted_at IS NULL
			  JOIN employees e ON e.id = ec.employee_id AND e.tenant_id = ec.tenant_id AND e.deleted_at IS NULL
			  LEFT JOIN companies c ON c.id = ec.company_id AND c.tenant_id = ec.tenant_id
			 WHERE ($1 = '' OR ec.employee_id = $1)
			 ORDER BY ec.issued_at DESC, ec.title ASC
			 LIMIT 250`, employeeID)
		if err != nil {
			return nil, fmt.Errorf("erp list workspace certifications: %w", err)
		}
		defer rows.Close()
		return scanEmployeeCertificationRows(rows)
	}
	rows, err := pool.Query(ctx, `
		SELECT ec.id::text,
		       ec.tenant_id::text,
		       COALESCE(t.name, ''),
		       ec.company_id,
		       COALESCE(c.name, ''),
		       ec.employee_id,
		       COALESCE(NULLIF(e.full_name, ''), btrim(COALESCE(e.first_name, '') || ' ' || COALESCE(e.last_name, '')), ''),
		       COALESCE(ec.profile_id::text, ''),
		       COALESCE(ec.credential_id::text, ''),
		       ec.certification_slug,
		       ec.title,
		       ec.issuer,
		       ec.verification_code,
		       ec.issued_at,
		       ec.expires_at,
		       ec.status,
		       ec.metadata,
		       ec.updated_at
		  FROM employee_certifications ec
		  JOIN tenants t ON t.id = ec.tenant_id AND t.deleted_at IS NULL
		  JOIN employees e ON e.id = ec.employee_id AND e.tenant_id = ec.tenant_id AND e.deleted_at IS NULL
		  LEFT JOIN companies c ON c.id = ec.company_id AND c.tenant_id = ec.tenant_id
		 WHERE ($1 = '' OR ec.employee_id = $1)
		   AND ec.company_id = ANY($2::text[])
		 ORDER BY ec.issued_at DESC, ec.title ASC
		 LIMIT 250`, employeeID, companyIDs)
	if err != nil {
		return nil, fmt.Errorf("erp list workspace certifications: %w", err)
	}
	defer rows.Close()
	return scanEmployeeCertificationRows(rows)
}

func scanEmployeeCertificationRows(rows pgx.Rows) ([]EmployeeCertificationRow, error) {
	out := make([]EmployeeCertificationRow, 0)
	for rows.Next() {
		var rec EmployeeCertificationRow
		if err := rows.Scan(
			&rec.ID,
			&rec.TenantID,
			&rec.TenantName,
			&rec.CompanyID,
			&rec.CompanyName,
			&rec.EmployeeID,
			&rec.EmployeeName,
			&rec.ProfileID,
			&rec.CredentialID,
			&rec.CertificationSlug,
			&rec.Title,
			&rec.Issuer,
			&rec.VerificationCode,
			&rec.IssuedAt,
			&rec.ExpiresAt,
			&rec.Status,
			&rec.Metadata,
			&rec.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("erp scan employee certification: %w", err)
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// ListMemberEmployeesForUsers returns employee records linked to each user ID
// (in either direction: employees.user_id or users.employee_id) within the
// user's own workspace. The caller controls bypass scope via ctx.
func ListMemberEmployeesForUsers(ctx context.Context, pool db.Pool, userIDs []string) (map[string][]MemberEmployeeRef, error) {
	out := map[string][]MemberEmployeeRef{}
	if pool == nil || len(userIDs) == 0 {
		return out, nil
	}
	rows, err := pool.Query(ctx, `
		SELECT u.id, e.id, COALESCE(e.company_id, ''), COALESCE(c.name, ''),
		       COALESCE(NULLIF(e.full_name, ''), btrim(COALESCE(e.first_name, '') || ' ' || COALESCE(e.last_name, '')), ''),
		       COALESCE(e.employment_status, '')
		  FROM workspace_members u
		  JOIN employees e
		    ON e.tenant_id = u.tenant_id
		   AND (e.user_id = u.id OR e.id = u.employee_id)
		   AND e.deleted_at IS NULL
		  LEFT JOIN companies c ON c.id = e.company_id
		 WHERE u.id::text = ANY($1::text[])
		 ORDER BY 1, 4, 2`, userIDs)
	if err != nil {
		return nil, fmt.Errorf("hr list member records: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var userID string
		var rec MemberEmployeeRef
		if err := rows.Scan(&userID, &rec.ID, &rec.CompanyID, &rec.CompanyName, &rec.Name, &rec.Status); err != nil {
			return nil, fmt.Errorf("hr scan member record: %w", err)
		}
		out[userID] = append(out[userID], rec)
	}
	return out, rows.Err()
}

// FindCompanyEmployeeID returns the member's employee record ID in companyID,
// preferring an employee whose user_id matches userID over the fallback linked ID.
func FindCompanyEmployeeID(ctx context.Context, pool db.Pool, tenantID, companyID, userID, linked string) (string, error) {
	var id string
	err := pool.QueryRow(ctx, `
		SELECT e.id::text
		  FROM employees e
		 WHERE e.tenant_id = $1::uuid
		   AND e.company_id = $2
		   AND e.deleted_at IS NULL
		   AND (e.user_id::text = $3 OR e.id::text = NULLIF($4, ''))
		 ORDER BY (e.user_id::text = $3) DESC NULLS LAST, e.created_at ASC
		 LIMIT 1`, tenantID, companyID, userID, linked).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}
