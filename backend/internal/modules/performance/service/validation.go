package service

import (
	"context"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	performancetypes "github.com/LinearBits/linear-erp/internal/modules/performance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const (
	minScore = 1.0
	maxScore = 5.0
)

// reviewServerFields are written only by the review lifecycle functions.
var reviewServerFields = []string{"status", "submitted_at", "approved_at", "approved_by_id", "acknowledged_at", "rejection_reason"}

// NormalizeGoalCreate validates a new goal for an employee of this company.
func (s *Service) NormalizeGoalCreate(ctx context.Context, data map[string]any) error {
	if data == nil {
		return apperr.Validation("goal data is required")
	}
	if err := normalizeGoalFields(data, false); err != nil {
		return err
	}
	status := strings.ToLower(entityplugin.Trimmed(data, "status"))
	switch status {
	case "":
		status = "draft"
	case "draft", "active":
	default:
		return apperr.Validation("a new goal starts as draft or active")
	}
	data["status"] = status
	port := s.deps.CRUD
	return requireEmployee(ctx, port, conv.AsString(data["employee_id"]), "employee_id")
}

// NormalizeGoalUpdate validates a goal edit. Completed and cancelled goals are
// final, and a goal stays with its employee.
func (s *Service) NormalizeGoalUpdate(ctx context.Context, id string, data map[string]any) error {
	if data == nil {
		return apperr.Validation("goal data is required")
	}
	if err := normalizeGoalFields(data, true); err != nil {
		return err
	}
	port := s.deps.CRUD
	stored, err := entityplugin.LockRow(ctx, port, performancetypes.EntityPerformanceGoal, id)
	if err != nil {
		return err
	}
	current := conv.AsString(stored["status"])
	if current == "completed" || current == "cancelled" {
		return apperr.Validation("a " + current + " goal can no longer be changed")
	}
	if raw, ok := data["employee_id"]; ok && conv.AsString(raw) != conv.AsString(stored["employee_id"]) {
		return apperr.Validation("a goal cannot be moved to another employee")
	}
	raw, ok := data["status"]
	if !ok {
		return nil
	}
	next := strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
	data["status"] = next
	if next != current && !slices.Contains(performancetypes.GoalTransitions, pluginkit.StatusTransition{From: current, To: next}) {
		return apperr.Validation("a " + current + " goal cannot become " + next)
	}
	return nil
}

func normalizeGoalFields(data map[string]any, isUpdate bool) error {
	if _, ok := data["name"]; ok || !isUpdate {
		name := entityplugin.Trimmed(data, "name")
		if name == "" {
			return apperr.Validation("name is required")
		}
		if utf8.RuneCountInString(name) > 200 {
			return apperr.Validation("name must be at most 200 characters")
		}
		data["name"] = name
	}
	if _, ok := data["employee_id"]; ok || !isUpdate {
		employeeID := entityplugin.Trimmed(data, "employee_id")
		if employeeID == "" {
			return apperr.Validation("employee_id is required")
		}
		data["employee_id"] = employeeID
	}
	for _, field := range []string{"metric", "description"} {
		if _, ok := data[field]; ok {
			if v := entityplugin.Trimmed(data, field); v == "" {
				data[field] = nil
			} else {
				data[field] = v
			}
		}
	}
	if raw, ok := data["target_value"]; ok {
		if entityplugin.IsBlank(raw) {
			data["target_value"] = nil
		} else {
			v, ok := conv.AsFloat64(raw)
			if !ok || math.IsNaN(v) || math.IsInf(v, 0) {
				return apperr.Validation("target_value must be a number")
			}
			if v < 0 {
				return apperr.Validation("target_value cannot be negative")
			}
			data["target_value"] = v
		}
	}
	if raw, ok := data["due_date"]; ok {
		if entityplugin.IsBlank(raw) {
			data["due_date"] = nil
		} else {
			d, err := entityplugin.ParseDateOnly(raw, "due_date")
			if err != nil {
				return err
			}
			data["due_date"] = d.Format(entityplugin.DateOnlyLayout)
		}
	}
	return nil
}

// NormalizeReviewCreate validates a new draft review: reviewee and reviewer
// are different employees of this company, the period is valid and the score
// (if already given) is within 1..5. The reviewee cannot write their own.
func (s *Service) NormalizeReviewCreate(ctx context.Context, data map[string]any) error {
	if data == nil {
		return apperr.Validation("review data is required")
	}
	for _, field := range reviewServerFields {
		delete(data, field)
	}
	if err := normalizeReviewFields(data, nil); err != nil {
		return err
	}
	data["status"] = "draft"
	port := s.deps.CRUD
	if err := requireEmployee(ctx, port, conv.AsString(data["employee_id"]), "employee_id"); err != nil {
		return err
	}
	if err := requireEmployee(ctx, port, conv.AsString(data["reviewer_id"]), "reviewer_id"); err != nil {
		return err
	}
	_, err := reviewActor(ctx, port, data, "write")
	return err
}

// NormalizeReviewUpdate allows editing a draft review; once submitted it only
// moves through its lifecycle functions.
func (s *Service) NormalizeReviewUpdate(ctx context.Context, id string, data map[string]any) error {
	if data == nil {
		return apperr.Validation("review data is required")
	}
	for _, field := range reviewServerFields {
		delete(data, field)
	}
	port := s.deps.CRUD
	// Locked so an edit cannot land on a review a lifecycle function just moved.
	stored, err := entityplugin.LockRow(ctx, port, performancetypes.EntityPerformanceReview, id)
	if err != nil {
		return err
	}
	if conv.AsString(stored["status"]) != "draft" {
		return apperr.Validation("only a draft review can be edited")
	}
	if err := s.requireReviewWriter(ctx, port, stored, "edit"); err != nil {
		return err
	}
	if err := normalizeReviewFields(data, stored); err != nil {
		return err
	}
	for _, field := range []string{"employee_id", "reviewer_id"} {
		if _, ok := data[field]; ok {
			if err := requireEmployee(ctx, port, conv.AsString(data[field]), field); err != nil {
				return err
			}
		}
	}
	if _, ok := data["employee_id"]; ok {
		_, err := reviewActor(ctx, port, data, "write")
		return err
	}
	return nil
}

// normalizeReviewFields validates the fields present in data; on update,
// stored supplies the values a partial edit leaves unchanged.
func normalizeReviewFields(data, stored map[string]any) error {
	isUpdate := stored != nil
	merged := func(field string) any {
		if v, ok := data[field]; ok {
			return v
		}
		if isUpdate {
			return stored[field]
		}
		return nil
	}
	for _, field := range []string{"employee_id", "reviewer_id"} {
		if _, ok := data[field]; ok || !isUpdate {
			v := entityplugin.Trimmed(data, field)
			if v == "" {
				return apperr.Validation(field + " is required")
			}
			data[field] = v
		}
	}
	if conv.AsString(merged("employee_id")) == conv.AsString(merged("reviewer_id")) {
		return apperr.Validation("an employee cannot review themselves")
	}
	for _, field := range []string{"review_period_start", "review_period_end"} {
		if _, ok := data[field]; ok || !isUpdate {
			d, err := entityplugin.ParseDateOnly(data[field], field)
			if err != nil {
				return err
			}
			data[field] = d.Format(entityplugin.DateOnlyLayout)
		}
	}
	start, err := entityplugin.ParseDateOnly(merged("review_period_start"), "review_period_start")
	if err != nil {
		return err
	}
	end, err := entityplugin.ParseDateOnly(merged("review_period_end"), "review_period_end")
	if err != nil {
		return err
	}
	if end.Before(start) {
		return apperr.Validation("review_period_end must be on or after review_period_start")
	}
	if raw, ok := data["review_date"]; ok {
		if entityplugin.IsBlank(raw) {
			data["review_date"] = nil
		} else {
			d, err := entityplugin.ParseDateOnly(raw, "review_date")
			if err != nil {
				return err
			}
			data["review_date"] = d.Format(entityplugin.DateOnlyLayout)
		}
	}
	if _, ok := data["overall_score"]; ok {
		if err := normalizeScore(data); err != nil {
			return err
		}
	}
	if _, ok := data["name"]; ok || !isUpdate {
		name := entityplugin.Trimmed(data, "name")
		if name == "" {
			name = "Review " + start.Format(entityplugin.DateOnlyLayout) + " to " + end.Format(entityplugin.DateOnlyLayout)
		}
		if utf8.RuneCountInString(name) > 200 {
			return apperr.Validation("name must be at most 200 characters")
		}
		data["name"] = name
	}
	if _, ok := data["description"]; ok {
		if v := entityplugin.Trimmed(data, "description"); v == "" {
			data["description"] = nil
		} else {
			data["description"] = v
		}
	}
	return nil
}

// normalizeScore bounds overall_score to 1..5, rounded to 2 decimals; blank
// clears it.
func normalizeScore(data map[string]any) error {
	raw := data["overall_score"]
	if entityplugin.IsBlank(raw) {
		data["overall_score"] = nil
		return nil
	}
	v, ok := conv.AsFloat64(raw)
	if !ok || math.IsNaN(v) || math.IsInf(v, 0) {
		return apperr.Validation("overall_score must be a number")
	}
	v = math.Round(v*100) / 100
	if v < minScore || v > maxScore {
		return apperr.Validation("overall_score must be between 1 and 5")
	}
	data["overall_score"] = v
	return nil
}
