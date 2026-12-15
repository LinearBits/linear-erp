package invitations

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var invitationsManifest = pluginkit.New("invitations").
	Title("Invitations").
	Description("Team member invitation issuance, acceptance and revocation.").
	Core().
	Requires(
		pluginkit.Capability(plugincaps.CapAuthorization),
		pluginkit.Capability(plugincaps.CapUserWrite),
		pluginkit.Capability(plugincaps.CapSystemLookup),
	).
	PermSet("invitation", "view", "create", "delete").
	Routes("/companies/{companyId}/invitations").
	Functions("acceptInvitation", "validateInvitationToken").
	Build()

func (m *InvitationsModule) Manifest() pluginkit.Manifest { return invitationsManifest }

var _ pluginkit.Plugin = (*InvitationsModule)(nil)
