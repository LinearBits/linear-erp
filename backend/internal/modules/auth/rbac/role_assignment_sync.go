package rbac

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/access"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/rolelevel"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *Service) ensureActiveDefaultAssignment(
	ctx context.Context,
	repo interface {
		ListForUpdate(context.Context, string, map[string]any, int32, int32) ([]map[string]any, int64, error)
		Update(context.Context, string, string, map[string]any) (map[string]any, error)
	},
	assignment map[string]any,
	resolved tenant.ResolvedScope,
) ([]roleAssignmentDefaultChange, error) {
	userID := conv.AsString(assignment["auth_user_id"])
	tenantID := conv.AsString(assignment["tenant_id"])
	if userID == "" {
		return nil, nil
	}
	rows, _, err := repo.ListForUpdate(ctx, "UserRole", map[string]any{
		"auth_user_id": userID,
		"tenant_id":    tenantID,
		"is_active":    true,
	}, maxRoleAssignmentRows, 0)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	var fallback map[string]any
	hasEffectiveAssignment := false
	changes := []roleAssignmentDefaultChange{}
	if userRoleAssignmentActiveAt(assignment, now) {
		fallback = assignment
	}
	for _, row := range rows {
		if !userRoleAssignmentActiveAt(row, now) {
			if conv.ToBool(row["is_default"]) {
				updated, updateErr := repo.Update(ctx, "UserRole", conv.AsString(row["id"]), map[string]any{"is_default": false})
				if updateErr != nil {
					return nil, updateErr
				}
				changes = append(changes, roleAssignmentDefaultChange{previous: cloneAssignment(row), updated: updated})
			}
			continue
		}
		hasEffectiveAssignment = true
		if conv.ToBool(row["is_default"]) {
			if syncErr := s.syncUserDefaultCompany(ctx, row, rows); syncErr != nil {
				return nil, syncErr
			}
			return changes, nil
		}
		if fallback == nil && validateManagedAssignmentScope(resolved, row) == nil &&
			(rolelevel.CanAssign(access.GrantingRole(ctx), assignmentRoleType(row)) || tenant.IsPlatformAdminRole(resolved.Role)) {
			fallback = row
		}
	}
	if fallback == nil {
		if hasEffectiveAssignment {
			return nil, apperr.Conflict("cannot preserve the user's tenant default within the caller's managed scope")
		}
		return changes, nil
	}
	// The read above shows a company-scoped caller only its own company's and
	// tenant-wide rows, and the default is one per user and tenant: a default
	// the user holds in another company stays the only one.
	if !canChangeAssignmentDefaults(resolved) {
		held, heldErr := defaultHeldElsewhere(ctx, repo, userID, tenantID, conv.AsString(fallback["id"]))
		if heldErr != nil {
			return nil, heldErr
		}
		if held {
			return changes, nil
		}
	}
	updated, err := repo.Update(ctx, "UserRole", conv.AsString(fallback["id"]), map[string]any{"is_default": true})
	if err != nil {
		return nil, err
	}
	if syncErr := s.syncUserDefaultCompany(ctx, updated, rows); syncErr != nil {
		return nil, syncErr
	}
	return append(changes, roleAssignmentDefaultChange{previous: cloneAssignment(fallback), updated: updated}), nil
}

// defaultHeldElsewhere reports whether the user has a default assignment in
// the tenant other than exceptID, read across every company.
func defaultHeldElsewhere(
	ctx context.Context,
	repo interface {
		ListForUpdate(context.Context, string, map[string]any, int32, int32) ([]map[string]any, int64, error)
	},
	userID, tenantID, exceptID string,
) (bool, error) {
	// The repository lists every company's assignments only for a tenant-wide
	// administrator; the tenant filter still applies.
	scope := tenant.FromContext(ctx)
	scope.Role = "tenant_admin"
	rows, _, err := repo.ListForUpdate(tenant.WithScope(ctx, scope), "UserRole", map[string]any{
		"auth_user_id": userID,
		"tenant_id":    tenantID,
	}, maxRoleAssignmentRows, 0)
	if err != nil {
		return false, err
	}
	for _, row := range rows {
		if conv.ToBool(row["is_default"]) && conv.AsString(row["id"]) != exceptID {
			return true, nil
		}
	}
	return false, nil
}

func (s *Service) syncUserDefaultCompany(
	ctx context.Context,
	assignment map[string]any,
	assignments []map[string]any,
) error {
	userID := strings.TrimSpace(conv.AsString(assignment["auth_user_id"]))
	companyID := strings.TrimSpace(conv.AsString(assignment["company_id"]))
	if companyID == "" {
		now := time.Now().UTC()
		for _, candidate := range assignments {
			candidateCompanyID := strings.TrimSpace(conv.AsString(candidate["company_id"]))
			if candidateCompanyID == "" || !userRoleAssignmentActiveAt(candidate, now) {
				continue
			}
			if companyID == "" || candidateCompanyID < companyID {
				companyID = candidateCompanyID
			}
		}
	}
	if userID == "" {
		return nil
	}
	return s.setUserDefaultCompany(tenant.WithRowScope(ctx, assignment), userID, companyID)
}

func (s *Service) auditAssignmentMutation(
	ctx context.Context,
	row map[string]any,
	action string,
	previous map[string]any,
	defaultChanges []roleAssignmentDefaultChange,
) {
	if row == nil {
		return
	}
	payload := assignmentResponse(row)
	if previous != nil {
		payload["previous"] = assignmentResponse(previous)
	}
	if len(defaultChanges) > 0 {
		changedIDs := make([]string, 0, len(defaultChanges))
		for _, change := range defaultChanges {
			changedIDs = append(changedIDs, conv.AsString(change.updated["id"]))
			s.audit.Write(
				tenant.WithRowScope(ctx, change.updated),
				"UserRole",
				conv.AsString(change.updated["id"]),
				"user_role.default_updated",
				map[string]any{
					"assignment": assignmentResponse(change.updated),
					"previous":   assignmentResponse(change.previous),
				},
			)
		}
		payload["default_assignment_ids_changed"] = changedIDs
	}
	s.audit.Write(
		tenant.WithRowScope(ctx, row),
		"UserRole",
		conv.AsString(row["id"]),
		action,
		payload,
	)
}
