package erp

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/LinearBits/linear-bits/shared/erpcontract"

	recruitmentservice "github.com/LinearBits/linear-erp/internal/modules/recruitment/service"
	recruitmenttypes "github.com/LinearBits/linear-erp/internal/modules/recruitment/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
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
		res, err := recruitmentservice.UpsertMirroredJobPosting(txCtx, q, recruitmentservice.MirroredPostingParams{
			TenantID:       p.TenantID,
			CompanyID:      p.CompanyID,
			Title:          p.Title,
			Description:    p.Description,
			Status:         status,
			Department:     p.Department,
			Location:       p.Location,
			EmploymentType: erpEmploymentType(p.EmploymentType),
			SalaryMin:      p.SalaryMin,
			SalaryMax:      p.SalaryMax,
			Currency:       currency,
			Posted:         posted,
			ExternalSource: JobsExternalSource,
			ExternalID:     externalID,
		})
		if err != nil {
			return err
		}
		postingID = res.PostingID
		return r.announceMirrored(txCtx, recruitmenttypes.EntityJobPosting, postingID, res.Inserted, res.PreviousStatus)
	})
	if err != nil {
		return "", err
	}
	return postingID, nil
}

// announceMirrored tells the company's workflows what became of a posting or an
// application. It has happened in Jobs, so none of the company's rules is asked.
func (r *Runtime) announceMirrored(ctx context.Context, entity, id string, created bool, previousStatus string) error {
	row, err := r.app.ModuleServices().Deps.CRUD.Get(ctx, entity, id)
	if err != nil {
		return fmt.Errorf("read the mirrored %s: %w", entity, err)
	}
	if created {
		return crud.PublishCreated(rulehooks.Settled(ctx), entity, id, row)
	}
	before := maps.Clone(row)
	before["status"] = previousStatus
	return crud.PublishStatusChange(rulehooks.Settled(ctx), entity, id, before, row)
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
		res, err := recruitmentservice.UpsertMirroredJobApplication(txCtx, q, recruitmentservice.MirroredApplicationParams{
			TenantID:          a.TenantID,
			CompanyID:         a.CompanyID,
			PostingExternalID: strings.TrimSpace(a.PostingExternalID),
			Name:              name,
			Status:            status,
			Email:             email,
			ApplicantURL:      a.ApplicantURL,
			AppliedDate:       appliedDate,
			ExternalSource:    JobsExternalSource,
			ExternalID:        externalID,
		})
		if errors.Is(err, recruitmentservice.ErrMirroredPostingNotFound) {
			return ErrJobsPostingNotMirrored
		}
		if err != nil {
			return err
		}
		result = JobsApplicationMirrorResult{ApplicationID: res.ApplicationID, Status: res.Status, Created: res.Created}
		if res.AlreadyHired {
			return nil
		}
		return r.announceMirrored(txCtx, recruitmenttypes.EntityJobApplication, res.ApplicationID, res.Created, res.PreviousStatus)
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
	return recruitmentservice.ListHiredMirroredApplications(scoped, r.app.DBPool(), tenantID, companyID, JobsExternalSource, externalIDs)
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
	var found bool
	externalID, companyID, status, found, err = recruitmentservice.LookupMirroredJobApplication(scoped, r.app.DBPool(), tenantID, strings.TrimSpace(entityID), JobsExternalSource)
	if err != nil || !found {
		return "", "", false, err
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
