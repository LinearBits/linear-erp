package types

import (
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const (
	EntityBenefitPlan       = "BenefitPlan"
	EntityBenefitEnrollment = "BenefitEnrollment"

	FnTerminateBenefitEnrollment = "terminateBenefitEnrollment"
)

// TerminateEnrollmentRequest ends an employee's cover on a day.
type TerminateEnrollmentRequest struct {
	ID      string `json:"id"`
	EndDate string `json:"end_date"`
	Reason  string `json:"reason,omitempty"`
}

// PluginSpec describes the benefits module. Plan and enrolment costs are
// monthly amounts in the company currency. A plan moves draft -> active ->
// retired (and may be reactivated); an enrolment is active until
// terminateBenefitEnrollment ends it on a given date.
// PlanTransitions are the status changes an edit of a plan may make.
var PlanTransitions = []pluginkit.StatusTransition{
	{From: "draft", To: "active"},
	{From: "active", To: "retired"},
	{From: "retired", To: "active"},
}

// archiveOnly removes a record by archiving it. A void stores the status
// 'voided', which these tables' status checks refuse.
const archiveOnly = pluginkit.FlagStandardIsolation | pluginkit.FlagArchivable

func PluginSpec() entityplugin.Spec {
	return entityplugin.Spec{
		ID:               "benefits",
		Title:            "Employee Benefits",
		Description:      "Benefit plans and employee enrollments",
		EnabledByDefault: true,
		Entities: []entityplugin.EntitySpec{
			{
				Name:                EntityBenefitPlan,
				Table:               "benefit_plans",
				PolicyFlags:         archiveOnly,
				AllowedStatuses:     []string{"draft", "active", "retired"},
				DefaultStatus:       "draft",
				RequiredFields:      []string{"plan_code", "name"},
				Transitions:         PlanTransitions,
				AllowedFilterFields: []string{"plan_code", "plan_type"},
			},
			{
				Name:                EntityBenefitEnrollment,
				Table:               "benefit_enrollments",
				PolicyFlags:         archiveOnly,
				AllowedStatuses:     []string{"active", "terminated"},
				DefaultStatus:       "active",
				RequiredFields:      []string{"employee_id", "benefit_plan_id", "enrollment_date"},
				Transitions:         []pluginkit.StatusTransition{{From: "active", To: "terminated"}},
				RestrictedFields:    []string{"status", "end_date", "termination_reason"},
				AllowedFilterFields: []string{"employee_id", "benefit_plan_id"},
				AllowedSortFields:   []string{"enrollment_date", "end_date"},
			},
		},
		// Function permissions use the canonical RBAC resource keys.
		Permissions: []entityplugin.PermissionSpec{
			{Resource: "benefitenrollment", Actions: []string{"edit", "archive", "restore"}},
		},
		Functions: []string{FnTerminateBenefitEnrollment},
	}
}
