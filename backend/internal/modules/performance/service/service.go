// Package service holds the performance plugin service layer.
package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Service validates goals and reviews and runs the review lifecycle.
type Service struct {
	deps pluginkit.ServiceDeps
}

// New constructs the performance service.
func New(deps pluginkit.ServiceDeps) *Service {
	return &Service{deps: deps}
}

func (s *Service) GetReviewActor(ctx context.Context, _ map[string]any) (any, error) {
	scope := tenant.FromContext(ctx)
	if scope.IsCustomer() || scope.TenantID == "" || scope.CompanyID == "" || scope.UserID == "" {
		return nil, apperr.Forbidden("sign in to a company to review performance")
	}
	id, err := callerEmployeeID(ctx, s.deps.CRUD)
	if err != nil {
		return nil, err
	}
	return map[string]string{"employee_id": id}, nil
}

// The session may carry the employee ID of the user's home company.
func callerEmployeeID(ctx context.Context, port plugincaps.CRUDPort) (string, error) {
	scope := tenant.FromContext(ctx)
	if userID := strings.TrimSpace(scope.UserID); userID != "" {
		rows, _, err := port.List(ctx, "Employee", map[string]any{
			"user_id": userID, "company_id": scope.CompanyID, "tenant_id": scope.TenantID,
		}, 1, 0)
		if err != nil {
			return "", err
		}
		if len(rows) > 0 {
			return conv.AsString(rows[0]["id"]), nil
		}
	}
	id := strings.TrimSpace(scope.EmployeeID)
	if id == "" {
		return "", nil
	}
	row, err := port.Get(ctx, "Employee", id)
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
	return id, nil
}

func reviewActor(ctx context.Context, port plugincaps.CRUDPort, review map[string]any, action string) (string, error) {
	caller, err := callerEmployeeID(ctx, port)
	if err != nil {
		return "", err
	}
	if caller != "" && caller == conv.AsString(review["employee_id"]) {
		return "", apperr.Forbidden("you cannot " + action + " your own performance review")
	}
	return caller, nil
}

func (s *Service) requireReviewWriter(ctx context.Context, port plugincaps.CRUDPort, review map[string]any, action string) error {
	caller, err := reviewActor(ctx, port, review, action)
	if err != nil {
		return err
	}
	if caller != "" && caller == conv.AsString(review["reviewer_id"]) {
		return nil
	}
	if err := pluginkit.AuthorizationFromRegistry(s.deps.Registry).CheckPermission(ctx, reviewResource, plugincaps.ActionApprove); err != nil {
		return apperr.Forbidden("only the assigned reviewer or an approver can " + action + " this review")
	}
	return nil
}

// requireEmployee checks that the employee exists and is active in the caller's company.
func requireEmployee(ctx context.Context, port plugincaps.CRUDPort, id, field string) error {
	emp, err := port.Get(ctx, "Employee", id)
	if err != nil {
		if apperr.IsNotFound(err) {
			return apperr.Validation(field + " " + id + " is not an employee of this company")
		}
		return err
	}
	if conv.ToBool(emp["archived"]) {
		return apperr.Validation(field + " " + id + " is archived")
	}
	return nil
}
