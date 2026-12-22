package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ResolvePosRegisterContext returns the tenant and company that own a register, after
// verifying the caller may access that company. A register-only POS deep link resolves its scope
// before scoped getPosInitData calls (X-Company-ID must match the register).
func (s *DefaultService) ResolvePosRegisterContext(
	ctx context.Context,
	req types.ResolveRegisterRequest,
) (*types.ResolveRegisterResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ResolvePosRegisterContext")
	defer span.End()
	ctx = logging.WithOperation(ctx, "pos", "ResolvePosRegisterContext")
	registerID := req.RegisterID
	if registerID == "" {
		return nil, apperr.BadRequest("register_id is required")
	}

	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return nil, err
	}
	if resolved.UserID == "" {
		return nil, apperr.Unauthorized("authentication required")
	}

	// The register's home, not the session's company: a paired terminal resolves
	// its register before the session is switched to the register's company.
	tenantID, companyID, err := s.posRepo.ResolveRegisterHome(ctx, registerID)
	if err != nil {
		return nil, err
	}

	if !resolved.Scope.IsPlatformSuperUser() {
		allowed, aerr := s.companyAccess.CheckUserCompanyAccess(ctx, resolved.UserID, companyID, tenantID)
		if aerr != nil {
			return nil, apperr.Internal("check company access", aerr)
		}
		if !allowed {
			return nil, apperr.NotFound("register", registerID)
		}
	}

	// Load the register under its home company scope. Caller X-Company-ID may point at a
	// different workspace; ResolveRegisterHome + access check already validated this row.
	registerScope := tenant.WithScope(ctx, tenant.Scope{
		TenantID:     tenantID,
		CompanyID:    companyID,
		UserID:       resolved.UserID,
		Role:         resolved.Role,
		BaseRoleType: resolved.BaseRoleType,
		RoleID:       resolved.RoleID,
		Held:         resolved.Held,
	})
	raw, err := s.Repo().Get(registerScope, "Register", registerID)
	if err != nil {
		return nil, err
	}
	register, err := conv.ToStructResult[*types.Register](raw)
	if err != nil {
		return nil, err
	}

	if err := s.blindRegister(ctx, register); err != nil {
		return nil, err
	}
	resp := &types.ResolveRegisterResponse{
		Success: true,
	}
	resp.Register = register
	return resp, nil
}
