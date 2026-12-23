package repository

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/audit/breakglass"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/rolelevel"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var highPrivilegeRoleTypes = map[string]bool{
	"platform_admin": true,
	"tenant_admin":   true,
	"company_admin":  true,
}

func validateUserRoleAssignment(scope tenant.Scope, payload map[string]any) error {
	if payload == nil {
		return apperr.Validation("user role payload is required")
	}
	callerRole := strings.ToLower(strings.TrimSpace(scope.Role))
	if !tenant.IsTenantAdminRole(callerRole) && !scope.IsSetupAdmin() {
		scopeCompanyID := strings.TrimSpace(scope.CompanyID)
		if scopeCompanyID == "" {
			return apperr.Forbidden("company context required for role assignment")
		}
		targetCompanyID := strings.TrimSpace(asString(payload["company_id"]))
		if targetCompanyID == "" {
			payload["company_id"] = scopeCompanyID
		} else if targetCompanyID != scopeCompanyID {
			return apperr.Forbidden("cannot assign a role outside the caller's company")
		}
	}
	roleType := strings.ToLower(strings.TrimSpace(asString(payload["role_type"])))
	if roleType == "" {
		return nil
	}
	if !rolelevel.CanAssign(callerRole, roleType) {
		return apperr.Forbidden("you can only give people roles below your own; ask somebody with a higher role")
	}
	if !highPrivilegeRoleTypes[roleType] {
		return nil
	}
	if tenant.IsPlatformAdminRole(callerRole) {
		return nil
	}
	status := strings.ToLower(strings.TrimSpace(asString(payload["status"])))
	isActive := userRoleRequiresAuthUserID(payload)
	if raw, ok := payload["is_active"].(bool); ok {
		isActive = raw
	}
	activating := status == "active" || (isActive && status != "pending" && status != "rejected")
	if activating {
		return apperr.Forbidden("high-privilege role assignments require platform admin approval")
	}
	return nil
}

func (r *PostgresEntityRepository) validateUserRoleMutationCompanyScope(
	ctx context.Context,
	id string,
	scope tenant.Scope,
) error {
	row, err := r.Get(ctx, "UserRole", id)
	if err != nil {
		return err
	}
	if err := enforceFetchedRowMatchesScope("userrole", row, scope); err != nil {
		return err
	}
	if err := validateExistingUserRoleMutationPrivilege(scope, row); err != nil {
		return err
	}
	return validateUserRoleRowCompanyScope(scope, row)
}

func validateExistingUserRoleMutationPrivilege(scope tenant.Scope, row map[string]any) error {
	callerRole := strings.ToLower(strings.TrimSpace(scope.Role))
	if tenant.IsPlatformAdminRole(callerRole) || scope.IsSetupAdmin() {
		return nil
	}
	roleType := strings.ToLower(strings.TrimSpace(asString(row["role_type"])))
	if roleType == "" {
		roleType = strings.ToLower(strings.TrimSpace(asString(row["base_role_type"])))
	}
	if roleType == "" || !rolelevel.CanAssign(callerRole, roleType) {
		return apperr.Forbidden("only somebody with a higher role can change this role")
	}
	return nil
}

func validateUserRoleRowCompanyScope(scope tenant.Scope, row map[string]any) error {
	if tenant.IsTenantAdminRole(scope.Role) || scope.IsSetupAdmin() {
		return nil
	}
	rowCompanyID := strings.TrimSpace(asString(row["company_id"]))
	if strings.TrimSpace(scope.CompanyID) == "" || rowCompanyID != strings.TrimSpace(scope.CompanyID) {
		return apperr.NotFound("userrole", strings.TrimSpace(asString(row["id"])))
	}
	return nil
}

func (r *PostgresEntityRepository) validateUserRoleStatusActivation(
	ctx context.Context,
	id string,
	scope tenant.Scope,
	payload map[string]any,
) error {
	if payload == nil {
		return nil
	}
	status, ok := payload["status"]
	if !ok {
		return nil
	}
	if strings.ToLower(strings.TrimSpace(asString(status))) != "active" {
		return nil
	}
	callerRole := strings.ToLower(strings.TrimSpace(scope.Role))
	if tenant.IsPlatformAdminRole(callerRole) {
		return nil
	}
	roleType := strings.ToLower(strings.TrimSpace(asString(payload["role_type"])))
	if roleType == "" && strings.TrimSpace(id) != "" {
		row, err := r.Get(ctx, "UserRole", id)
		if err != nil {
			return err
		}
		roleType = strings.ToLower(strings.TrimSpace(asString(row["role_type"])))
	}
	if roleType != "" && highPrivilegeRoleTypes[roleType] {
		return apperr.Forbidden("high-privilege role activation requires platform admin approval")
	}
	return nil
}

func validateApprovalWorkflowCreate(payload map[string]any) error {
	if payload == nil {
		return apperr.Validation("approval workflow payload is required")
	}
	entityType := strings.TrimSpace(asString(payload["entity_type"]))
	if entityType == "" {
		return apperr.Validation("entity_type is required")
	}
	entityID := strings.TrimSpace(asString(payload["entity_id"]))
	if entityID == "" {
		return apperr.Validation("entity_id is required")
	}
	status := strings.ToLower(strings.TrimSpace(asString(payload["status"])))
	if status == "" {
		payload["status"] = "pending"
		status = "pending"
	}
	if status == "approved" || status == "rejected" {
		return apperr.Validation("approval workflow cannot be created in a terminal status")
	}
	return nil
}

func (r *PostgresEntityRepository) validateUserRoleDelete(
	ctx context.Context,
	id string,
	scope tenant.Scope,
) error {
	if strings.TrimSpace(id) == "" {
		return apperr.Validation("id is required")
	}
	row, err := r.Get(ctx, "UserRole", id)
	if err != nil {
		return err
	}
	if err := enforceFetchedRowMatchesScope("userrole", row, scope); err != nil {
		return err
	}
	if err := validateUserRoleRowCompanyScope(scope, row); err != nil {
		return err
	}
	if err := validateExistingUserRoleMutationPrivilege(scope, row); err != nil {
		return err
	}
	roleType := strings.ToLower(strings.TrimSpace(asString(row["role_type"])))
	if roleType == "" || !highPrivilegeRoleTypes[roleType] {
		return nil
	}
	status := strings.ToLower(strings.TrimSpace(asString(row["status"])))
	isActive := userRoleRequiresAuthUserID(row)
	if raw, ok := row["is_active"].(bool); ok {
		isActive = raw
	}
	if status == "active" || (isActive && status != "pending" && status != "rejected") {
		callerRole := strings.ToLower(strings.TrimSpace(scope.Role))
		if !tenant.IsPlatformAdminRole(callerRole) {
			return apperr.Forbidden("active high-privilege role assignments require platform admin to delete")
		}
	}
	return nil
}

func (r *PostgresEntityRepository) validateApprovalWorkflowUpdate(
	ctx context.Context,
	id string,
	payload map[string]any,
) error {
	if payload == nil {
		return nil
	}
	newStatus := strings.ToLower(strings.TrimSpace(asString(payload["status"])))
	if newStatus != "approved" && newStatus != "rejected" {
		return nil
	}

	row, err := r.Get(ctx, "ApprovalWorkflow", id)
	if err != nil {
		return err
	}
	current := strings.ToLower(strings.TrimSpace(asString(row["status"])))
	if current != "pending" {
		return apperr.Conflict("approval workflow is not pending")
	}

	scope := tenant.FromContext(ctx)
	callerRole := strings.ToLower(strings.TrimSpace(scope.Role))

	requiredApprovers := parseApproverRolesWithContext(ctx, row["required_approvers"])

	// Separation-of-duties: when a workflow designates specific required
	// approvers, honor that list even for tenant_admin/admin. An admin bypass
	// here would let any admin approve (e.g. their own high-value PO),
	// defeating SoD. Platform admins retain override for break-glass with audit.
	if tenant.IsPlatformAdminRole(callerRole) {
		if breakglass.Active(ctx) {
			breakglass.Log(ctx, "approval.sod_bypass",
				slog.String("actor_user_id", scope.UserID),
				slog.String("actor_role", scope.Role),
				slog.String("tenant_id", scope.TenantID),
				slog.String("company_id", scope.CompanyID),
				slog.String("approval_id", id),
				slog.String("new_status", newStatus),
			)
			return nil
		}
		return apperr.Forbidden("platform admin approval override requires break-glass headers")
	}
	if approvalchain.IsChainRequest(row) {
		// A chain request is decided by the approvers of the stage it waits at;
		// by its requester, or by someone who approved an earlier stage, only
		// when nobody else can (the service's rule).
		actor, err := approvalchain.DecidingActor(ctx, row)
		if err != nil {
			return err
		}
		return approvalchain.Authorize(row, actor)
	}
	if len(requiredApprovers) == 0 &&
		(callerRole == "tenant_admin" || callerRole == "admin") {
		// No specific approvers designated: fall back to admin authority.
		return nil
	}

	for _, role := range requiredApprovers {
		if approvalchain.RoleSatisfies(role, scope.RoleNames()...) {
			return nil
		}
	}
	// Somebody who stands in for an absent approver decides what they would.
	standIn, err := approvalchain.RoleStandIn(ctx, row, requiredApprovers)
	if err != nil {
		return err
	}
	if standIn != nil {
		return nil
	}
	return apperr.Forbidden("You are not one of the approvers of this request.")
}

func parseApproverRoles(raw any) []string {
	return parseApproverRolesWithContext(logging.RootContext("repository", "approval_workflow"), raw)
}

func parseApproverRolesWithContext(ctx context.Context, raw any) []string {
	if raw == nil {
		return nil
	}
	switch v := raw.(type) {
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s := strings.ToLower(strings.TrimSpace(asString(item))); s != "" {
				out = append(out, s)
			}
		}
		return out
	case []string:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s := strings.ToLower(strings.TrimSpace(item)); s != "" {
				out = append(out, s)
			}
		}
		return out
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return nil
		}
		var parsed []string
		if err := json.Unmarshal([]byte(s), &parsed); err == nil {
			return normalizeApproverRoles(parsed)
		}
		return []string{strings.ToLower(s)}
	default:
		b, err := json.Marshal(raw)
		if err != nil {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "db.entity.approval_workflow.approver_roles_marshal_failed",
				logging.ErrorAttr(err),
				slog.String(logging.FieldFailureLocation, "repository.parseApproverRoles"),
				slog.String(logging.FieldFailureStep, "marshal"),
			)
			return nil
		}
		var parsed []string
		if err := json.Unmarshal(b, &parsed); err != nil {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "db.entity.approval_workflow.approver_roles_unmarshal_failed",
				logging.ErrorAttr(err),
				slog.String(logging.FieldFailureLocation, "repository.parseApproverRoles"),
				slog.String(logging.FieldFailureStep, "unmarshal"),
			)
			return nil
		}
		return normalizeApproverRoles(parsed)
	}
}

func normalizeApproverRoles(in []string) []string {
	out := make([]string, 0, len(in))
	for _, item := range in {
		if s := strings.ToLower(strings.TrimSpace(item)); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func (r *PostgresEntityRepository) validateScopedEntityWrite(
	ctx context.Context,
	entityKey, id string,
	scope tenant.Scope,
) error {
	if r == nil || r.db == nil {
		return apperr.Forbidden("record outside data scope")
	}
	switch entityKey {
	case "document", "task":
		row, err := r.Get(ctx, entityKey, id)
		if err != nil {
			return err
		}
		return enforceFetchedRowMatchesScope(entityKey, row, scope)
	default:
		return nil
	}
}
