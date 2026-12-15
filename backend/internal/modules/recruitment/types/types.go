package types

import (
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const (
	EntityJobPosting     = "JobPosting"
	EntityJobApplication = "JobApplication"

	// FunctionHireApplicant moves an application in offer to hired and creates
	// its Employee in the same transaction.
	FunctionHireApplicant = "hireApplicant"
)

// Application pipeline statuses. hired is set only by hireApplicant.
const (
	ApplicationApplied   = "applied"
	ApplicationScreening = "screening"
	ApplicationInterview = "interview"
	ApplicationOffer     = "offer"
	ApplicationHired     = "hired"
	ApplicationRejected  = "rejected"
)

// archiveOnly removes a record by archiving it. A void stores the status
// 'voided', which these tables' status checks refuse.
const archiveOnly = pluginkit.FlagStandardIsolation | pluginkit.FlagArchivable

// PluginSpec returns the recruitment entityplugin registration spec.
// Recruitment has bespoke interviewcanvas HTTP routes mounted in module.go —
// it exceeds the pure CRUD+validation promoted tier.
func PluginSpec() entityplugin.Spec {
	return entityplugin.Spec{
		ID:               "recruitment",
		Title:            "Applicant Tracking",
		Description:      "Job postings and the applications made to them",
		Requires:         []pluginkit.Capability{plugincaps.CapAuthorization},
		CatalogStatus:    "production",
		EnabledByDefault: true,
		Permissions:      []entityplugin.PermissionSpec{{Resource: "jobapplication", Actions: []string{"edit"}}},
		Entities: []entityplugin.EntitySpec{
			{
				Name:            EntityJobPosting,
				Table:           "job_postings",
				PolicyFlags:     archiveOnly,
				RequiredFields:  []string{"name"},
				AllowedStatuses: []string{"draft", "active", "inactive"},
				DefaultStatus:   "draft",
			},
			{
				Name:            EntityJobApplication,
				Table:           "job_applications",
				PolicyFlags:     archiveOnly,
				AllowedStatuses: []string{ApplicationApplied, ApplicationScreening, ApplicationInterview, ApplicationOffer, ApplicationHired, ApplicationRejected},
				DefaultStatus:   ApplicationApplied,
				RequiredFields:  []string{"candidate_name", "candidate_email", "job_posting_id"},
				// Written only by hireApplicant.
				RestrictedFields: []string{"employee_id", "hired_at"},
				Transitions: []pluginkit.StatusTransition{
					{From: ApplicationOffer, To: ApplicationHired},
				},
			},
		},
		Functions: []string{FunctionHireApplicant},
	}
}
