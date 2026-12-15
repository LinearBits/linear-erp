package users

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *Service) GetCurrentUser(ctx context.Context, userID string) (*types.User, error) {
	user, err := s.userRepo.FindByIDForAuth(ctx, userID)
	if err != nil {
		if errors.Is(err, types.ErrUserNotFound) {
			return nil, apperr.NotFound("User", userID)
		}
		return nil, logging.LogInfraErrorAndReturn(
			ctx, "auth.user.get_current_failed", "auth.service", "find_by_id_for_auth", err,
		)
	}
	s.prefs.Hydrate(ctx, user)
	// Populate current_session.role_type when empty.
	if len(user.CurrentSession) > 0 {
		var session map[string]any
		if err := json.Unmarshal(user.CurrentSession, &session); err == nil && session != nil {
			roleType, _ := session["role_type"].(string)
			tenantID, _ := session["tenant_id"].(string)
			companyID, _ := session["company_id"].(string)
			if strings.TrimSpace(roleType) == "" && (tenantID != "" || companyID != "") {
				if effective, err := s.userRepo.GetEffectiveRoleForUser(ctx, userID); err == nil && effective != "" {
					session["role_type"] = effective
					if b, err := json.Marshal(session); err == nil {
						user.CurrentSession = b
					}
				}
			}
		}
	}
	return user, nil
}

func (s *Service) GetUsers(ctx context.Context, req types.GetUsersRequest) (types.GetUsersResponse, error) {
	res := pagination.Resolve(req.Page, req.Size)
	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return types.GetUsersResponse{}, err
	}

	filter := types.UserListFilter{
		TenantID: resolved.TenantID,
		Query:    strings.TrimSpace(req.Query),
		Status:   userListStatusFilter(req.Filters),
		Limit:    int(res.Size),
		Offset:   int(res.Offset),
	}
	// A platform operator can list the tenant or explicitly select its company.
	// A tenant administrator may ask for every company's members.
	switch {
	case req.AcrossCompanies && tenant.IsTenantAdminRole(resolved.Role):
	case req.AcrossCompanies:
		return types.GetUsersResponse{}, apperr.Forbidden("only the workspace owner can list every company's members")
	case strings.TrimSpace(req.CompanyID) != "" || !tenant.IsPlatformAdminRole(resolved.Role):
		filter.CompanyID = resolved.CompanyID
	}
	users, total, err := s.userRepo.ListUsers(ctx, filter)
	if err != nil {
		return types.GetUsersResponse{}, logging.LogInfraErrorAndReturn(
			ctx, "auth.users.list_failed", "auth.service", "list_users", err,
		)
	}

	records := make([]types.UserRecord, 0, len(users))
	for i := range users {
		records = append(records, userRecord(&users[i]))
	}
	return types.GetUsersResponse{
		Items: records,
		Total: total,
		Page:  int(res.Page),
		Size:  int(res.Size),
	}, nil
}

// userListStatusFilter is the status the Users page filters by, when it sends one.
func userListStatusFilter(filters any) string {
	values, ok := filters.(map[string]any)
	if !ok {
		return ""
	}
	return strings.TrimSpace(conv.FirstString(values, "status"))
}

func (s *Service) GetPlatformUsers(
	ctx context.Context,
	req types.GetPlatformUsersRequest,
) (types.GetUsersResponse, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return types.GetUsersResponse{}, err
	}
	if !tenant.IsPlatformAdminRole(resolved.Role) {
		return types.GetUsersResponse{}, apperr.Forbidden("platform admin access required")
	}

	// Force global scope lookups so a selected tenant/company does not hide platform users.
	globalScope := tenant.WithScope(ctx, tenant.Scope{
		UserID: resolved.UserID,
		Role:   resolved.Role,
	})

	platformRoleTypes := []any{"platform_admin"}
	roleRows, _, err := s.crud.List(globalScope, "UserRole", map[string]any{
		"is_active": true,
		"role_type": map[string]any{"$in": platformRoleTypes},
	}, 500, 0)
	if err != nil {
		return types.GetUsersResponse{}, logging.LogInfraErrorAndReturn(
			ctx, "auth.platform_users.roles_failed", "auth.service", "list_platform_roles", err,
		)
	}

	userIDs := make([]string, 0, len(roleRows))
	seenIDs := make(map[string]struct{}, len(roleRows))
	now := time.Now().UTC()
	for _, role := range roleRows {
		if !authrepo.UserRoleEffectiveAt(role, now) {
			continue
		}
		id := strings.TrimSpace(conv.AsString(role["auth_user_id"]))
		if id == "" {
			continue
		}
		if _, exists := seenIDs[id]; exists {
			continue
		}
		seenIDs[id] = struct{}{}
		userIDs = append(userIDs, id)
	}

	pageRes := pagination.Resolve(req.Page, req.Size)
	if len(userIDs) == 0 {
		return types.GetUsersResponse{
			Items: []types.UserRecord{},
			Total: 0,
			Page:  int(pageRes.Page),
			Size:  int(pageRes.Size),
		}, nil
	}

	inIDs := make([]any, 0, len(userIDs))
	for _, id := range userIDs {
		inIDs = append(inIDs, id)
	}
	query := strings.ToLower(strings.TrimSpace(req.Query))
	statusFilter := strings.ToLower(strings.TrimSpace(conv.AsString(extractMapValue(req.Filters, "status"))))
	userFilters := map[string]any{
		"id": map[string]any{"$in": inIDs},
		// The lean User list has no avatar_url.
		"__fields": []string{"id", "email", "full_name", "avatar_url", "status"},
	}
	// An account is deactivated through its status; nothing writes is_active.
	switch statusFilter {
	case "active":
		userFilters["status"] = "active"
	case "inactive":
		userFilters["status"] = map[string]any{"$ne": "active"}
	}

	if query == "" {
		userRows, total, err := s.crud.List(globalScope, "User", pagination.IncludeTotal(userFilters), pageRes.Size, pageRes.Offset)
		if err != nil {
			return types.GetUsersResponse{}, logging.LogInfraErrorAndReturn(
				ctx, "auth.platform_users.users_failed", "auth.service", "list_platform_users", err,
			)
		}
		return types.GetUsersResponse{
			Items: userRowRecords(userRows),
			Total: total,
			Page:  int(pageRes.Page),
			Size:  int(pageRes.Size),
		}, nil
	}

	userRows, _, err := s.crud.List(globalScope, "User", userFilters, int32(len(userIDs)), 0)
	if err != nil {
		return types.GetUsersResponse{}, logging.LogInfraErrorAndReturn(
			ctx, "auth.platform_users.users_failed", "auth.service", "list_platform_users", err,
		)
	}

	filtered := make([]map[string]any, 0, len(userRows))
	for _, row := range userRows {
		if platformUserMatchesQuery(row, query) {
			filtered = append(filtered, row)
		}
	}

	start := int(pageRes.Offset)
	if start > len(filtered) {
		start = len(filtered)
	}
	end := start + int(pageRes.Size)
	if end > len(filtered) {
		end = len(filtered)
	}

	return types.GetUsersResponse{
		Items: userRowRecords(filtered[start:end]),
		Total: int64(len(filtered)),
		Page:  int(pageRes.Page),
		Size:  int(pageRes.Size),
	}, nil
}

func (s *Service) GetUser(ctx context.Context, req types.GetUserRequest) (types.UserRecord, error) {
	userID := req.UserID
	if userID == "" {
		return types.UserRecord{}, apperr.Validation("user_id is required")
	}
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, types.ErrUserNotFound) {
			return types.UserRecord{}, apperr.NotFound("User", userID)
		}
		return types.UserRecord{}, logging.LogInfraErrorAndReturn(
			ctx, "auth.user.get_failed", "auth.service", "find_by_id", err,
		)
	}

	return userRecord(user), nil
}

func userRecord(user *types.User) types.UserRecord {
	return types.UserRecord{
		ID:        user.ID,
		Email:     user.Email,
		FullName:  user.FullName,
		AvatarURL: user.AvatarURL,
		Status:    user.Status,
	}
}

// userRowRecords maps generic User entity rows to user records.
func userRowRecords(rows []map[string]any) []types.UserRecord {
	records := make([]types.UserRecord, 0, len(rows))
	for _, row := range rows {
		records = append(records, types.UserRecord{
			ID:        conv.AsString(row["id"]),
			Email:     conv.AsString(row["email"]),
			FullName:  conv.AsString(row["full_name"]),
			AvatarURL: conv.AsString(row["avatar_url"]),
			Status:    conv.AsString(row["status"]),
		})
	}
	return records
}
