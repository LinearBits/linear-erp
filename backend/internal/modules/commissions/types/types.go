package types

import (
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const (
	EntityCommissionRule  = "CommissionRule"
	EntityCommissionEntry = "CommissionEntry"
)

// CommissionEntry.entry_type values. Only "sale" rows are unique per
// (sale, employee); clawbacks reference the sale entry they reverse.
const (
	EntryTypeSale           = "sale"
	EntryTypeManual         = "manual"
	EntryTypeVoidClawback   = "void_clawback"
	EntryTypeReturnClawback = "return_clawback"
)

// PluginSpec returns the commissions entityplugin registration spec.
func PluginSpec() entityplugin.Spec {
	return entityplugin.Spec{
		ID:               "commissions",
		Title:            "Sales Commissions",
		Description:      "Commission rules and the commission entries they earn on sales",
		Requires:         []pluginkit.Capability{plugincaps.CapAuthorization},
		Uses:             []pluginkit.Capability{plugincaps.CapFinancePost},
		EnabledByDefault: true,
		Entities: []entityplugin.EntitySpec{
			{
				Name:  EntityCommissionRule,
				Table: "commission_rules",
				// A rule is retired by archiving: it has no voided status.
				PolicyFlags:     pluginkit.FlagStandardIsolation | pluginkit.FlagArchivable,
				AllowedStatuses: []string{"draft", "active", "inactive"},
				DefaultStatus:   "draft",
				RequiredFields:  []string{"name"},
			},
			{
				Name:                EntityCommissionEntry,
				Table:               "commission_entries",
				AllowedStatuses:     []string{"pending", "approved", "paid", "voided"},
				DefaultStatus:       "pending",
				RequiredFields:      []string{"employee_id", "commission_amount"},
				AllowedFilterFields: []string{"employee_id", "sale_id", "commission_rule_id"},
				Transitions: []pluginkit.StatusTransition{
					{From: "pending", To: "approved"},
					{From: "pending", To: "voided"},
					{From: "approved", To: "paid"},
					{From: "approved", To: "voided"},
				},
			},
		},
		Permissions: []entityplugin.PermissionSpec{
			{Resource: "commission_entries", Actions: []string{"create", "edit"}},
		},
		Functions: []string{"calculateCommission", "approveCommissionEntries", "markCommissionEntriesPaid", "voidCommissionEntries"},
	}
}
