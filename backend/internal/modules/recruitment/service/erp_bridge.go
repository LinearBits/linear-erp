package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/recruitment/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ErrMirroredPostingNotFound is returned when mirroring an application whose
// posting has not been mirrored into the workspace company yet.
var ErrMirroredPostingNotFound = errors.New("mirrored job posting not found")

// MirroredPostingParams holds the normalized columns written to job_postings
// by the Jobs mirror bridge.
type MirroredPostingParams struct {
	TenantID       string
	CompanyID      string
	Title          string
	Description    string
	Status         string
	Department     string
	Location       string
	EmploymentType string
	SalaryMin      *int
	SalaryMax      *int
	Currency       string
	Posted         *string
	ExternalSource string
	ExternalID     string
}

// MirroredPostingResult reports the upserted posting ID and whether it was
// newly inserted (or its prior status when updated).
type MirroredPostingResult struct {
	PostingID      string
	Inserted       bool
	PreviousStatus string
}

// MirroredApplicationParams holds the normalized columns written to
// job_applications by the Jobs mirror bridge.
type MirroredApplicationParams struct {
	TenantID          string
	CompanyID         string
	PostingExternalID string
	Name              string
	Status            string
	Email             string
	ApplicantURL      string
	AppliedDate       string
	ExternalSource    string
	ExternalID        string
}

// MirroredApplicationResult reports the upserted application state.
type MirroredApplicationResult struct {
	ApplicationID  string
	PostingID      string
	Status         string
	PreviousStatus string
	Created        bool
	AlreadyHired   bool
}

// UpsertMirroredJobPosting inserts or updates a mirrored job posting within q.
func UpsertMirroredJobPosting(ctx context.Context, q pgx.Tx, p MirroredPostingParams) (MirroredPostingResult, error) {
	var res MirroredPostingResult
	var storedCompany string
	err := q.QueryRow(ctx, `
		SELECT id, status, company_id FROM job_postings
		 WHERE tenant_id = $1::uuid AND external_source = $2 AND external_id = $3
		 FOR UPDATE`, p.TenantID, p.ExternalSource, p.ExternalID).Scan(&res.PostingID, &res.PreviousStatus, &storedCompany)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		res.PostingID = uuid.NewString()
		tag, err := q.Exec(ctx, `
			INSERT INTO job_postings (
			  id, tenant_id, company_id, name, description, status, department, location,
			  employment_type, salary_min, salary_max, currency, posted_date,
			  external_source, external_id, created_at, updated_at)
			VALUES ($1, $2::uuid, $3, $4, NULLIF($5, ''), $6, NULLIF($7, ''), NULLIF($8, ''),
			  NULLIF($9, ''), $10, $11, $12, $13::date, $14, $15, now(), now())
			ON CONFLICT (tenant_id, external_source, external_id)
			  WHERE external_source IS NOT NULL AND external_id IS NOT NULL
			DO NOTHING`,
			res.PostingID, p.TenantID, p.CompanyID, p.Title, p.Description, p.Status, p.Department, p.Location,
			p.EmploymentType, p.SalaryMin, p.SalaryMax, p.Currency, p.Posted,
			p.ExternalSource, p.ExternalID)
		if err != nil {
			return MirroredPostingResult{}, fmt.Errorf("erp mirror job posting: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return MirroredPostingResult{}, fmt.Errorf("erp mirror job posting: a concurrent mirror won; retry")
		}
		res.Inserted = true
		wsCtx := tenant.WithScope(rulehooks.Settled(ctx), tenant.Scope{TenantID: p.TenantID, CompanyID: p.CompanyID})
		if pubErr := crud.PublishCreated(wsCtx, "JobPosting", res.PostingID, map[string]any{
			"id": res.PostingID, "tenant_id": p.TenantID, "company_id": p.CompanyID,
			"name": p.Title, "status": p.Status, "external_source": p.ExternalSource, "external_id": p.ExternalID,
		}); pubErr != nil {
			return MirroredPostingResult{}, fmt.Errorf("erp announce mirrored job posting: %w", pubErr)
		}
	case err != nil:
		return MirroredPostingResult{}, fmt.Errorf("erp load mirrored job posting: %w", err)
	default:
		if storedCompany != p.CompanyID {
			return MirroredPostingResult{}, fmt.Errorf("erp: the Jobs posting is already mirrored into another company")
		}
		if _, err := q.Exec(ctx, `
			UPDATE job_postings
			   SET name = $2, description = NULLIF($3, ''), status = $4, department = NULLIF($5, ''),
			       location = NULLIF($6, ''), employment_type = NULLIF($7, ''), salary_min = $8,
			       salary_max = $9, currency = $10, posted_date = COALESCE($11::date, posted_date),
			       updated_at = now()
			 WHERE id = $1`,
			res.PostingID, p.Title, p.Description, p.Status, p.Department, p.Location,
			p.EmploymentType, p.SalaryMin, p.SalaryMax, p.Currency, p.Posted); err != nil {
			return MirroredPostingResult{}, fmt.Errorf("erp update mirrored job posting: %w", err)
		}
		wsCtx := tenant.WithScope(rulehooks.Settled(ctx), tenant.Scope{TenantID: p.TenantID, CompanyID: p.CompanyID})
		if pubErr := crud.PublishUpdated(wsCtx, "JobPosting", res.PostingID,
			map[string]any{"id": res.PostingID, "status": res.PreviousStatus},
			map[string]any{"id": res.PostingID, "tenant_id": p.TenantID, "company_id": p.CompanyID, "name": p.Title, "status": p.Status},
		); pubErr != nil {
			return MirroredPostingResult{}, fmt.Errorf("erp announce mirrored job posting update: %w", pubErr)
		}
	}
	return res, nil
}

// UpsertMirroredJobApplication inserts or updates a mirrored job application
// within q, leaving hired applications untouched.
func UpsertMirroredJobApplication(ctx context.Context, q pgx.Tx, p MirroredApplicationParams) (MirroredApplicationResult, error) {
	var postingID string
	err := q.QueryRow(ctx, `
		SELECT id FROM job_postings
		 WHERE tenant_id = $1::uuid AND external_source = $2 AND external_id = $3 AND company_id = $4`,
		p.TenantID, p.ExternalSource, p.PostingExternalID, p.CompanyID).Scan(&postingID)
	if errors.Is(err, pgx.ErrNoRows) {
		return MirroredApplicationResult{}, ErrMirroredPostingNotFound
	}
	if err != nil {
		return MirroredApplicationResult{}, fmt.Errorf("erp load mirrored posting: %w", err)
	}

	applicationID := uuid.NewString()
	tag, err := q.Exec(ctx, `
		INSERT INTO job_applications (
		  id, tenant_id, company_id, name, status, job_posting_id, candidate_name,
		  candidate_email, resume_url, applied_date, external_source, external_id,
		  created_at, updated_at)
		SELECT $1, $2::uuid, p.company_id, $4, $5, p.id, $4, $6, NULLIF($7, ''), $8::date, $9, $10, now(), now()
		  FROM job_postings p WHERE p.id = $3
		ON CONFLICT (tenant_id, external_source, external_id)
		  WHERE external_source IS NOT NULL AND external_id IS NOT NULL
		DO NOTHING`,
		applicationID, p.TenantID, postingID, p.Name, p.Status, p.Email, p.ApplicantURL, p.AppliedDate,
		p.ExternalSource, p.ExternalID)
	if err != nil {
		return MirroredApplicationResult{}, fmt.Errorf("erp mirror job application: %w", err)
	}
	if tag.RowsAffected() == 1 {
		wsCtx := tenant.WithScope(rulehooks.Settled(ctx), tenant.Scope{TenantID: p.TenantID, CompanyID: p.CompanyID})
		if pubErr := crud.PublishCreated(wsCtx, "JobApplication", applicationID, map[string]any{
			"id": applicationID, "tenant_id": p.TenantID, "company_id": p.CompanyID,
			"job_posting_id": postingID, "name": p.Name, "status": p.Status,
			"external_source": p.ExternalSource, "external_id": p.ExternalID,
		}); pubErr != nil {
			return MirroredApplicationResult{}, fmt.Errorf("erp announce mirrored job application: %w", pubErr)
		}
		return MirroredApplicationResult{
			ApplicationID: applicationID,
			PostingID:     postingID,
			Status:        p.Status,
			Created:       true,
		}, nil
	}

	var stored, storedPosting, storedCompany string
	if err := q.QueryRow(ctx, `
		SELECT id, status, job_posting_id, company_id FROM job_applications
		 WHERE tenant_id = $1::uuid AND external_source = $2 AND external_id = $3
		 FOR UPDATE`, p.TenantID, p.ExternalSource, p.ExternalID).Scan(&applicationID, &stored, &storedPosting, &storedCompany); err != nil {
		return MirroredApplicationResult{}, fmt.Errorf("erp load mirrored application: %w", err)
	}
	if storedPosting != postingID || storedCompany != p.CompanyID {
		return MirroredApplicationResult{}, fmt.Errorf("erp: the Jobs submission is already mirrored for another posting")
	}
	if stored == types.ApplicationHired {
		return MirroredApplicationResult{
			ApplicationID:  applicationID,
			PostingID:      postingID,
			Status:         stored,
			PreviousStatus: stored,
			AlreadyHired:   true,
		}, nil
	}
	if _, err := q.Exec(ctx, `
		UPDATE job_applications
		   SET name = $2, candidate_name = $2, candidate_email = $3, resume_url = NULLIF($4, ''),
		       status = $5, updated_at = now()
		 WHERE id = $1`, applicationID, p.Name, p.Email, p.ApplicantURL, p.Status); err != nil {
		return MirroredApplicationResult{}, fmt.Errorf("erp update mirrored application: %w", err)
	}
	wsCtx := tenant.WithScope(rulehooks.Settled(ctx), tenant.Scope{TenantID: p.TenantID, CompanyID: p.CompanyID})
	if pubErr := crud.PublishUpdated(wsCtx, "JobApplication", applicationID,
		map[string]any{"id": applicationID, "status": stored},
		map[string]any{"id": applicationID, "tenant_id": p.TenantID, "company_id": p.CompanyID, "job_posting_id": postingID, "name": p.Name, "status": p.Status},
	); pubErr != nil {
		return MirroredApplicationResult{}, fmt.Errorf("erp announce mirrored application update: %w", pubErr)
	}
	return MirroredApplicationResult{
		ApplicationID:  applicationID,
		PostingID:      postingID,
		Status:         p.Status,
		PreviousStatus: stored,
	}, nil
}

// ListHiredMirroredApplications returns the subset of externalIDs whose
// mirrored application has status 'hired'.
func ListHiredMirroredApplications(ctx context.Context, pool db.Pool, tenantID, companyID, externalSource string, externalIDs []string) ([]string, error) {
	rows, err := pool.Query(ctx, `
		SELECT external_id FROM job_applications
		 WHERE tenant_id = $1::uuid AND external_source = $2 AND external_id = ANY($3::text[])
		   AND status = 'hired' AND ($4 = '' OR company_id = $4)
		 ORDER BY external_id`, tenantID, externalSource, externalIDs, companyID)
	if err != nil {
		return nil, fmt.Errorf("erp hired jobs applications: %w", err)
	}
	defer rows.Close()
	out := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// LookupMirroredJobApplication resolves a mirrored application entity ID to
// its external ID, company ID, and status.
func LookupMirroredJobApplication(ctx context.Context, pool db.Pool, tenantID, entityID, externalSource string) (externalID, companyID, status string, found bool, err error) {
	err = pool.QueryRow(ctx, `
		SELECT external_id, company_id, status FROM job_applications
		 WHERE tenant_id = $1::uuid AND id = $2 AND external_source = $3`,
		tenantID, entityID, externalSource).Scan(&externalID, &companyID, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", "", false, nil
	}
	if err != nil {
		return "", "", "", false, fmt.Errorf("erp load mirrored application: %w", err)
	}
	return externalID, companyID, status, true, nil
}
