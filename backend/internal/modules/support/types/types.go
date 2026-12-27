package types

import (
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const (
	EntitySupportCase    = "SupportCase"
	EntitySupportArticle = "SupportArticle"
)

// Statuses are the statuses stored for a support case. The database check
// allows the same set.
var Statuses = []string{"open", "pending", "resolved", "closed"}

// Priorities are the priorities stored for a support case.
var Priorities = []string{"low", "normal", "high", "urgent"}

// lifecycleFields change only through escalateSupportCase,
// resolveSupportCase and closeSupportCase; generic creates and updates strip
// them.
var lifecycleFields = []string{"status", "resolved_at"}

// NumberField holds a support case's number, CASE-000042 from the company's
// NumberSeries: assigned on create, then fixed.
const (
	NumberField  = "case_number"
	NumberSeries = "support_case"
	NumberPrefix = "CASE"
)

// serverFields are never written by generic creates and updates: the
// lifecycle fields and the support case number.
var serverFields = append(append([]string{}, lifecycleFields...), NumberField)

// archiveOnly removes a record by archiving it. A void stores the status
// 'voided', which the case and article status checks refuse.
const archiveOnly = pluginkit.FlagStandardIsolation | pluginkit.FlagArchivable

// PluginSpec returns the support entityplugin registration spec.
func PluginSpec() entityplugin.Spec {
	return entityplugin.Spec{
		ID:               "support",
		Title:            "Customer Support",
		Description:      "Customer support cases and a library of help articles",
		CatalogStatus:    "promoted",
		EnabledByDefault: false,
		Requires:         []pluginkit.Capability{plugincaps.CapAuthorization},
		Permissions:      []entityplugin.PermissionSpec{{Resource: "supportcase", Actions: []string{"edit"}}},
		Entities: []entityplugin.EntitySpec{
			{
				Name:             EntitySupportCase,
				Table:            "support_cases",
				PolicyFlags:      archiveOnly,
				AllowedStatuses:  Statuses,
				DefaultStatus:    "open",
				RequiredFields:   []string{"subject"},
				RestrictedFields: serverFields,
				// A customer's cases, an agent's queue, the urgent ones.
				AllowedFilterFields: []string{"customer_id", "assigned_to_id", "priority"},
				Transitions: []pluginkit.StatusTransition{
					{From: "open", To: "pending"},
					{From: "open", To: "resolved"},
					{From: "pending", To: "resolved"},
					{From: "open", To: "closed"},
					{From: "pending", To: "closed"},
					{From: "resolved", To: "closed"},
				},
			},
			{Name: EntitySupportArticle, Table: "support_articles", PolicyFlags: archiveOnly, AllowedFilterFields: []string{"category"}},
		},
		Functions: []string{
			"escalateSupportCase",
			"resolveSupportCase",
			"closeSupportCase",
		},
	}
}
