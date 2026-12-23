package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/system/types"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/workspacedata"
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
	stored, err := s.readWorkspacePolicies(ctx, scope.TenantID, "")
	if err != nil {
		return nil, s.LogDomainError(ctx, "workspace_policies", err)
	}
	return s.workspacePoliciesResponse(stored), nil
}

// workspacePolicies are the policy columns of a workspace. A nil auditDays is
// the standard period.
type workspacePolicies struct {
	mfa       string
	auditDays *int
}

func (p workspacePolicies) auditFields() map[string]any {
	fields := map[string]any{"mfa_enforcement": p.mfa, "audit_retention_days": "standard"}
	if p.auditDays != nil {
		fields["audit_retention_days"] = *p.auditDays
	}
	return fields
}

func (s *DefaultService) readWorkspacePolicies(ctx context.Context, tenantID, lock string) (workspacePolicies, error) {
	var p workspacePolicies
	err := postgres.Querier(ctx, s.dbPool).QueryRow(ctx,
		`SELECT COALESCE(mfa_enforcement, 'off'), audit_retention_days FROM tenants WHERE id = $1 AND deleted_at IS NULL `+lock,
		tenantID,
	).Scan(&p.mfa, &p.auditDays)
	return p, err
}

func (s *DefaultService) workspacePoliciesResponse(p workspacePolicies) *types.WorkspacePoliciesResponse {
	standard := audit.EffectiveRetentionDays(s.cfg.AuditRetentionDays)
	out := &types.WorkspacePoliciesResponse{
		MfaEnforcement:             p.mfa,
		AuditRetentionDays:         standard,
		AuditRetentionIsStandard:   p.auditDays == nil,
		AuditRetentionStandardDays: standard,
		AuditRetentionMinDays:      audit.MinRetentionDays,
	}
	if p.auditDays != nil {
		out.AuditRetentionDays = *p.auditDays
	}
	return out
}

func (s *DefaultService) UpdateTenantWorkspacePolicies(ctx context.Context, req types.UpdateWorkspacePoliciesRequest) (*types.WorkspacePoliciesResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.UpdateTenantWorkspacePolicies")
	defer span.End()
	scope, err := requireWorkspaceAdmin(ctx)
	if err != nil {
		return nil, err
	}

	if req.MfaEnforcement == nil && req.AuditRetentionDays == nil {
		return s.GetTenantWorkspacePolicies(ctx, struct{}{})
	}
	var mfa string
	if req.MfaEnforcement != nil {
		if mfa, err = normalizeMfaEnforcement(*req.MfaEnforcement); err != nil {
			return nil, apperr.BadRequest(err.Error())
		}
		if s.linearBitsSignIn && mfa != "off" {
			return nil, apperr.Conflict("people sign in with their LinearBits account, which has no second step yet, so the workspace cannot require one")
		}
	}
	if days := req.AuditRetentionDays; days != nil && *days != 0 && (*days < audit.MinRetentionDays || *days > audit.MaxRetentionDays) {
		return nil, apperr.Validation(fmt.Sprintf("the audit log must be kept between %d and %d days", audit.MinRetentionDays, audit.MaxRetentionDays))
	}

	var saved workspacePolicies
	err = postgres.WithAudit(ctx, s.dbPool, func(ctx context.Context) (*audit.Entry, error) {
		old, err := s.readWorkspacePolicies(ctx, scope.TenantID, "FOR UPDATE")
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("tenant", scope.TenantID)
		}
		if err != nil {
			return nil, err
		}
		saved = old
		if req.MfaEnforcement != nil {
			saved.mfa = mfa
		}
		if days := req.AuditRetentionDays; days != nil {
			saved.auditDays = nil
			if *days != 0 {
				saved.auditDays = days
			}
		}
		if _, err := postgres.Querier(ctx, s.dbPool).Exec(ctx,
			`UPDATE tenants SET mfa_enforcement = $2, audit_retention_days = $3, updated_at = NOW() WHERE id = $1`,
			scope.TenantID, saved.mfa, saved.auditDays,
		); err != nil {
			return nil, err
		}
		return workspaceSecurityEntry(ctx, "WorkspacePolicy", scope.TenantID, "update", old.auditFields(), saved.auditFields()), nil
	})
	if err != nil {
		return nil, s.LogDomainError(ctx, "workspace_policies", err)
	}
	return s.workspacePoliciesResponse(saved), nil
}

// workspaceSecurityEntry is the audit entry of a change to how the whole
// workspace is protected, or nil when the save changed nothing.
func workspaceSecurityEntry(ctx context.Context, entityType, tenantID, action string, before, after map[string]any) *audit.Entry {
	changes := audit.Diff(before, after)
	if len(changes) == 0 {
		return nil
	}
	entry := audit.NewEntry(ctx, entityType, tenantID, action)
	entry.TenantID, entry.CompanyID = tenantID, ""
	entry.Severity = audit.SeverityHigh
	entry.Changes = changes
	return &entry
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
// live tenant). The owner can restore it until the date in the answer.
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

	var subStatus string
	err = s.dbPool.QueryRow(ctx,
		`SELECT COALESCE(subscription_status, '') FROM tenants WHERE id = $1 AND deleted_at IS NULL`,
		scope.TenantID,
	).Scan(&subStatus)
	if err != nil {
		return nil, s.LogDomainError(ctx, "delete_workspace", err)
	}
	if openSubscriptionStatuses[strings.ToLower(strings.TrimSpace(subStatus))] {
		return nil, apperr.Conflict("cancel or resolve billing before deleting the workspace")
	}
	_, restoreUntil, err := s.workspaces.Delete(ctx, scope.TenantID, req.ConfirmationName, scope.UserID)
	if err != nil {
		return nil, s.LogDomainError(ctx, "delete_workspace", err)
	}
	workspacedata.ApplyToSessions(ctx, scope.TenantID, true)
	return &types.DeleteTenantWorkspaceResponse{Success: true, Message: "workspace deleted", RestoreUntil: restoreUntil}, nil
}
