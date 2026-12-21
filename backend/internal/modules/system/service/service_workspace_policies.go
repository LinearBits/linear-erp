package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/system/types"
	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func requireWorkspaceTenant(ctx context.Context) (tenant.Scope, error) {
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" {
		return tenant.Scope{}, apperr.Unauthorized("tenant context required")
	}
	return scope, nil
}

// requireWorkspaceAdmin is requireWorkspaceTenant for a change to how the
// whole workspace signs in (MFA, single sign-on). Those bind every company,
// so the admin of one company (who holds settings:configure through the
// company_admin wildcard) cannot make them: pointing single sign-on at an
// identity provider of their own would sign them in as the owner.
func requireWorkspaceAdmin(ctx context.Context) (tenant.Scope, error) {
	scope, err := requireWorkspaceTenant(ctx)
	if err != nil {
		return tenant.Scope{}, err
	}
	if !tenant.IsTenantAdminRole(scope.Role) {
		return tenant.Scope{}, apperr.Forbidden("only a workspace owner can change sign-in security")
	}
	return scope, nil
}

func normalizeMfaEnforcement(v string) (string, error) {
	switch strings.TrimSpace(strings.ToLower(v)) {
	case "off", "":
		return "off", nil
	case "admins":
		return "admins", nil
	case "all":
		return "all", nil
	default:
		return "", fmt.Errorf("invalid mfa_enforcement")
	}
}

func (s *DefaultService) GetTenantWorkspacePolicies(ctx context.Context, _ struct{}) (*types.WorkspacePoliciesResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetTenantWorkspacePolicies")
	defer span.End()
	scope, err := requireWorkspaceTenant(ctx)
	if err != nil {
		return nil, err
	}
	var mfa string
	err = s.dbPool.QueryRow(ctx,
		`SELECT COALESCE(mfa_enforcement, 'off') FROM tenants WHERE id = $1 AND deleted_at IS NULL`,
		scope.TenantID,
	).Scan(&mfa)
	if err != nil {
		return nil, s.LogDomainError(ctx, "workspace_policies", err)
	}
	return &types.WorkspacePoliciesResponse{MfaEnforcement: mfa}, nil
}

func (s *DefaultService) UpdateTenantWorkspacePolicies(ctx context.Context, req types.UpdateWorkspacePoliciesRequest) (*types.WorkspacePoliciesResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.UpdateTenantWorkspacePolicies")
	defer span.End()
	scope, err := requireWorkspaceAdmin(ctx)
	if err != nil {
		return nil, err
	}

	if req.MfaEnforcement == nil {
		return s.GetTenantWorkspacePolicies(ctx, struct{}{})
	}
	mfa, err := normalizeMfaEnforcement(*req.MfaEnforcement)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	tag, err := s.dbPool.Exec(ctx,
		`UPDATE tenants SET mfa_enforcement = $2, updated_at = NOW() WHERE id = $1 AND deleted_at IS NULL`,
		scope.TenantID, mfa,
	)
	if err != nil {
		return nil, s.LogDomainError(ctx, "workspace_policies", err)
	}
	if tag.RowsAffected() == 0 {
		return nil, apperr.NotFound("tenant", scope.TenantID)
	}
	return s.GetTenantWorkspacePolicies(ctx, struct{}{})
}

// openSubscriptionStatuses are the Stripe statuses of a subscription Stripe
// still holds open (billing's GetActiveSubscription): an unpaid, paused or
// incomplete one bills again once its invoice is paid or it is resumed.
var openSubscriptionStatuses = map[string]bool{
	"active": true, "trialing": true, "past_due": true, "unpaid": true, "paused": true, "incomplete": true,
}

// DeleteTenantWorkspace closes the caller's workspace. Only the workspace
// owner (tenant admin) can do it, by typing the workspace name, and not while a
// subscription is still billing. The tenant is soft-deleted: every request from
// its users is refused from then on (the per-request account check requires a
// live tenant), and its data stays until retention purges it.
func (s *DefaultService) DeleteTenantWorkspace(ctx context.Context, req types.DeleteTenantWorkspaceRequest) (*types.DeleteTenantWorkspaceResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.DeleteTenantWorkspace")
	defer span.End()
	scope, err := requireWorkspaceTenant(ctx)
	if err != nil {
		return nil, err
	}
	if !tenant.IsTenantAdminRole(scope.Role) || tenant.IsPlatformAdminRole(scope.Role) {
		return nil, apperr.Forbidden("only the workspace owner can delete the workspace")
	}

	var name, subStatus string
	err = s.dbPool.QueryRow(ctx,
		`SELECT name, COALESCE(subscription_status, '') FROM tenants WHERE id = $1 AND deleted_at IS NULL`,
		scope.TenantID,
	).Scan(&name, &subStatus)
	if err != nil {
		return nil, s.LogDomainError(ctx, "delete_workspace", err)
	}
	if strings.TrimSpace(req.ConfirmationName) != strings.TrimSpace(name) {
		return nil, apperr.BadRequest("confirmation name does not match workspace name")
	}
	if openSubscriptionStatuses[strings.ToLower(strings.TrimSpace(subStatus))] {
		return nil, apperr.Conflict("cancel or resolve billing before deleting the workspace")
	}

	tag, err := s.dbPool.Exec(ctx,
		`UPDATE tenants SET deleted_at = NOW(), is_active = FALSE, updated_at = NOW() WHERE id = $1 AND deleted_at IS NULL`,
		scope.TenantID,
	)
	if err != nil {
		return nil, s.LogDomainError(ctx, "delete_workspace", err)
	}
	if tag.RowsAffected() == 0 {
		return nil, apperr.NotFound("Tenant", scope.TenantID)
	}
	platformhttp.InvalidateTenantCache(scope.TenantID)
	authcore.ForgetTenantUserStatus(scope.TenantID)
	authcore.DisconnectTenantWS(scope.TenantID)
	authcore.PublishRBACPolicyInvalidation(tenant.WithScope(ctx, tenant.Scope{TenantID: scope.TenantID}), "")
	if s.auditWriter != nil {
		s.auditWriter.Write(ctx, "Tenant", scope.TenantID, "workspace_deleted", map[string]any{
			"name":       name,
			"deleted_by": scope.UserID,
		})
	}
	return &types.DeleteTenantWorkspaceResponse{Success: true, Message: "workspace deleted"}, nil
}
