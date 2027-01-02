package service

import (
	"context"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	trainingtypes "github.com/LinearBits/linear-erp/internal/modules/training/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var courseTypes = map[string]bool{
	"onboarding": true, "compliance": true, "skills": true, "safety": true, "leadership": true,
}

// enrollmentServerFields are written only by the enrolment lifecycle functions.
var enrollmentServerFields = []string{"status", "started_at", "completed_at", "expires_at", "score"}

// NormalizeCourseCreate validates a new course. A course starts as a draft or
// directly active.
func (s *Service) NormalizeCourseCreate(ctx context.Context, data map[string]any) error {
	if data == nil {
		return apperr.Validation("course data is required")
	}
	if err := normalizeCourseFields(data, false); err != nil {
		return err
	}
	status := strings.ToLower(entityplugin.Trimmed(data, "status"))
	switch status {
	case "":
		status = "draft"
	case "draft", "active":
	default:
		return apperr.Validation("a new course starts as draft or active")
	}
	data["status"] = status
	port := s.deps.CRUD
	if owner, ok := data["owner_employee_id"].(string); ok {
		if err := requireEmployee(ctx, port, owner, "owner_employee_id"); err != nil {
			return err
		}
	}
	return requireUniqueCourseCode(ctx, port, conv.AsString(data["course_code"]), "")
}

// NormalizeCourseUpdate validates a course edit, including its status change.
func (s *Service) NormalizeCourseUpdate(ctx context.Context, id string, data map[string]any) error {
	if data == nil {
		return apperr.Validation("course data is required")
	}
	if err := normalizeCourseFields(data, true); err != nil {
		return err
	}
	port := s.deps.CRUD
	stored, err := entityplugin.LockRow(ctx, port, trainingtypes.EntityTrainingCourse, id)
	if err != nil {
		return err
	}
	if owner, ok := data["owner_employee_id"].(string); ok {
		if err := requireEmployee(ctx, port, owner, "owner_employee_id"); err != nil {
			return err
		}
	}
	if code, ok := data["course_code"]; ok {
		if err := requireUniqueCourseCode(ctx, port, conv.AsString(code), id); err != nil {
			return err
		}
	}
	raw, ok := data["status"]
	if !ok {
		return nil
	}
	next := strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
	current := conv.AsString(stored["status"])
	data["status"] = next
	if next != current && !slices.Contains(trainingtypes.CourseTransitions, pluginkit.StatusTransition{From: current, To: next}) {
		return apperr.Validation("a " + current + " course cannot become " + next)
	}
	return nil
}

func normalizeCourseFields(data map[string]any, isUpdate bool) error {
	for _, field := range []string{"course_code", "name"} {
		if _, ok := data[field]; !ok && isUpdate {
			continue
		}
		v := entityplugin.Trimmed(data, field)
		if v == "" {
			return apperr.Validation(field + " is required")
		}
		if utf8.RuneCountInString(v) > 200 {
			return apperr.Validation(field + " must be at most 200 characters")
		}
		data[field] = v
	}
	if _, ok := data["course_type"]; ok || !isUpdate {
		courseType := strings.ToLower(entityplugin.Trimmed(data, "course_type"))
		if courseType == "" && !isUpdate {
			courseType = "skills"
		}
		if !courseTypes[courseType] {
			return apperr.Validation("course_type must be one of onboarding, compliance, skills, safety, leadership")
		}
		data["course_type"] = courseType
	}
	if raw, ok := data["owner_employee_id"]; ok {
		if entityplugin.IsBlank(raw) {
			data["owner_employee_id"] = nil
		} else {
			data["owner_employee_id"] = strings.TrimSpace(conv.AsString(raw))
		}
	}
	if raw, ok := data["duration_hours"]; ok {
		if entityplugin.IsBlank(raw) {
			data["duration_hours"] = nil
		} else {
			v, ok := conv.AsFloat64(raw)
			if ok {
				// Stored to the hundredth of an hour: a value that rounds to 0 is not positive.
				v = math.Round(v*100) / 100
			}
			if !ok || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || v > 10000 {
				return apperr.Validation("duration_hours must be a positive number of hours")
			}
			data["duration_hours"] = v
		}
	}
	if raw, ok := data["renewal_months"]; ok {
		if entityplugin.IsBlank(raw) {
			data["renewal_months"] = nil
		} else {
			v, ok := conv.AsWholeInt(raw)
			if !ok || v <= 0 || v > 120 {
				return apperr.Validation("renewal_months must be a whole number of months between 1 and 120")
			}
			data["renewal_months"] = v
		}
	}
	if raw, ok := data["description"]; ok {
		if entityplugin.IsBlank(raw) {
			data["description"] = nil
		}
	}
	return nil
}

func requireUniqueCourseCode(ctx context.Context, port plugincaps.CRUDPort, code, selfID string) error {
	const pageSize int32 = 200
	for offset := int32(0); ; offset += pageSize {
		rows, _, err := port.List(ctx, "TrainingCourse", map[string]any{
			"include_archived": true,
			"__fields":         []string{"id", "course_code"},
			"__skip_total":     true,
		}, pageSize, offset)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if conv.AsString(row["id"]) != selfID && strings.EqualFold(entityplugin.Trimmed(row, "course_code"), code) {
				return apperr.Conflict("a course with code " + code + " already exists")
			}
		}
		if len(rows) < int(pageSize) {
			return nil
		}
	}
}

// NormalizeEnrollmentCreate assigns an active course to an employee of this
// company who has no open enrolment in it.
func (s *Service) NormalizeEnrollmentCreate(ctx context.Context, data map[string]any) error {
	if data == nil {
		return apperr.Validation("enrollment data is required")
	}
	for _, field := range enrollmentServerFields {
		delete(data, field)
	}
	employeeID, courseID := entityplugin.Trimmed(data, "employee_id"), entityplugin.Trimmed(data, "course_id")
	if employeeID == "" {
		return apperr.Validation("employee_id is required")
	}
	if courseID == "" {
		return apperr.Validation("course_id is required")
	}
	data["employee_id"], data["course_id"] = employeeID, courseID
	if entityplugin.IsBlank(data["enrolled_at"]) {
		data["enrolled_at"] = s.today(ctx).Format(entityplugin.DateOnlyLayout)
	}
	if err := normalizeEnrollmentDates(data, nil); err != nil {
		return err
	}
	data["status"] = "assigned"
	port := s.deps.CRUD
	if err := requireActiveEmployee(ctx, port, employeeID, "employee_id"); err != nil {
		return err
	}
	course, err := entityplugin.LockRow(ctx, port, trainingtypes.EntityTrainingCourse, courseID)
	if err != nil {
		if apperr.IsNotFound(err) {
			return apperr.Validation("course " + courseID + " was not found in this company")
		}
		return err
	}
	if conv.AsString(course["status"]) != "active" {
		return apperr.Validation("employees can only be enrolled in an active course")
	}
	for _, open := range []string{"assigned", "in_progress"} {
		n, err := port.Count(ctx, "TrainingEnrollment", map[string]any{
			"employee_id":      employeeID,
			"course_id":        courseID,
			"status":           open,
			"include_archived": true,
		})
		if err != nil {
			return err
		}
		if n > 0 {
			return apperr.Conflict("the employee already has an open enrollment in this course")
		}
	}
	return nil
}

// NormalizeEnrollmentUpdate allows changing the dates of an open enrolment;
// its employee and course are fixed and its status moves only through the
// lifecycle functions.
func (s *Service) NormalizeEnrollmentUpdate(ctx context.Context, id string, data map[string]any) error {
	if data == nil {
		return apperr.Validation("enrollment data is required")
	}
	for _, field := range enrollmentServerFields {
		delete(data, field)
	}
	port := s.deps.CRUD
	// Locked so an edit cannot land on an enrolment a lifecycle function just closed.
	stored, err := entityplugin.LockRow(ctx, port, trainingtypes.EntityTrainingEnrollment, id)
	if err != nil {
		return err
	}
	if st := conv.AsString(stored["status"]); st != "assigned" && st != "in_progress" {
		return apperr.Validation("a " + st + " enrollment can no longer be changed")
	}
	for _, field := range []string{"employee_id", "course_id"} {
		if raw, ok := data[field]; ok {
			if strings.TrimSpace(conv.AsString(raw)) != conv.AsString(stored[field]) {
				return apperr.Validation(field + " cannot be changed; cancel this enrollment and create a new one")
			}
			delete(data, field)
		}
	}
	return normalizeEnrollmentDates(data, stored)
}

// normalizeEnrollmentDates validates enrolled_at and due_date (due on or
// after enrolment); stored supplies the unchanged side on update. A started
// enrolment cannot be re-dated past its start, or it could never be completed.
func normalizeEnrollmentDates(data, stored map[string]any) error {
	if raw, ok := data["enrolled_at"]; ok || stored == nil {
		d, err := entityplugin.ParseDateOnly(raw, "enrolled_at")
		if err != nil {
			return err
		}
		data["enrolled_at"] = d.Format(entityplugin.DateOnlyLayout)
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
	enrolled, due := data["enrolled_at"], data["due_date"]
	if stored != nil {
		if _, ok := data["enrolled_at"]; !ok {
			enrolled = stored["enrolled_at"]
		}
		if _, ok := data["due_date"]; !ok {
			due = stored["due_date"]
		}
		if _, moved := data["enrolled_at"]; moved && !entityplugin.IsBlank(stored["started_at"]) {
			start, err := entityplugin.ParseDateOnly(enrolled, "enrolled_at")
			if err != nil {
				return err
			}
			started, err := entityplugin.ParseDateOnly(stored["started_at"], "started_at")
			if err != nil {
				return err
			}
			if start.After(started) {
				return apperr.Validation("enrolled_at cannot be after the day the training started")
			}
		}
	}
	if entityplugin.IsBlank(due) {
		return nil
	}
	start, err := entityplugin.ParseDateOnly(enrolled, "enrolled_at")
	if err != nil {
		return err
	}
	end, err := entityplugin.ParseDateOnly(due, "due_date")
	if err != nil {
		return err
	}
	if end.Before(start) {
		return apperr.Validation("due_date cannot be before enrolled_at")
	}
	return nil
}
