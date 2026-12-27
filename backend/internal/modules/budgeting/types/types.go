package types

import (
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const (
	// EntityBudgetLine is owned by this plugin; the Budget entity (the header
	// grouping lines for a fiscal year) is registered by the finance module.
	EntityBudgetLine = "BudgetLine"
)

// archiveOnly removes a record by archiving it. A void stores the status
// 'voided', which these tables' status checks refuse.
const archiveOnly = pluginkit.FlagStandardIsolation | pluginkit.FlagArchivable

func PluginSpec() entityplugin.Spec {
	return entityplugin.Spec{
		ID:               "budgeting",
		Title:            "Budget Planning",
		Description:      "Budget lines per account and period, checked against actual spend",
		CatalogStatus:    "production",
		MountAtRoot:      true,
		EnabledByDefault: true,
		Provides:         []pluginkit.Capability{pluginkit.Capability(plugincaps.CapBudgeting)},
		// Open purchase orders (purchasing) and their products' inventory
		// accounts (catalog) count as committed spend.
		Uses: []pluginkit.Capability{
			pluginkit.Capability(plugincaps.CapPurchasingCommitments),
			pluginkit.Capability(plugincaps.CapCatalogProductReads),
			// Whoever may approve budgets may go on past one.
			pluginkit.Capability(plugincaps.CapAuthorization),
		},
		Entities: []entityplugin.EntitySpec{
			{
				Name:            EntityBudgetLine,
				Table:           "budget_lines",
				PolicyFlags:     archiveOnly,
				AllowedStatuses: []string{"draft", "approved", "locked"},
				DefaultStatus:   "draft",
				RequiredFields:  []string{"name", "budget_id", "account_id", "amount", "period_start", "period_end"},
				// The planner reads one budget's lines; the ledger view, one account's.
				AllowedFilterFields: []string{"budget_id", "account_id"},
				Transitions: []pluginkit.StatusTransition{
					{From: "draft", To: "approved"},
					{From: "approved", To: "locked"},
				},
			},
		},
		// The budget header (Budget) is finance's entity; its approval
		// actions live here with the rest of the budget lifecycle.
		Permissions: []entityplugin.PermissionSpec{
			{Resource: "budgetline", Actions: []string{"approve"}},
			{Resource: "budget", Actions: []string{"approve"}},
		},
		Functions: []string{
			"approveBudget",
			"closeBudget",
			"approveBudgetLine",
			"lockBudgetLine",
		},
	}
}
