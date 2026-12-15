package erp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-bits/shared/erpcontract"
)

// EmployeeCertificationSync and EmployeeCertificationRecord are aliased to shared/erpcontract.
type (
	EmployeeCertificationSync   = erpcontract.EmployeeCertificationSync
	EmployeeCertificationRecord = erpcontract.EmployeeCertificationRecord
)

// SyncEmployeeCertification upserts a Learn credential into
// people.employee_certifications for every active employee linked to
// cert.ProfileID across all ERP workspaces. It is idempotent and returns the
// number of employee certification records upserted.
func (r *Runtime) SyncEmployeeCertification(ctx context.Context, cert EmployeeCertificationSync) (int, error) {
	if r == nil || r.app == nil || r.app.DBPool() == nil {
		return 0, nil
	}
	profileID := strings.TrimSpace(cert.ProfileID)
	if _, err := uuid.Parse(profileID); err != nil {
		return 0, nil
	}
	slug := strings.TrimSpace(cert.CertificationSlug)
	if slug == "" {
		return 0, nil
	}
	title := strings.TrimSpace(cert.Title)
	if title == "" {
		title = slug
	}
	issuer := strings.TrimSpace(cert.Issuer)
	if issuer == "" {
		issuer = "LinearBits Learn"
	}
	status := strings.ToLower(strings.TrimSpace(cert.Status))
	switch status {
	case "active", "expired", "revoked":
	default:
		status = "active"
	}
	issuedAt := cert.IssuedAt
	if issuedAt.IsZero() {
		issuedAt = time.Now().UTC()
	}

	var credID any
	if _, err := uuid.Parse(strings.TrimSpace(cert.CredentialID)); err == nil {
		credID = strings.TrimSpace(cert.CredentialID)
	}
	metaBytes := []byte("{}")
	if len(cert.Metadata) > 0 {
		if b, err := json.Marshal(cert.Metadata); err == nil {
			metaBytes = b
		}
	}

	bctx := tenant.BypassContext(ctx)
	type empLink struct {
		tenantID   string
		companyID  string
		employeeID string
	}
	rows, err := r.app.DBPool().Query(bctx, `
		SELECT DISTINCT e.tenant_id::text, COALESCE(e.company_id, ''), e.id
		  FROM people.employees e
		  LEFT JOIN kernel.users u
		    ON u.tenant_id = e.tenant_id
		   AND u.deleted_at IS NULL
		   AND COALESCE(u.status, 'active') = 'active'
		   AND (u.employee_id = e.id OR e.user_id = u.id)
		 WHERE e.deleted_at IS NULL
		   AND COALESCE(e.employment_status, 'active') NOT IN ('terminated', 'resigned')
		   AND (e.profile_id = $1::uuid OR u.pad_profile_id = $1::uuid)
		 ORDER BY e.tenant_id::text, e.id`, profileID)
	if err != nil {
		return 0, fmt.Errorf("erp sync cert lookup employees: %w", err)
	}
	var links []empLink
	for rows.Next() {
		var l empLink
		if err := rows.Scan(&l.tenantID, &l.companyID, &l.employeeID); err != nil {
			rows.Close()
			return 0, fmt.Errorf("erp sync cert scan employee: %w", err)
		}
		links = append(links, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("erp sync cert iterate employees: %w", err)
	}

	upserted := 0
	for _, l := range links {
		scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: l.tenantID, CompanyID: l.companyID})
		_, err := r.app.DBPool().Exec(scoped, `
			INSERT INTO people.employee_certifications (
				tenant_id, company_id, employee_id, profile_id, credential_id,
				certification_slug, title, issuer, verification_code,
				issued_at, expires_at, status, metadata, updated_at
			)
			VALUES ($1::uuid, $2, $3, $4::uuid, $5::uuid, $6, $7, $8, $9, $10, $11, $12, $13::jsonb, now())
			ON CONFLICT (tenant_id, employee_id, certification_slug)
			DO UPDATE SET
				profile_id        = COALESCE(EXCLUDED.profile_id, people.employee_certifications.profile_id),
				credential_id     = COALESCE(EXCLUDED.credential_id, people.employee_certifications.credential_id),
				title             = EXCLUDED.title,
				issuer            = EXCLUDED.issuer,
				verification_code = CASE WHEN EXCLUDED.verification_code <> '' THEN EXCLUDED.verification_code ELSE people.employee_certifications.verification_code END,
				issued_at         = EXCLUDED.issued_at,
				expires_at        = EXCLUDED.expires_at,
				status            = EXCLUDED.status,
				metadata          = people.employee_certifications.metadata || EXCLUDED.metadata,
				updated_at        = now()`,
			l.tenantID, l.companyID, l.employeeID, profileID, credID,
			slug, title, issuer, strings.TrimSpace(cert.VerificationCode),
			issuedAt, cert.ExpiresAt, status, metaBytes,
		)
		if err != nil {
			return upserted, fmt.Errorf("erp upsert employee certification (%s/%s): %w", l.tenantID, l.employeeID, err)
		}
		upserted++
	}
	return upserted, nil
}

// ListEmployeeCertificationsForProfile lists all HR certification records
// synced for the member's profile across their ERP workspaces.
func (r *Runtime) ListEmployeeCertificationsForProfile(ctx context.Context, profileID string) ([]EmployeeCertificationRecord, error) {
	if r == nil || r.app == nil || r.app.DBPool() == nil {
		return []EmployeeCertificationRecord{}, nil
	}
	profileID = strings.TrimSpace(profileID)
	if _, err := uuid.Parse(profileID); err != nil {
		return []EmployeeCertificationRecord{}, nil
	}
	rows, err := r.app.DBPool().Query(tenant.BypassContext(ctx), `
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
		  FROM people.employee_certifications ec
		  JOIN kernel.tenants t ON t.id = ec.tenant_id AND t.deleted_at IS NULL
		  JOIN people.employees e ON e.id = ec.employee_id AND e.tenant_id = ec.tenant_id AND e.deleted_at IS NULL
		  LEFT JOIN kernel.companies c ON c.id = ec.company_id AND c.tenant_id = ec.tenant_id
		 WHERE ec.profile_id = $1::uuid
		 ORDER BY ec.issued_at DESC, ec.title ASC`, profileID)
	if err != nil {
		return nil, fmt.Errorf("erp list profile certifications: %w", err)
	}
	defer rows.Close()
	return scanEmployeeCertifications(rows)
}

// ListWorkspaceEmployeeCertifications lists HR certification records within a
// single tenant workspace (under PostgreSQL tenant RLS), optionally filtered
// by employeeID, and to companyIDs unless that is nil.
func (r *Runtime) ListWorkspaceEmployeeCertifications(ctx context.Context, tenantID, employeeID string, companyIDs []string) ([]EmployeeCertificationRecord, error) {
	if r == nil || r.app == nil || r.app.DBPool() == nil {
		return []EmployeeCertificationRecord{}, nil
	}
	tenantID = strings.TrimSpace(tenantID)
	if _, err := uuid.Parse(tenantID); err != nil {
		return []EmployeeCertificationRecord{}, nil
	}
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID})
	rows, err := r.app.DBPool().Query(scoped, `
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
		  FROM people.employee_certifications ec
		  JOIN kernel.tenants t ON t.id = ec.tenant_id AND t.deleted_at IS NULL
		  JOIN people.employees e ON e.id = ec.employee_id AND e.tenant_id = ec.tenant_id AND e.deleted_at IS NULL
		  LEFT JOIN kernel.companies c ON c.id = ec.company_id AND c.tenant_id = ec.tenant_id
		 WHERE ($1 = '' OR ec.employee_id = $1)
		   AND ($2::boolean OR ec.company_id = ANY($3::text[]))
		 ORDER BY ec.issued_at DESC, ec.title ASC
		 LIMIT 250`, strings.TrimSpace(employeeID), companyIDs == nil, nonNilStrings(companyIDs))
	if err != nil {
		return nil, fmt.Errorf("erp list workspace certifications: %w", err)
	}
	defer rows.Close()
	return scanEmployeeCertifications(rows)
}

func scanEmployeeCertifications(rows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}) ([]EmployeeCertificationRecord, error) {
	out := make([]EmployeeCertificationRecord, 0)
	for rows.Next() {
		var rec EmployeeCertificationRecord
		var metaRaw []byte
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
			&metaRaw,
			&rec.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("erp scan employee certification: %w", err)
		}
		if len(metaRaw) > 0 {
			var m map[string]any
			if err := json.Unmarshal(metaRaw, &m); err == nil && len(m) > 0 {
				rec.Metadata = m
			}
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// nonNilStrings returns ids, or an empty slice for nil, so it binds as an
// empty array rather than NULL.
func nonNilStrings(ids []string) []string {
	if ids == nil {
		return []string{}
	}
	return ids
}
