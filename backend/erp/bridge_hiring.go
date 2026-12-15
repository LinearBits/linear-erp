package erp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	recruitmenttypes "github.com/LinearBits/linear-erp/internal/modules/recruitment/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-bits/shared/erpcontract"
)

// JobsExternalSource marks the job postings and applications LinearBits Jobs
// mirrors into a linked workspace (external_source).
const JobsExternalSource = erpcontract.JobsExternalSource

// ErrJobsPostingNotMirrored is returned for an application whose posting has
// not been mirrored into the workspace yet.
var ErrJobsPostingNotMirrored = erpcontract.ErrJobsPostingNotMirrored

type (
	JobsPostingMirror           = erpcontract.JobsPostingMirror
	JobsApplicationMirror       = erpcontract.JobsApplicationMirror
	JobsApplicationMirrorResult = erpcontract.JobsApplicationMirrorResult
)

var mirrorableApplicationStatus = map[string]bool{
	recruitmenttypes.ApplicationApplied:   true,
	recruitmenttypes.ApplicationScreening: true,
	recruitmenttypes.ApplicationInterview: true,
	recruitmenttypes.ApplicationOffer:     true,
	recruitmenttypes.ApplicationRejected:  true,
}

func (r *Runtime) scopedTx(ctx context.Context, tenantID, companyID string, fn func(ctx context.Context, q db.Tx) error) error {
	if r == nil || r.app == nil || r.app.ModuleServices() == nil {
		return fmt.Errorf("erp runtime is not initialized")
	}
	txMgr := r.app.ModuleServices().Deps.TxMgr
	if txMgr == nil {
		return fmt.Errorf("erp runtime is not initialized")
	}
	if nullableUUID(tenantID) == nil || strings.TrimSpace(companyID) == "" {
		return fmt.Errorf("erp: a tenant and company are required")
	}
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	return txMgr.WithTx(scoped, fn)
}

// UpsertJobsPosting creates or updates the company's JobPosting for a Jobs
// posting, keyed by (tenant, linear_jobs, posting id), and returns its ID. A
// posting mirrored once keeps its company.
func (r *Runtime) UpsertJobsPosting(ctx context.Context, p JobsPostingMirror) (string, error) {
	externalID := strings.TrimSpace(p.ExternalID)
	if externalID == "" {
		return "", fmt.Errorf("erp: a Jobs posting ID is required")
	}
	status := strings.TrimSpace(p.Status)
	switch status {
	case "draft", "active", "inactive":
	default:
		status = "draft"
	}
	currency := strings.ToUpper(strings.TrimSpace(p.Currency))
	if currency == "" {
		currency = "USD"
	}
	var postingID string
	err := r.scopedTx(ctx, p.TenantID, p.CompanyID, func(txCtx context.Context, _ db.Tx) error {
		q := db.TxFromContext(txCtx)
		var posted *string
		if p.Posted != nil && !p.Posted.IsZero() {
			day := companyday.TodayString(txCtx, r.app.ModuleServices().Deps.CRUD, p.CompanyID, *p.Posted)
			posted = &day
		}
		var inserted bool
		var before map[string]any
		var previous, storedCompany string
		err := q.QueryRow(txCtx, `
			SELECT id, status, company_id FROM job_postings
			 WHERE tenant_id = $1::uuid AND external_source = $2 AND external_id = $3
			 FOR UPDATE`, p.TenantID, JobsExternalSource, externalID).Scan(&postingID, &previous, &storedCompany)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			postingID = uuid.NewString()
			tag, err := q.Exec(txCtx, `
				INSERT INTO job_postings (
				  id, tenant_id, company_id, name, description, status, department, location,
				  employment_type, salary_min, salary_max, currency, posted_date,
				  external_source, external_id, created_at, updated_at)
				VALUES ($1, $2::uuid, $3, $4, NULLIF($5, ''), $6, NULLIF($7, ''), NULLIF($8, ''),
				  NULLIF($9, ''), $10, $11, $12, $13::date, $14, $15, now(), now())
				ON CONFLICT (tenant_id, external_source, external_id)
				  WHERE external_source IS NOT NULL AND external_id IS NOT NULL
				DO NOTHING`,
				postingID, p.TenantID, p.CompanyID, p.Title, p.Description, status, p.Department, p.Location,
				erpEmploymentType(p.EmploymentType), p.SalaryMin, p.SalaryMax, currency, posted,
				JobsExternalSource, externalID)
			if err != nil {
				return fmt.Errorf("erp mirror job posting: %w", err)
			}
			if tag.RowsAffected() == 0 {
				return fmt.Errorf("erp mirror job posting: a concurrent mirror won; retry")
			}
			inserted = true
		case err != nil:
			return fmt.Errorf("erp load mirrored job posting: %w", err)
		default:
			if storedCompany != p.CompanyID {
				return fmt.Errorf("erp: the Jobs posting is already mirrored into another company")
			}
			before = map[string]any{"status": previous}
			if _, err := q.Exec(txCtx, `
				UPDATE job_postings
				   SET name = $2, description = NULLIF($3, ''), status = $4, department = NULLIF($5, ''),
				       location = NULLIF($6, ''), employment_type = NULLIF($7, ''), salary_min = $8,
				       salary_max = $9, currency = $10, posted_date = COALESCE($11::date, posted_date),
				       updated_at = now()
				 WHERE id = $1`,
				postingID, p.Title, p.Description, status, p.Department, p.Location,
				erpEmploymentType(p.EmploymentType), p.SalaryMin, p.SalaryMax, currency, posted); err != nil {
				return fmt.Errorf("erp update mirrored job posting: %w", err)
			}
		}
		row := map[string]any{
			"id": postingID, "tenant_id": p.TenantID, "company_id": p.CompanyID, "name": p.Title,
			"status": status, "external_source": JobsExternalSource, "external_id": externalID,
		}
		if inserted {
			return crud.PublishCreated(txCtx, recruitmenttypes.EntityJobPosting, postingID, row)
		}
		return crud.PublishStatusChange(txCtx, recruitmenttypes.EntityJobPosting, postingID, before, row)
	})
	if err != nil {
		return "", err
	}
	return postingID, nil
}

// UpsertJobsApplication creates or updates the company's JobApplication for a
// Jobs applicant, keyed by (tenant, linear_jobs, submission id). The posting
// must be mirrored first. A hired application is the ERP's record of an
// employee's hire and is left as it is.
func (r *Runtime) UpsertJobsApplication(ctx context.Context, a JobsApplicationMirror) (*JobsApplicationMirrorResult, error) {
	externalID := strings.TrimSpace(a.ExternalID)
	if externalID == "" || strings.TrimSpace(a.PostingExternalID) == "" {
		return nil, fmt.Errorf("erp: Jobs submission and posting IDs are required")
	}
	status := strings.TrimSpace(a.Status)
	if !mirrorableApplicationStatus[status] {
		return nil, fmt.Errorf("erp: %q is not a status a mirror may set", status)
	}
	name := strings.TrimSpace(a.CandidateName)
	email := strings.ToLower(strings.TrimSpace(a.CandidateEmail))
	if name == "" {
		name = email
	}
	if name == "" || email == "" {
		return nil, fmt.Errorf("erp: a candidate name and email are required")
	}
	applied := a.AppliedOn
	if applied.IsZero() {
		applied = time.Now().UTC()
	}
	var result JobsApplicationMirrorResult
	err := r.scopedTx(ctx, a.TenantID, a.CompanyID, func(txCtx context.Context, _ db.Tx) error {
		result = JobsApplicationMirrorResult{}
		q := db.TxFromContext(txCtx)
		appliedDate := companyday.TodayString(txCtx, r.app.ModuleServices().Deps.CRUD, a.CompanyID, applied)
		var postingID string
		err := q.QueryRow(txCtx, `
			SELECT id FROM job_postings
			 WHERE tenant_id = $1::uuid AND external_source = $2 AND external_id = $3 AND company_id = $4`,
			a.TenantID, JobsExternalSource, strings.TrimSpace(a.PostingExternalID), a.CompanyID).Scan(&postingID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrJobsPostingNotMirrored
		}
		if err != nil {
			return fmt.Errorf("erp load mirrored posting: %w", err)
		}

		applicationID := uuid.NewString()
		tag, err := q.Exec(txCtx, `
			INSERT INTO job_applications (
			  id, tenant_id, company_id, name, status, job_posting_id, candidate_name,
			  candidate_email, resume_url, applied_date, external_source, external_id,
			  created_at, updated_at)
			SELECT $1, $2::uuid, p.company_id, $4, $5, p.id, $4, $6, NULLIF($7, ''), $8::date, $9, $10, now(), now()
			  FROM job_postings p WHERE p.id = $3
			ON CONFLICT (tenant_id, external_source, external_id)
			  WHERE external_source IS NOT NULL AND external_id IS NOT NULL
			DO NOTHING`,
			applicationID, a.TenantID, postingID, name, status, email, a.ApplicantURL, appliedDate,
			JobsExternalSource, externalID)
		if err != nil {
			return fmt.Errorf("erp mirror job application: %w", err)
		}
		if tag.RowsAffected() == 1 {
			result = JobsApplicationMirrorResult{ApplicationID: applicationID, Status: status, Created: true}
			return crud.PublishCreated(txCtx, recruitmenttypes.EntityJobApplication, applicationID, map[string]any{
				"id": applicationID, "tenant_id": a.TenantID, "company_id": a.CompanyID, "status": status,
				"job_posting_id": postingID, "external_source": JobsExternalSource, "external_id": externalID,
			})
		}

		var stored, storedPosting, storedCompany string
		if err := q.QueryRow(txCtx, `
			SELECT id, status, job_posting_id, company_id FROM job_applications
			 WHERE tenant_id = $1::uuid AND external_source = $2 AND external_id = $3
			 FOR UPDATE`, a.TenantID, JobsExternalSource, externalID).Scan(&applicationID, &stored, &storedPosting, &storedCompany); err != nil {
			return fmt.Errorf("erp load mirrored application: %w", err)
		}
		if storedPosting != postingID || storedCompany != a.CompanyID {
			return fmt.Errorf("erp: the Jobs submission is already mirrored for another posting")
		}
		result = JobsApplicationMirrorResult{ApplicationID: applicationID, Status: stored}
		if stored == recruitmenttypes.ApplicationHired {
			return nil
		}
		if _, err := q.Exec(txCtx, `
			UPDATE job_applications
			   SET name = $2, candidate_name = $2, candidate_email = $3, resume_url = NULLIF($4, ''),
			       status = $5, updated_at = now()
			 WHERE id = $1`, applicationID, name, email, a.ApplicantURL, status); err != nil {
			return fmt.Errorf("erp update mirrored application: %w", err)
		}
		result.Status = status
		return crud.PublishStatusChange(txCtx, recruitmenttypes.EntityJobApplication, applicationID,
			map[string]any{"status": stored},
			map[string]any{
				"id": applicationID, "tenant_id": a.TenantID, "company_id": a.CompanyID, "status": status,
				"external_source": JobsExternalSource, "external_id": externalID,
			})
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// HiredJobsApplications returns which of these Jobs submission IDs the
// workspace has hired (its mirrored application's status is hired).
func (r *Runtime) HiredJobsApplications(ctx context.Context, tenantID string, externalIDs []string) ([]string, error) {
	return r.hiredJobsApplications(ctx, tenantID, "", externalIDs)
}

// HiredJobsApplicationsForCompany reads only the applications mirrored to the linked company.
func (r *Runtime) HiredJobsApplicationsForCompany(ctx context.Context, tenantID, companyID string, externalIDs []string) ([]string, error) {
	if strings.TrimSpace(companyID) == "" {
		return []string{}, nil
	}
	return r.hiredJobsApplications(ctx, tenantID, companyID, externalIDs)
}

func (r *Runtime) hiredJobsApplications(ctx context.Context, tenantID, companyID string, externalIDs []string) ([]string, error) {
	if r == nil || r.app == nil || r.app.DBPool() == nil || nullableUUID(tenantID) == nil || len(externalIDs) == 0 {
		return []string{}, nil
	}
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	rows, err := r.app.DBPool().Query(scoped, `
		SELECT external_id FROM job_applications
		 WHERE tenant_id = $1::uuid AND external_source = $2 AND external_id = ANY($3::text[])
		   AND status = 'hired' AND ($4 = '' OR company_id = $4)
		 ORDER BY external_id`, tenantID, JobsExternalSource, externalIDs, companyID)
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

// JobsApplicationForEvent resolves an ERP record event to the Jobs submission
// it mirrors: the submission ID and whether the workspace has hired it. A
// record that is no mirrored application returns "".
func (r *Runtime) JobsApplicationForEvent(ctx context.Context, tenantID, entityID string) (string, bool, error) {
	externalID, _, hired, err := r.JobsApplicationCompanyForEvent(ctx, tenantID, entityID)
	return externalID, hired, err
}

// JobsApplicationCompanyForEvent resolves a mirrored application with its stored company.
func (r *Runtime) JobsApplicationCompanyForEvent(ctx context.Context, tenantID, entityID string) (externalID, companyID string, hired bool, err error) {
	if r == nil || r.app == nil || r.app.DBPool() == nil || nullableUUID(tenantID) == nil || strings.TrimSpace(entityID) == "" {
		return "", "", false, nil
	}
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID})
	var status string
	err = r.app.DBPool().QueryRow(scoped, `
		SELECT external_id, company_id, status FROM job_applications
		 WHERE tenant_id = $1::uuid AND id = $2 AND external_source = $3`,
		tenantID, strings.TrimSpace(entityID), JobsExternalSource).Scan(&externalID, &companyID, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, fmt.Errorf("erp load mirrored application: %w", err)
	}
	return externalID, companyID, status == recruitmenttypes.ApplicationHired, nil
}

// erpEmploymentType maps a Jobs employment type onto the JobPosting one.
func erpEmploymentType(jobsType string) string {
	switch strings.TrimSpace(jobsType) {
	case "full_time", "part_time", "contract":
		return strings.TrimSpace(jobsType)
	case "temporary":
		return "contract"
	case "internship":
		return "intern"
	}
	return ""
}
