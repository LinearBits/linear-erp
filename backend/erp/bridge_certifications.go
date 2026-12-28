package erp

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-bits/shared/erpcontract"

	hrservice "github.com/LinearBits/linear-erp/internal/modules/hr/service"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// EmployeeCertificationSync and EmployeeCertificationRecord are aliased to shared/erpcontract.
type (
	EmployeeCertificationSync   = erpcontract.EmployeeCertificationSync
	EmployeeCertificationRecord = erpcontract.EmployeeCertificationRecord
)

// SyncEmployeeCertification upserts a Learn credential into
// employee_certifications for every active employee linked to cert.ProfileID
// across all ERP workspaces. It is idempotent and returns the number of
// employee certification records upserted.
func (r *Runtime) SyncEmployeeCertification(ctx context.Context, cert EmployeeCertificationSync) (int, error) {
	if r == nil || r.app == nil || r.app.DBPool() == nil {
		return 0, nil
	}
	profileID := strings.TrimSpace(cert.ProfileID)
	if _, err := uuid.Parse(profileID); err != nil {
		//nolint:nilerr // intentional fallback/not-found return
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

	links, err := hrservice.FindActiveEmployeesForProfile(tenant.BypassContext(ctx), r.app.DBPool(), profileID)
	if err != nil {
		return 0, err
	}

	upserted := 0
	for _, l := range links {
		scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: l.TenantID, CompanyID: l.CompanyID})
		if err := hrservice.UpsertEmployeeCertification(scoped, r.app.DBPool(), hrservice.EmployeeCertificationUpsertParams{
			TenantID:         l.TenantID,
			CompanyID:        l.CompanyID,
			EmployeeID:       l.EmployeeID,
			ProfileID:        profileID,
			CredentialID:     credID,
			Slug:             slug,
			Title:            title,
			Issuer:           issuer,
			VerificationCode: strings.TrimSpace(cert.VerificationCode),
			IssuedAt:         issuedAt,
			ExpiresAt:        cert.ExpiresAt,
			Status:           status,
			Metadata:         metaBytes,
		}); err != nil {
			return upserted, err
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
		//nolint:nilerr // intentional fallback/not-found return
		return []EmployeeCertificationRecord{}, nil
	}
	rows, err := hrservice.ListEmployeeCertificationsForProfile(tenant.BypassContext(ctx), r.app.DBPool(), profileID)
	if err != nil {
		return nil, err
	}
	return convertEmployeeCertifications(rows), nil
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
		//nolint:nilerr // intentional fallback/not-found return
		return []EmployeeCertificationRecord{}, nil
	}
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID})
	rows, err := hrservice.ListWorkspaceEmployeeCertifications(scoped, r.app.DBPool(), strings.TrimSpace(employeeID), companyIDs)
	if err != nil {
		return nil, err
	}
	return convertEmployeeCertifications(rows), nil
}

func convertEmployeeCertifications(rows []hrservice.EmployeeCertificationRow) []EmployeeCertificationRecord {
	out := make([]EmployeeCertificationRecord, 0, len(rows))
	for _, row := range rows {
		rec := EmployeeCertificationRecord{
			ID:                row.ID,
			TenantID:          row.TenantID,
			TenantName:        row.TenantName,
			CompanyID:         row.CompanyID,
			CompanyName:       row.CompanyName,
			EmployeeID:        row.EmployeeID,
			EmployeeName:      row.EmployeeName,
			ProfileID:         row.ProfileID,
			CredentialID:      row.CredentialID,
			CertificationSlug: row.CertificationSlug,
			Title:             row.Title,
			Issuer:            row.Issuer,
			VerificationCode:  row.VerificationCode,
			IssuedAt:          row.IssuedAt,
			ExpiresAt:         row.ExpiresAt,
			Status:            row.Status,
			UpdatedAt:         row.UpdatedAt,
		}
		if len(row.Metadata) > 0 {
			var m map[string]any
			if err := json.Unmarshal(row.Metadata, &m); err == nil && len(m) > 0 {
				rec.Metadata = m
			}
		}
		out = append(out, rec)
	}
	return out
}
