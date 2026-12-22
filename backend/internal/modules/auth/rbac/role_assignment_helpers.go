package rbac

import (
	"context"
	"strings"
	"time"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func normalizeRoleAssignmentIDs(values []string) ([]string, error) {
	if len(values) == 0 {
		return nil, apperr.Validation("assignment_ids is required")
	}
	if len(values) > maxBulkRoleAssignments {
		return nil, apperr.Validation("assignment_ids cannot exceed 100 items")
	}
	result := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		id := strings.TrimSpace(value)
		if id == "" {
			return nil, apperr.Validation("assignment_ids cannot contain empty IDs")
		}
		if _, exists := seen[id]; exists {
			return nil, apperr.Validation("assignment_ids must contain distinct IDs")
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result, nil
}

func normalizeAssignmentMetadata(
	isActive, isDefault *bool,
	status, approvalNote, validFrom, expiresAt *string,
	now time.Time,
	_ bool,
) (assignmentMetadata, error) {
	metadata := assignmentMetadata{isActive: true, isDefault: isDefault, status: "active", approvalNote: approvalNote}
	if isActive != nil {
		metadata.isActive = *isActive
	}
	if status != nil {
		metadata.status = normalizeAssignmentStatus(*status)
		if !validAssignmentStatus(metadata.status) {
			return assignmentMetadata{}, apperr.Validation("status must be active, inactive, pending, rejected, revoked, or expired")
		}
	}
	if status == nil && isActive != nil && !*isActive {
		metadata.status = "inactive"
	}
	if metadata.status != "active" {
		metadata.isActive = false
	}
	if !metadata.isActive {
		clearDefault := false
		metadata.isDefault = &clearDefault
	}
	if metadata.status == "active" && isActive != nil && !*isActive && status != nil {
		return assignmentMetadata{}, apperr.Validation("active status requires is_active=true")
	}
	if approvalNote != nil && len(strings.TrimSpace(*approvalNote)) > 2000 {
		return assignmentMetadata{}, apperr.Validation("approval_note must be 2000 characters or fewer")
	}
	var err error
	metadata.validFrom, err = parseOptionalAssignmentTime("valid_from", validFrom)
	if err != nil {
		return assignmentMetadata{}, err
	}
	metadata.expiresAt, err = parseOptionalAssignmentTime("expires_at", expiresAt)
	if err != nil {
		return assignmentMetadata{}, err
	}
	if err := validateAssignmentWindow(metadata.validFrom, metadata.expiresAt, now); err != nil {
		return assignmentMetadata{}, err
	}
	if metadata.isActive && metadata.status == "active" {
		if end, ok := assignmentTime(metadata.expiresAt); ok && !end.After(now) {
			return assignmentMetadata{}, apperr.Validation("active assignment expires_at must be in the future")
		}
	}
	return metadata, nil
}

func normalizeAssignmentUpdate(
	row map[string]any,
	req authtypes.UpdateUserRoleAssignmentRequest,
	now time.Time,
) (assignmentMetadata, error) {
	currentActive := userRoleAdministrativelyActive(row)
	currentDefault := conv.ToBool(row["is_default"])
	currentStatus := normalizeAssignmentStatus(conv.AsString(row["status"]))
	if currentStatus == "" {
		currentStatus = "active"
	}
	status := req.Status
	if status == nil {
		status = &currentStatus
	}
	isActive := req.IsActive
	if isActive == nil {
		isActive = &currentActive
	}
	if req.Status == nil && req.IsActive != nil {
		if *req.IsActive {
			active := "active"
			status = &active
		} else {
			inactive := "inactive"
			status = &inactive
		}
	}
	isDefault := req.IsDefault
	if isDefault == nil {
		isDefault = &currentDefault
	}
	metadata, err := normalizeAssignmentMetadata(
		isActive,
		isDefault,
		status,
		req.ApprovalNote,
		req.ValidFrom,
		req.ExpiresAt,
		now,
		false,
	)
	if err != nil {
		return assignmentMetadata{}, err
	}
	if req.ValidFrom == nil {
		metadata.validFrom = row["valid_from"]
	}
	if req.ExpiresAt == nil {
		metadata.expiresAt = row["expires_at"]
	}
	if err := validateAssignmentWindow(metadata.validFrom, metadata.expiresAt, now); err != nil {
		return assignmentMetadata{}, err
	}
	return metadata, nil
}

func parseOptionalAssignmentTime(field string, value *string) (any, error) {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(*value))
	if err != nil {
		return nil, apperr.Validation(field + " must be an RFC3339 timestamp")
	}
	return parsed.UTC(), nil
}

func validateAssignmentWindow(validFrom, expiresAt any, _ time.Time) error {
	start, hasStart := assignmentTime(validFrom)
	end, hasEnd := assignmentTime(expiresAt)
	if hasStart && hasEnd && !end.After(start) {
		return apperr.Validation("expires_at must be after valid_from")
	}
	return nil
}

func assignmentMetadataPayload(metadata assignmentMetadata) map[string]any {
	payload := map[string]any{
		"is_active":  metadata.isActive,
		"status":     metadata.status,
		"valid_from": metadata.validFrom,
		"expires_at": metadata.expiresAt,
	}
	if metadata.isDefault != nil {
		payload["is_default"] = *metadata.isDefault
	}
	if metadata.approvalNote != nil {
		payload["approval_note"] = strings.TrimSpace(*metadata.approvalNote)
	}
	return payload
}

// setAssignmentRole writes an assignment's role. base_role_type follows
// role_type: sign-in reads it ahead of the role's own base for role limits and
// the custom-role permission fallback, so a stale value keeps the old role's.
func setAssignmentRole(payload map[string]any, roleType, roleID string) {
	payload["role_type"] = roleType
	payload["base_role_type"] = roleType
	payload["role_id"] = nullableRoleID(roleID)
}

func normalizeAssignmentStatus(status string) string {
	return strings.ToLower(strings.TrimSpace(status))
}

func validAssignmentStatus(status string) bool {
	switch status {
	case "active", "inactive", "pending", "rejected", "revoked", "expired":
		return true
	default:
		return false
	}
}

func assignmentRoleType(row map[string]any) string {
	roleType := normalizeRoleType(conv.AsString(row["role_type"]))
	if roleType == "" {
		roleType = normalizeRoleType(conv.AsString(row["base_role_type"]))
	}
	return roleType
}

func userRoleAdministrativelyActive(row map[string]any) bool {
	if active, exists := row["is_active"]; exists && !conv.ToBool(active) {
		return false
	}
	status := normalizeAssignmentStatus(conv.AsString(row["status"]))
	return status == "" || status == "active"
}

func userRoleRevocationComplete(row map[string]any) bool {
	if row["deleted_at"] != nil {
		return true
	}
	return normalizeAssignmentStatus(conv.AsString(row["status"])) == "revoked"
}

func userRoleAssignmentActiveAt(row map[string]any, now time.Time) bool {
	if !userRoleAdministrativelyActive(row) {
		return false
	}
	if start, ok := assignmentTime(row["valid_from"]); ok && start.After(now) {
		return false
	}
	if end, ok := assignmentTime(row["expires_at"]); ok && !end.After(now) {
		return false
	}
	return true
}

func assignmentMetadataEffective(metadata assignmentMetadata, now time.Time) bool {
	return userRoleAssignmentActiveAt(assignmentMetadataPayload(metadata), now)
}

func assignmentTime(value any) (time.Time, bool) {
	switch typed := value.(type) {
	case time.Time:
		return typed, true
	case *time.Time:
		if typed != nil {
			return *typed, true
		}
	case string:
		parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(typed))
		return parsed, err == nil
	}
	return time.Time{}, false
}

func assignmentRowsForScope(rows []map[string]any, tenantID, companyID string) []map[string]any {
	result := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		if strings.TrimSpace(conv.AsString(row["tenant_id"])) == tenantID &&
			strings.TrimSpace(conv.AsString(row["company_id"])) == companyID {
			result = append(result, row)
		}
	}
	return result
}

func validateManagedAssignmentScope(resolved tenant.ResolvedScope, row map[string]any) error {
	rowTenantID := strings.TrimSpace(conv.AsString(row["tenant_id"]))
	if rowTenantID == "" {
		if !tenant.IsPlatformAdminRole(resolved.Role) {
			return apperr.NotFoundMsg("user role assignment not found")
		}
	} else if !tenant.IsPlatformAdminRole(resolved.Role) && rowTenantID != strings.TrimSpace(resolved.TenantID) {
		return apperr.NotFoundMsg("user role assignment not found")
	}
	if tenant.IsPlatformAdminRole(resolved.Role) || tenant.IsTenantAdminRole(resolved.Role) || resolved.IsSetupAdmin() {
		return nil
	}
	rowCompanyID := strings.TrimSpace(conv.AsString(row["company_id"]))
	if rowCompanyID == "" || rowCompanyID != strings.TrimSpace(resolved.CompanyID) {
		return apperr.NotFoundMsg("user role assignment not found")
	}
	return nil
}

func ensureTenantAdminContinuity(
	ctx context.Context,
	repo interface {
		ListForUpdate(context.Context, string, map[string]any, int32, int32) ([]map[string]any, int64, error)
	},
	assignmentID, tenantID string,
	requiredUntil time.Time,
) error {
	// A tenant can hold more active assignments than one repository page, and
	// the other administrator may be on any of them.
	filters := map[string]any{"tenant_id": strings.TrimSpace(tenantID), "is_active": true}
	now := time.Now().UTC()
	for offset := int32(0); ; offset += roleAssignmentPage {
		rows, _, err := repo.ListForUpdate(ctx, "UserRole", filters, roleAssignmentPage, offset)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if conv.AsString(row["id"]) == assignmentID || !tenantWideAssignmentRole(assignmentRoleType(row)) ||
				strings.TrimSpace(conv.AsString(row["company_id"])) != "" {
				continue
			}
			if userRoleAssignmentActiveAt(row, now) {
				candidateExpiry, expires := assignmentTime(row["expires_at"])
				if requiredUntil.IsZero() && !expires {
					return nil
				}
				if !requiredUntil.IsZero() && (!expires || candidateExpiry.After(requiredUntil) || candidateExpiry.Equal(requiredUntil)) {
					return nil
				}
			}
		}
		if len(rows) < int(roleAssignmentPage) {
			break
		}
	}
	return apperr.Conflict("cannot leave the tenant without continuous active tenant administrator coverage")
}

func clearOtherDefaultAssignments(
	ctx context.Context,
	repo interface {
		ListForUpdate(context.Context, string, map[string]any, int32, int32) ([]map[string]any, int64, error)
		Update(context.Context, string, string, map[string]any) (map[string]any, error)
	},
	assignment map[string]any,
) ([]roleAssignmentDefaultChange, error) {
	rows, _, err := repo.ListForUpdate(ctx, "UserRole", map[string]any{
		"auth_user_id": conv.AsString(assignment["auth_user_id"]),
		"tenant_id":    conv.AsString(assignment["tenant_id"]),
	}, maxRoleAssignmentRows, 0)
	if err != nil {
		return nil, err
	}
	changes := []roleAssignmentDefaultChange{}
	for _, row := range rows {
		if conv.AsString(row["id"]) == conv.AsString(assignment["id"]) ||
			!conv.ToBool(row["is_default"]) {
			continue
		}
		updated, err := repo.Update(ctx, "UserRole", conv.AsString(row["id"]), map[string]any{"is_default": false})
		if err != nil {
			return nil, err
		}
		changes = append(changes, roleAssignmentDefaultChange{previous: cloneAssignment(row), updated: updated})
	}
	return changes, nil
}

func canChangeAssignmentDefaults(resolved tenant.ResolvedScope) bool {
	return tenant.IsPlatformAdminRole(resolved.Role) || tenant.IsTenantAdminRole(resolved.Role) || resolved.IsSetupAdmin()
}

func tenantWideAssignmentRole(roleType string) bool {
	return !tenant.IsPlatformAdminRole(roleType) && tenant.IsTenantAdminRole(roleType)
}

func cloneAssignment(row map[string]any) map[string]any {
	copy := make(map[string]any, len(row))
	for key, value := range row {
		copy[key] = value
	}
	return copy
}

func assignmentResponse(row map[string]any) map[string]any {
	status := normalizeAssignmentStatus(conv.AsString(row["status"]))
	if status == "" && userRoleAdministrativelyActive(row) {
		status = "active"
	}
	return map[string]any{
		"assignment_id": conv.AsString(row["id"]),
		"id":            conv.AsString(row["id"]),
		"user_id":       conv.AsString(row["auth_user_id"]),
		"role_type":     assignmentRoleType(row),
		"role_id":       conv.AsString(row["role_id"]),
		"tenant_id":     conv.AsString(row["tenant_id"]),
		"company_id":    conv.AsString(row["company_id"]),
		"is_active":     conv.ToBool(row["is_active"]),
		"is_default":    conv.ToBool(row["is_default"]),
		"status":        status,
		"approval_note": conv.AsString(row["approval_note"]),
		"valid_from":    row["valid_from"],
		"expires_at":    row["expires_at"],
		"assigned_by":   conv.AsString(row["assigned_by"]),
		"assigned_date": row["assigned_date"],
		"warehouse_ids": rowBranches(row),
	}
}
