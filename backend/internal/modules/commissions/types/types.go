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

// What an invoice earns commission by (CommissionRule.earn_on, and the entry's
// own): being issued, or being paid in full. A rule without one leaves invoices
// out.
const (
	EarnOnIssued = "issued"
	EarnOnPaid   = "paid"
)

// CommissionEntry.entry_type values. Only "sale" rows are unique per
// (sale, employee); clawbacks reference the entry they take back: a return
// clawback a sale's, a credit clawback an invoice's.
const (
	EntryTypeSale           = "sale"
	EntryTypeManual         = "manual"
	EntryTypeVoidClawback   = "void_clawback"
	EntryTypeReturnClawback = "return_clawback"
	EntryTypeInvoice        = "invoice"
	EntryTypeCreditClawback = "credit_clawback"
)

// PluginSpec returns the commissions entityplugin registration spec.
func PluginSpec() entityplugin.Spec {
	return entityplugin.Spec{
		ID:          "commissions",
		Title:       "Sales Commissions",
		Description: "Commission rules and the commission entries they earn on sales and invoices",
		Requires:    []pluginkit.Capability{plugincaps.CapAuthorization},
		// commissions.payroll lets a payroll run pay approved commission.
		Provides: []pluginkit.Capability{plugincaps.CapCommissionPayroll},
		// The till is where a commission paid in cash comes out of.
		Uses:             []pluginkit.Capability{plugincaps.CapFinancePost, plugincaps.CapPOSSessionOps},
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
				AllowedFilterFields: []string{"employee_id", "sale_id", "invoice_id", "commission_rule_id", "payroll_item_id"},
				Transitions: []pluginkit.StatusTransition{
					{From: "pending", To: "approved"},
					{From: "pending", To: "voided"},
					{From: "approved", To: "paid"},
					{From: "approved", To: "voided"},
				},
			},
		},
		Permissions: []entityplugin.PermissionSpec{
			{Resource: "commission_entries", Actions: []string{"view", "create", "edit"}},
		},
		Functions: []string{"calculateCommission", "getCommissionPayout", "approveCommissionEntries", "markCommissionEntriesPaid", "voidCommissionEntries"},
	}
}
