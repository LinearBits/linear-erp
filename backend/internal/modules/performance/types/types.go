package types

import (
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const (
	EntityPerformanceReview = "PerformanceReview"
	EntityPerformanceGoal   = "PerformanceGoal"

	FnSubmitPerformanceReview      = "submitPerformanceReview"
	FnApprovePerformanceReview     = "approvePerformanceReview"
	FnRejectPerformanceReview      = "rejectPerformanceReview"
	FnAcknowledgePerformanceReview = "acknowledgePerformanceReview"
	FnGetMyReviews                 = "getMyReviews"
	FnGetPerformanceReviewActor    = "getPerformanceReviewActor"
)

// PluginSpec describes the performance module. Goals are edited directly
// (draft -> active -> completed | cancelled). A review is written as a draft,
// submitted by its reviewer, approved (or sent back) by someone holding
// performance_review:approve and finally acknowledged by the reviewee; nobody
// submits, approves or rejects a review of themselves. Every employee reads
// their own approved reviews and acknowledges them from My Profile
// (getMyReviews), with or without performance_review:view.
// GoalTransitions are the status changes an edit of a goal may make;
// completed and cancelled goals are final.
var GoalTransitions = []pluginkit.StatusTransition{
	{From: "draft", To: "active"},
	{From: "draft", To: "cancelled"},
	{From: "active", To: "completed"},
	{From: "active", To: "cancelled"},
}

// archiveOnly removes a record by archiving it. A void stores the status
// 'voided', which these tables' status checks refuse.
const archiveOnly = pluginkit.FlagStandardIsolation | pluginkit.FlagArchivable

func PluginSpec() entityplugin.Spec {
	return entityplugin.Spec{
		ID:               "performance",
		Title:            "Performance Reviews",
		Description:      "Employee goals and performance reviews",
		Requires:         []pluginkit.Capability{plugincaps.CapAuthorization},
		EnabledByDefault: true,
		Entities: []entityplugin.EntitySpec{
			{
				Name:            EntityPerformanceReview,
				Table:           "performance_reviews",
				PolicyFlags:     archiveOnly,
				AllowedStatuses: []string{"draft", "submitted", "approved", "acknowledged"},
				DefaultStatus:   "draft",
				RequiredFields:  []string{"employee_id", "reviewer_id", "review_period_start", "review_period_end"},
				Transitions: []pluginkit.StatusTransition{
					{From: "draft", To: "submitted"},
					{From: "submitted", To: "approved"},
					{From: "submitted", To: "draft"},
					{From: "approved", To: "acknowledged"},
				},
				RestrictedFields: []string{
					"status", "submitted_at", "approved_at", "approved_by_id", "acknowledged_at", "rejection_reason",
				},
				AllowedFilterFields: []string{"employee_id", "reviewer_id"},
				AllowedSortFields:   []string{"review_period_start", "review_period_end", "review_date"},
			},
			{
				Name:                EntityPerformanceGoal,
				Table:               "performance_goals",
				PolicyFlags:         archiveOnly,
				AllowedStatuses:     []string{"draft", "active", "completed", "cancelled"},
				DefaultStatus:       "draft",
				RequiredFields:      []string{"employee_id", "name"},
				Transitions:         GoalTransitions,
				AllowedFilterFields: []string{"employee_id"},
				AllowedSortFields:   []string{"due_date", "name"},
			},
		},
		Permissions: []entityplugin.PermissionSpec{
			{Resource: "performancereview", Actions: []string{"view", "edit", "approve"}},
		},
		Functions: []string{
			FnSubmitPerformanceReview,
			FnApprovePerformanceReview,
			FnRejectPerformanceReview,
			FnAcknowledgePerformanceReview,
			FnGetMyReviews,
			FnGetPerformanceReviewActor,
		},
	}
}
