package invitations

import (
	"context"
	"strings"

	invitationshttp "github.com/LinearBits/linear-erp/internal/modules/invitations/handlers/http"
	invrepo "github.com/LinearBits/linear-erp/internal/modules/invitations/repository"
	invservice "github.com/LinearBits/linear-erp/internal/modules/invitations/service"
	invtypes "github.com/LinearBits/linear-erp/internal/modules/invitations/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// InvitationsModule implements pluginkit.Module for company invitations.
type InvitationsModule struct {
	pluginkit.NoOpMethods
	deps pluginkit.ServiceDeps
	svc  invservice.Service
}

// NewModule creates a new invitations module.
func NewModule(deps pluginkit.ServiceDeps, svc invservice.Service) *InvitationsModule {
	return &InvitationsModule{deps: deps, svc: svc}
}

func init() {
	pluginkit.RegisterModule(invitationsManifest, func(deps pluginkit.ServiceDeps, container any) pluginkit.Module {
		_ = pluginkit.MustModuleServices(container, "invitations")
		// A nil *email.Service must not become a non-nil interface.
		var mail invtypes.EmailSender
		if deps.EmailSvc != nil {
			mail = deps.EmailSvc
		}
		svc := invservice.NewService(
			invrepo.NewRepository(deps.DB),
			pluginkit.UserWriteFromRegistry(deps.Registry),
			deps.TxMgr,
			mail,
			inviteAppBase(deps.Config.AppBaseURL, deps.Config.AppBaseDomain),
		).WithWorkspaceAddresses(pluginkit.SystemLookupFromRegistry(deps.Registry), deps.Config.AppBaseURL, deps.Config.AppBaseDomain).
			WithAudit(deps.Audit).
			WithMailQueue(deps.Mail).
			WithInviterAuthorization(pluginkit.AuthorizationFromRegistry(deps.Registry)).
			WithAccountSetup(pluginkit.AuthServiceFromRegistry(deps.Registry))
		return NewModule(deps, svc)
	})
}

func (m *InvitationsModule) Name() string { return "invitations" }

// Shutdown implements pluginkit.Shutdowner: it waits for invitation emails
// still being sent.
func (m *InvitationsModule) Shutdown(ctx context.Context) error {
	if d, ok := m.svc.(interface{ Drain(context.Context) error }); ok {
		return d.Drain(ctx)
	}
	return nil
}

func (m *InvitationsModule) RegisterFunctions(registry any) {
	invservice.RegisterFunctions(functions.MustRegistry(registry, "invitations"), m.svc)
}

func (m *InvitationsModule) RegisterRoutes(rAny any) {
	router := pluginkit.MustChiRouter(rAny, "invitations")
	h := invitationshttp.NewRoutes(m.svc, pluginkit.AuthorizationFromRegistry(m.deps.Registry))
	router.Post("/companies/{companyId}/invitations", h.HandleCreateInvitation)
	router.Get("/companies/{companyId}/invitations", h.HandleListInvitations)
	router.Delete("/companies/{companyId}/invitations/{id}", h.HandleDeleteInvitation)
	router.Post("/companies/{companyId}/invitations/{id}/resend", h.HandleResendInvitation)
}

// inviteAppBase is where invitation links point: the configured app origin
// (http://localhost:5201 in development keeps its scheme and port), else the
// base domain over https.
func inviteAppBase(appBaseURL, appBaseDomain string) string {
	if strings.TrimSpace(appBaseURL) != "" {
		return strings.TrimSpace(appBaseURL)
	}
	return strings.TrimSpace(appBaseDomain)
}
