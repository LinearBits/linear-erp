package types

import (
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const (
	EntityB2bContract = "B2bContract"
	EntityB2bTier     = "B2bTier"
)

// contractLifecycleFields change only through activateContract and
// terminateContract; generic creates and updates strip them.
var contractLifecycleFields = []string{"status", "activated_at", "terminated_at", "termination_reason"}

// archiveOnly removes a record by archiving it. A void stores the status
// 'voided', which these tables' status checks refuse.
const archiveOnly = pluginkit.FlagStandardIsolation | pluginkit.FlagArchivable

func PluginSpec() entityplugin.Spec {
	return entityplugin.Spec{
		ID:               "b2b",
		Title:            "B2B Wholesale",
		Description:      "Wholesale contracts and price tiers for business customers",
		CatalogStatus:    "promoted",
		EnabledByDefault: true,
		Entities: []entityplugin.EntitySpec{
			{
				Name:                EntityB2bContract,
				Table:               "b2b_contracts",
				PolicyFlags:         archiveOnly,
				AllowedStatuses:     []string{"draft", "active", "terminated"},
				DefaultStatus:       "draft",
				RequiredFields:      []string{"contract_number", "customer_id"},
				RestrictedFields:    contractLifecycleFields,
				AllowedFilterFields: []string{"customer_id", "tier_id", "end_date"},
				AllowedSortFields:   []string{"end_date"},
				Transitions: []pluginkit.StatusTransition{
					{From: "draft", To: "active"},
					{From: "active", To: "terminated"},
				},
			},
			{
				Name:            EntityB2bTier,
				Table:           "b2b_tiers",
				PolicyFlags:     archiveOnly,
				AllowedStatuses: []string{"active", "inactive"},
				DefaultStatus:   "active",
				RequiredFields:  []string{"tier_code"},
			},
		},
		Permissions: []entityplugin.PermissionSpec{
			{Resource: "b2bcontract", Actions: []string{"edit"}},
		},
		Functions: []string{
			"activateContract",
			"terminateContract",
		},
	}
}
