package service

import (
	"context"
	"maps"
	"slices"
	"time"

	performancetypes "github.com/LinearBits/linear-erp/internal/modules/performance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/entityid"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// myReviewLimit bounds the reviews My Profile lists.
const myReviewLimit = 100

// myReviewStatuses are the reviews an employee sees of their own: approved
// ones, to acknowledge, and acknowledged ones. Drafts and submitted reviews
// are still the reviewer's and the approver's to change.
var myReviewStatuses = map[string]bool{"approved": true, "acknowledged": true}

var myReviewFields = []string{
	"id", "employee_id", "reviewer_id", "name", "description", "status", "review_period_start",
	"review_period_end", "review_date", "overall_score", "approved_at", "acknowledged_at",
}

// MyReview is one of the caller's own reviews as My Profile shows it.
type MyReview struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	Description       string   `json:"description"`
	Status            string   `json:"status"`
	ReviewerName      string   `json:"reviewer_name"`
	ReviewPeriodStart string   `json:"review_period_start"`
	ReviewPeriodEnd   string   `json:"review_period_end"`
	ReviewDate        string   `json:"review_date,omitempty"`
	OverallScore      *float64 `json:"overall_score"`
	ApprovedAt        string   `json:"approved_at,omitempty"`
	AcknowledgedAt    string   `json:"acknowledged_at,omitempty"`
}

// GetMyReviews lists the caller's own approved and acknowledged performance
// reviews, newest period first, so every employee can read and acknowledge
// theirs without performance_review:view. Only the caller's employee record
// in the current company is ever read. Payload: {}.
func (s *Service) GetMyReviews(ctx context.Context, _ map[string]any) (any, error) {
	scope := tenant.FromContext(ctx)
	if scope.IsCustomer() || scope.TenantID == "" || scope.CompanyID == "" || scope.UserID == "" {
		return nil, apperr.Forbidden("sign in to a company to view your performance reviews")
	}
	port := s.deps.CRUD
	employeeID, err := callerEmployeeID(ctx, port)
	if err != nil {
		return nil, err
	}
	if employeeID == "" {
		return nil, apperr.Validation("your user is not linked to an employee record in this company")
	}
	rows, err := port.QueryEntityData(ctx, performancetypes.EntityPerformanceReview, plugincaps.QueryPageParams{
		Filters: map[string]any{
			"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "employee_id": employeeID,
			"status":   map[string]any{"$in": []string{"approved", "acknowledged"}},
			"__fields": myReviewFields,
		},
		Sort: "-review_period_end,-review_period_start", Limit: myReviewLimit,
	})
	if err != nil {
		return nil, err
	}
	byReviewer := make(map[string][]int)
	reviews := make([]MyReview, 0, len(rows))
	for _, row := range rows {
		if conv.AsString(row["employee_id"]) != employeeID || !myReviewStatuses[conv.AsString(row["status"])] {
			continue
		}
		reviewerID, err := entityid.ValidateParam("id", conv.AsString(row["reviewer_id"]))
		if err != nil {
			return nil, err
		}
		byReviewer[reviewerID] = append(byReviewer[reviewerID], len(reviews))
		review := MyReview{
			ID: conv.AsString(row["id"]), Name: conv.AsString(row["name"]), Description: conv.AsString(row["description"]),
			Status:            conv.AsString(row["status"]),
			ReviewPeriodStart: timeString(row["review_period_start"], time.DateOnly),
			ReviewPeriodEnd:   timeString(row["review_period_end"], time.DateOnly),
			ReviewDate:        timeString(row["review_date"], time.DateOnly),
			ApprovedAt:        timeString(row["approved_at"], time.RFC3339),
			AcknowledgedAt:    timeString(row["acknowledged_at"], time.RFC3339),
		}
		if row["overall_score"] != nil {
			score := conv.ToFloat64(row["overall_score"])
			review.OverallScore = &score
		}
		reviews = append(reviews, review)
	}
	if err := s.fillReviewerNames(ctx, reviews, byReviewer); err != nil {
		return nil, err
	}
	return map[string]any{"reviews": reviews}, nil
}

func (s *Service) fillReviewerNames(ctx context.Context, reviews []MyReview, byReviewer map[string][]int) error {
	if len(byReviewer) == 0 {
		return nil
	}
	scope := tenant.FromContext(ctx)
	rows, err := s.deps.CRUD.ListData(ctx, "Employee", map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID,
		"id":               map[string]any{"$in": slices.Collect(maps.Keys(byReviewer))},
		"include_archived": true, "__fields": []string{"id", "full_name"},
	}, myReviewLimit, 0)
	if err != nil {
		return err
	}
	for _, row := range rows {
		for _, i := range byReviewer[conv.AsString(row["id"])] {
			reviews[i].ReviewerName = conv.AsString(row["full_name"])
		}
	}
	return nil
}

// timeString is a date or timestamp column in layout ("" when unset). A
// date-only layout keeps a string's first ten characters.
func timeString(v any, layout string) string {
	switch t := v.(type) {
	case time.Time:
		return t.Format(layout)
	case *time.Time:
		if t != nil {
			return t.Format(layout)
		}
	case string:
		if layout == time.DateOnly && len(t) > len(time.DateOnly) {
			return t[:len(time.DateOnly)]
		}
		return t
	}
	return ""
}
