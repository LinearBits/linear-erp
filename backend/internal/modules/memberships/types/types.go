package types

import (
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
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
				// A customer's membership, a tier's members.
				AllowedFilterFields: []string{"customer_id", "membership_tier_id"},
				Transitions: []pluginkit.StatusTransition{
					{From: "pending", To: "active"},
					{From: "inactive", To: "active"},
					{From: "suspended", To: "active"},
					{From: "active", To: "suspended"},
				},
			},
		},
		Permissions: []entityplugin.PermissionSpec{
			{Resource: "member", Actions: []string{"edit"}},
		},
		Functions: []string{
			"activateMembership",
			"suspendMembership",
		},
	}
}
