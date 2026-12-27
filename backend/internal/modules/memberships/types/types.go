package types

import (
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const (
	EntityMembershipTier = "MembershipTier"
	EntityMember         = "Member"
)

// archiveOnly removes a record by archiving it. A void stores the status
// 'voided', which these tables' status checks refuse.
const archiveOnly = pluginkit.FlagStandardIsolation | pluginkit.FlagArchivable

// PluginSpec returns the memberships entityplugin registration spec.
func PluginSpec() entityplugin.Spec {
	return entityplugin.Spec{
		ID:               "memberships",
		Title:            "Member Management",
		Description:      "Membership tiers and the customers enrolled in them",
		CatalogStatus:    "promoted",
		EnabledByDefault: true,
		Entities: []entityplugin.EntitySpec{
			{Name: EntityMembershipTier, Table: "membership_tiers", PolicyFlags: archiveOnly, RequiredFields: []string{"name"}},
			{
				Name:            EntityMember,
				Table:           "members",
				PolicyFlags:     archiveOnly,
				AllowedStatuses: []string{"pending", "active", "inactive", "suspended"},
				DefaultStatus:   "active",
				RequiredFields:  []string{"customer_id"},
				// A customer's membership, a tier's members, the ones about to end.
				AllowedFilterFields: []string{"customer_id", "membership_tier_id", "expires_at"},
				AllowedSortFields:   []string{"expires_at"},
				Transitions: []pluginkit.StatusTransition{
					{From: "pending", To: "active"},
					{From: "inactive", To: "active"},
					{From: "suspended", To: "active"},
					{From: "active", To: "suspended"},
				},
			},
		},
		Permissions: []entityplugin.PermissionSpec{
			{Resource: "member", Actions: []string{"view", "create", "edit"}},
		},
		Functions: []string{
			"activateMembership",
			"suspendMembership",
			"quoteMembership",
			"sellMembership",
			"renewMembership",
			"getMembershipPeriods",
			"moveMembersUp",
		},
		// An issued invoice starts the membership it bills; loyalty points can
		// move a member up a tier.
		Provides: []pluginkit.Capability{
			pluginkit.Capability(plugincaps.CapMembershipBilling),
			pluginkit.Capability(plugincaps.CapMembershipTiers),
		},
		Uses: []pluginkit.Capability{pluginkit.Capability(plugincaps.CapLoyaltyPoints)},
		// A tier rule of the company's own can go by what a customer spent.
		Subscribes: []string{
			"sale.created", "sale.voided", "return.completed",
			"invoice.created", "invoice.voided", "credit_note.issued", "entity.status_changed",
		},
	}
}
