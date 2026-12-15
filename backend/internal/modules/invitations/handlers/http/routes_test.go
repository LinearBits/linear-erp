package invitationshttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	invsvc "github.com/LinearBits/linear-erp/internal/modules/invitations/service"
	invtypes "github.com/LinearBits/linear-erp/internal/modules/invitations/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type denyAuth struct{}

func (denyAuth) Authorize(context.Context, plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	return plugincaps.AuthorizeResult{Allowed: false, Reason: "denied"}
}
func (denyAuth) CheckPermission(context.Context, string, string) error {
	return apperr.Unauthorized("unauthenticated")
}
func (denyAuth) CheckPermissionWithLimits(context.Context, string, string) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{}, apperr.Unauthorized("unauthenticated")
}
func (denyAuth) GetPermissions(context.Context, string, string) ([]string, error) {
	return nil, nil
}
func (denyAuth) PassesDataScope(context.Context, string, map[string]any) bool { return true }
func (denyAuth) StripUnpermittedFields(context.Context, string, map[string]any, string) map[string]any {
	return nil
}
func (denyAuth) StripReadRestrictedFields(context.Context, string, map[string]any) map[string]any {
	return nil
}
func (denyAuth) ApplyDataScopeToFilters(context.Context, string, map[string]any) map[string]any {
	return nil
}

type listSvc struct{ companyID string }

func (s *listSvc) CreateInvitation(context.Context, invsvc.CreateInvitationInput) (*invtypes.CreatedInvitation, error) {
	return nil, nil
}
func (s *listSvc) ListByCompany(_ context.Context, companyID string, includeExpired bool) ([]invtypes.Invitation, error) {
	s.companyID = companyID
	return []invtypes.Invitation{}, nil
}
func (s *listSvc) DeleteInvitation(context.Context, string, string) error { return nil }
func (s *listSvc) ResendInvitation(context.Context, string, string) (*invtypes.CreatedInvitation, error) {
	return nil, nil
}
func (s *listSvc) ValidateInvitationToken(context.Context, string) (*invtypes.ValidateInvitationResponse, error) {
	return nil, nil
}
func (s *listSvc) AcceptInvitation(context.Context, invtypes.InvitationAcceptRequest) (any, error) {
	return nil, nil
}

func TestHandleListInvitationsRejectsMissingRole(t *testing.T) {
	h := NewRoutes(&listSvc{}, denyAuth{})
	req := httptest.NewRequest(http.MethodGet, "/companies/co-1/invitations", nil)
	rec := httptest.NewRecorder()
	h.HandleListInvitations(rec, req)
	if rec.Code != http.StatusUnauthorized && rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want unauthorized or forbidden", rec.Code)
	}
}

func TestHandleListInvitationsUsesCompanyParam(t *testing.T) {
	svc := &listSvc{}
	h := NewRoutes(svc, allowAuth{})
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("companyId", "co-9")
	req := httptest.NewRequest(http.MethodGet, "/companies/co-9/invitations", nil)
	req = req.WithContext(context.WithValue(tenant.WithScope(req.Context(), tenant.Scope{
		TenantID: "ten-1", Role: "tenant_admin", CompanyID: "co-9",
	}), chi.RouteCtxKey, rctx))
	rec := httptest.NewRecorder()
	h.HandleListInvitations(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if svc.companyID != "co-9" {
		t.Fatalf("companyID = %q", svc.companyID)
	}
}

type allowAuth struct{}

func (allowAuth) Authorize(context.Context, plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	return plugincaps.AuthorizeResult{Allowed: true}
}
func (allowAuth) CheckPermission(context.Context, string, string) error { return nil }
func (allowAuth) CheckPermissionWithLimits(context.Context, string, string) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{}, nil
}
func (allowAuth) GetPermissions(context.Context, string, string) ([]string, error) {
	return nil, nil
}
func (allowAuth) PassesDataScope(context.Context, string, map[string]any) bool { return true }
func (allowAuth) StripUnpermittedFields(_ context.Context, _ string, data map[string]any, _ string) map[string]any {
	return data
}
func (allowAuth) StripReadRestrictedFields(_ context.Context, _ string, item map[string]any) map[string]any {
	return item
}
func (allowAuth) ApplyDataScopeToFilters(_ context.Context, _ string, filters map[string]any) map[string]any {
	return filters
}
