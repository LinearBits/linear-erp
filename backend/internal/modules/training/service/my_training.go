package service

import (
	"context"
	"strings"
	"time"

	trainingtypes "github.com/LinearBits/linear-erp/internal/modules/training/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const myTrainingPageSize = 40

type MyTrainingRequest struct {
	Offset int32 `json:"offset,omitempty"`
}

type MyTrainingEnrollment struct {
	ID          string   `json:"id"`
	CourseName  string   `json:"course_name"`
	CourseCode  string   `json:"course_code"`
	Status      string   `json:"status"`
	Archived    bool     `json:"archived"`
	CanStart    bool     `json:"can_start"`
	EnrolledAt  string   `json:"enrolled_at"`
	StartedAt   string   `json:"started_at,omitempty"`
	DueDate     string   `json:"due_date,omitempty"`
	CompletedAt string   `json:"completed_at,omitempty"`
	ExpiresAt   string   `json:"expires_at,omitempty"`
	Score       *float64 `json:"score"`
}

type MyTrainingResponse struct {
	Enrollments []MyTrainingEnrollment `json:"enrollments"`
	Today       string                 `json:"today"`
	NextOffset  *int32                 `json:"next_offset,omitempty"`
}

type StartMyTrainingRequest struct {
	ID string `json:"id"`
}

func (s *Service) GetMyTraining(ctx context.Context, req MyTrainingRequest) (*MyTrainingResponse, error) {
	if req.Offset < 0 {
		return nil, apperr.Validation("offset must be non-negative")
	}
	employeeID, err := s.myTrainingEmployee(ctx)
	if err != nil {
		return nil, err
	}
	result := &MyTrainingResponse{Enrollments: []MyTrainingEnrollment{}, Today: s.today(ctx).Format(time.DateOnly)}
	if employeeID == "" {
		return result, nil
	}

	scope := tenant.FromContext(ctx)
	rows, err := s.deps.CRUD.QueryEntityData(ctx, trainingtypes.EntityTrainingEnrollment, plugincaps.QueryPageParams{
		Filters: map[string]any{
			"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "employee_id": employeeID,
			"__fields": []string{"id", "course_id", "status", "archived", "enrolled_at", "started_at", "due_date", "completed_at", "expires_at", "score"},
		},
		Sort: "-enrolled_at,-created_at", Limit: myTrainingPageSize + 1, Offset: req.Offset, IncludeArchived: true,
	})
	if err != nil {
		return nil, err
	}
	if len(rows) > myTrainingPageSize {
		next := req.Offset + myTrainingPageSize
		result.NextOffset = &next
		rows = rows[:myTrainingPageSize]
	}
	if len(rows) == 0 {
		return result, nil
	}

	courseIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		courseIDs = append(courseIDs, conv.AsString(row["course_id"]))
	}
	courses, err := s.deps.CRUD.ListData(ctx, trainingtypes.EntityTrainingCourse, map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID,
		"id": map[string]any{"$in": courseIDs}, "include_archived": true, "__fields": []string{"id", "name", "course_code"},
	}, myTrainingPageSize, 0)
	if err != nil {
		return nil, err
	}
	coursesByID := make(map[string]map[string]any, len(courses))
	for _, course := range courses {
		coursesByID[conv.AsString(course["id"])] = course
	}

	for _, row := range rows {
		course := coursesByID[conv.AsString(row["course_id"])]
		record := MyTrainingEnrollment{
			ID: conv.AsString(row["id"]), CourseName: conv.AsString(course["name"]), CourseCode: conv.AsString(course["course_code"]),
			Status: conv.AsString(row["status"]), Archived: conv.ToBool(row["archived"]),
			EnrolledAt: trainingDay(row["enrolled_at"]), StartedAt: trainingDay(row["started_at"]), DueDate: trainingDay(row["due_date"]),
			CompletedAt: trainingDay(row["completed_at"]), ExpiresAt: trainingDay(row["expires_at"]),
		}
		record.CanStart = record.Status == "assigned" && !record.Archived && record.EnrolledAt != "" && record.EnrolledAt <= result.Today
		if row["score"] != nil {
			score := conv.ToFloat64(row["score"])
			record.Score = &score
		}
		result.Enrollments = append(result.Enrollments, record)
	}
	return result, nil
}

func (s *Service) StartMyEnrollment(ctx context.Context, req StartMyTrainingRequest) (any, error) {
	employeeID, err := s.myTrainingEmployee(ctx)
	if err != nil {
		return nil, err
	}
	if employeeID == "" {
		return nil, apperr.NotFound(trainingtypes.EntityTrainingEnrollment, req.ID)
	}
	scope := tenant.FromContext(ctx)
	_, err = s.transition(ctx, map[string]any{"id": req.ID},
		func(ctx context.Context, port plugincaps.CRUDPort, row map[string]any) (map[string]any, error) {
			if conv.AsString(row["employee_id"]) != employeeID || conv.AsString(row["company_id"]) != scope.CompanyID ||
				conv.AsString(row["tenant_id"]) != scope.TenantID || conv.ToBool(row["archived"]) {
				return nil, apperr.NotFound(trainingtypes.EntityTrainingEnrollment, req.ID)
			}
			return s.startPatch(ctx, port, row)
		})
	if err != nil {
		return nil, err
	}
	return map[string]string{"id": strings.TrimSpace(req.ID), "status": "in_progress"}, nil
}

func (s *Service) myTrainingEmployee(ctx context.Context) (string, error) {
	scope := tenant.FromContext(ctx)
	if scope.IsCustomer() || scope.TenantID == "" || scope.CompanyID == "" || scope.UserID == "" {
		return "", apperr.Forbidden("sign in to a company to view training")
	}
	rows, err := s.deps.CRUD.ListData(ctx, "Employee", map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "user_id": scope.UserID, "__fields": []string{"id"},
	}, 1, 0)
	if err != nil {
		return "", err
	}
	if len(rows) > 0 {
		return conv.AsString(rows[0]["id"]), nil
	}
	scopedID := strings.TrimSpace(scope.EmployeeID)
	if scopedID == "" {
		return "", nil
	}
	row, err := s.deps.CRUD.Get(ctx, "Employee", scopedID)
	if apperr.IsNotFound(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if row == nil || conv.ToBool(row["archived"]) ||
		conv.AsString(row["company_id"]) != scope.CompanyID ||
		conv.AsString(row["tenant_id"]) != scope.TenantID {
		return "", nil
	}
	if linkedUser := strings.TrimSpace(conv.AsString(row["user_id"])); linkedUser != "" && linkedUser != scope.UserID {
		return "", nil
	}
	return scopedID, nil
}

func trainingDay(value any) string {
	day, err := entityplugin.ParseDateOnly(value, "training date")
	if err != nil {
		return ""
	}
	return day.Format(time.DateOnly)
}
