package session

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/auth/access"
	"github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var directorySessionFields = []string{
	"id", "user_id", "raw_payload", "auth_user_id", "last_activity", "started_at", "is_active", "status",
	"ip_address", "device_type", "browser", "os", "user_agent",
}

// noEmployeeID is an id no employee has.
const noEmployeeID = "00000000-0000-0000-0000-000000000000"

func (s *Service) ListCompanyUserSessions(ctx context.Context, req types.SessionDirectoryRequest) (types.SessionDirectoryResponse, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return types.SessionDirectoryResponse{}, err
	}
	if resolved.TenantID == "" || resolved.CompanyID == "" {
		return types.SessionDirectoryResponse{}, apperr.BadRequest("an active company is required to list sessions")
	}
	if resolved.Scope.IsCustomer() {
		return types.SessionDirectoryResponse{}, apperr.Forbidden("company sessions are restricted to staff")
	}
	ctx = tenant.WithScope(ctx, resolved.Scope)
	status := strings.TrimSpace(req.Status)
	switch status {
	case "":
		status = types.SessionDirectoryActive
	case types.SessionDirectoryActive, types.SessionDirectoryExpired, types.SessionDirectoryAll:
	default:
		return types.SessionDirectoryResponse{}, apperr.Validation("invalid session status")
	}
	employeeScope := authcore.ApplyDataScopeToFilters(ctx, "employee", nil)
	employeeID, _ := employeeScope["id"].(string)
	employeeCreator, _ := employeeScope["created_by"].(string)
	if _, several := employeeScope[entitypolicy.RowAlternativesKey]; several {
		// The directory narrows employees by id or by creator only: a scope it
		// cannot express shows nobody's session rather than everybody's.
		employeeID, employeeCreator = noEmployeeID, noEmployeeID
	}
	filter := repository.SessionDirectoryFilter{
		TenantID:        resolved.TenantID,
		CompanyID:       resolved.CompanyID,
		ActiveSince:     s.now(ctx).Add(-refreshTokenExpiry),
		Status:          status,
		Search:          strings.TrimSpace(req.Search),
		Pagination:      pagination.ResolveWithMax(req.Page, req.Size, 100),
		SessionFields:   access.ReadableFields(ctx, "UserSession", directorySessionFields...),
		EmployeeFields:  access.ReadableDirectoryFields(ctx, "employee", "full_name", "email"),
		UserFields:      access.ReadableDirectoryFields(ctx, "user", "full_name", "email"),
		EmployeeID:      employeeID,
		EmployeeCreator: employeeCreator,
	}
	result, err := s.directory.List(ctx, filter)
	if err != nil {
		return types.SessionDirectoryResponse{}, s.logInfraError(ctx, "list_company_sessions", err)
	}
	return result, nil
}
