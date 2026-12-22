package invitationshttp

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	invsvc "github.com/LinearBits/linear-erp/internal/modules/invitations/service"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// Routes serves the authenticated company-invitation endpoints. The public
// accept flow is the acceptInvitation/validateInvitationToken functions.
type Routes struct {
	svc  invsvc.Service
	auth plugincaps.AuthorizationPort
}

// NewRoutes creates the invitation handlers.
func NewRoutes(svc invsvc.Service, auth plugincaps.AuthorizationPort) *Routes {
	return &Routes{svc: svc, auth: auth}
}

// HandleCreateInvitation handles POST /companies/{companyId}/invitations.
func (h *Routes) HandleCreateInvitation(w http.ResponseWriter, r *http.Request) {
	type createInvitationBody struct {
		Email string `json:"email"`
		Role  string `json:"role"`
		// Roles gives several roles, custom ones and branch limits included.
		Roles []plugincaps.CompanyRole `json:"roles"`
	}
	platformhttp.HandleJSON(platformhttp.HandleJSONOptions{
		Resource: "invitation", Action: plugincaps.ActionCreate,
		LogModule: "invitations", LogAction: "create",
		Auth: h.auth, StrictDecode: true, SuccessStatus: http.StatusCreated,
	}, func(ctx context.Context, req createInvitationBody) (any, error) {
		return h.svc.CreateInvitation(ctx, invsvc.CreateInvitationInput{
			Email:     req.Email,
			Role:      req.Role,
			Roles:     req.Roles,
			CompanyID: chi.URLParamFromCtx(ctx, "companyId"),
		})
	})(w, r)
}

// HandleListInvitations handles GET /companies/{companyId}/invitations.
func (h *Routes) HandleListInvitations(w http.ResponseWriter, r *http.Request) {
	platformhttp.HandleJSONNoBody(platformhttp.HandleJSONOptions{
		Resource: "invitation", Action: plugincaps.ActionView,
		LogModule: "invitations", LogAction: "list",
		Auth: h.auth,
	}, func(ctx context.Context, r *http.Request) (any, error) {
		return h.svc.ListByCompany(pagination.WithQuery(ctx, r.URL.Query()), chi.URLParam(r, "companyId"), r.URL.Query().Get("include_expired") == "true")
	})(w, r)
}

// HandleResendInvitation handles POST /companies/{companyId}/invitations/{id}/resend:
// a new link for a pending invitation, emailed again and returned to the caller.
func (h *Routes) HandleResendInvitation(w http.ResponseWriter, r *http.Request) {
	platformhttp.HandleJSONNoBody(platformhttp.HandleJSONOptions{
		Resource: "invitation", Action: plugincaps.ActionCreate,
		LogModule: "invitations", LogAction: "resend",
		Auth: h.auth,
	}, func(ctx context.Context, r *http.Request) (any, error) {
		return h.svc.ResendInvitation(ctx, chi.URLParam(r, "id"), chi.URLParam(r, "companyId"))
	})(w, r)
}

// HandleDeleteInvitation handles DELETE /companies/{companyId}/invitations/{id}.
func (h *Routes) HandleDeleteInvitation(w http.ResponseWriter, r *http.Request) {
	platformhttp.HandleJSONNoBody(platformhttp.HandleJSONOptions{
		Resource: "invitation", Action: plugincaps.ActionDelete,
		LogModule: "invitations", LogAction: "delete",
		Auth: h.auth,
	}, func(ctx context.Context, r *http.Request) (any, error) {
		if err := h.svc.DeleteInvitation(ctx, chi.URLParam(r, "id"), chi.URLParam(r, "companyId")); err != nil {
			return nil, err
		}
		return map[string]string{"status": "revoked"}, nil
	})(w, r)
}
