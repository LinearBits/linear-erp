package types

import (
	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const (
	EntityTrainingCourse     = "TrainingCourse"
	EntityTrainingEnrollment = "TrainingEnrollment"

	FnStartTrainingEnrollment    = "startTrainingEnrollment"
	FnCompleteTrainingEnrollment = "completeTrainingEnrollment"
	FnCancelTrainingEnrollment   = "cancelTrainingEnrollment"
	FnGetMyTraining              = "getMyTraining"
	FnStartMyTrainingEnrollment  = "startMyTrainingEnrollment"
)

// CompleteEnrollmentRequest records a completion: today, unless it names a day.
type CompleteEnrollmentRequest struct {
	ID          string           `json:"id"`
	CompletedAt string           `json:"completed_at,omitempty"`
	Score       *decimal.Decimal `json:"score,omitempty"`
}

// CourseTransitions are the status changes an edit of a course may make.
var CourseTransitions = []pluginkit.StatusTransition{
	{From: "draft", To: "active"},
	{From: "active", To: "retired"},
	{From: "retired", To: "active"},
}

// archiveOnly removes a record by archiving it. A void stores the status
// 'voided', which these tables' status checks refuse.
const archiveOnly = pluginkit.FlagStandardIsolation | pluginkit.FlagArchivable

// PluginSpec describes the training module. A course moves draft -> active ->
// retired (and may be reactivated). An employee's enrolment in an active
// course is assigned, then started, completed or cancelled through its
// functions; completing a course that needs renewal stamps expires_at.
func PluginSpec() entityplugin.Spec {
	return entityplugin.Spec{
		ID:               "training",
		Title:            "LMS & Training",
		Description:      "Training courses and employee enrollments",
		EnabledByDefault: true,
		Entities: []entityplugin.EntitySpec{
			{
				Name:                EntityTrainingCourse,
				Table:               "training_courses",
				PolicyFlags:         archiveOnly,
				AllowedStatuses:     []string{"draft", "active", "retired"},
				DefaultStatus:       "draft",
				RequiredFields:      []string{"course_code", "name"},
				Transitions:         CourseTransitions,
				AllowedFilterFields: []string{"course_code", "course_type"},
				AllowedSortFields:   []string{"course_code"},
			},
			{
				Name:            EntityTrainingEnrollment,
				Table:           "training_enrollments",
				PolicyFlags:     archiveOnly,
				AllowedStatuses: []string{"assigned", "in_progress", "completed", "cancelled"},
				DefaultStatus:   "assigned",
				RequiredFields:  []string{"employee_id", "course_id"},
				Transitions: []pluginkit.StatusTransition{
					{From: "assigned", To: "in_progress"},
					{From: "assigned", To: "completed"},
					{From: "in_progress", To: "completed"},
					{From: "assigned", To: "cancelled"},
					{From: "in_progress", To: "cancelled"},
				},
				RestrictedFields:    []string{"status", "started_at", "completed_at", "expires_at", "score"},
				AllowedFilterFields: []string{"employee_id", "course_id"},
				AllowedSortFields:   []string{"enrolled_at", "due_date", "completed_at", "expires_at"},
			},
		},
		Permissions: []entityplugin.PermissionSpec{
			{Resource: "trainingenrollment", Actions: []string{"edit"}},
		},
		Functions: []string{
			FnStartTrainingEnrollment,
			FnCompleteTrainingEnrollment,
			FnCancelTrainingEnrollment,
			FnGetMyTraining,
			FnStartMyTrainingEnrollment,
		},
	}
}
