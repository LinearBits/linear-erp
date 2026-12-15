package types

import (
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const (
	EntityRmaRequest = "RmaRequest"
	EntityRmaItem    = "RmaItem"
)

// Statuses are the statuses stored for an RMA request. The database check
// allows the same set.
var Statuses = []string{"draft", "submitted", "approved", "rejected"}

// lifecycleFields are written only by submitRmaRequest, approveRmaRequest and
// rejectRmaRequest; generic creates and updates strip them.
var lifecycleFields = []string{
	"status", "submitted_at", "approved_at", "approved_by_id", "rejected_at", "rejection_reason",
}

// archiveOnly removes a record by archiving it. A void stores the status
// 'voided', which these tables' status checks refuse.
const archiveOnly = pluginkit.FlagStandardIsolation | pluginkit.FlagArchivable

// PluginSpec returns the rma entityplugin registration spec.
func PluginSpec() entityplugin.Spec {
	return entityplugin.Spec{
		ID:               "rma",
		Title:            "RMA Management",
		Description:      "Return authorization requests and the items they cover",
		CatalogStatus:    "promoted",
		EnabledByDefault: true,
		Permissions:      []entityplugin.PermissionSpec{{Resource: "rmarequest", Actions: []string{"edit"}}},
		Entities: []entityplugin.EntitySpec{
			{
				Name:                EntityRmaRequest,
				Table:               "rma_requests",
				PolicyFlags:         archiveOnly,
				AllowedStatuses:     Statuses,
				DefaultStatus:       "draft",
				RequiredFields:      []string{"reason"},
				RestrictedFields:    lifecycleFields,
				AllowedFilterFields: []string{"customer_id"},
				Transitions: []pluginkit.StatusTransition{
					{From: "draft", To: "submitted"},
					{From: "submitted", To: "approved"},
					{From: "submitted", To: "rejected"},
				},
			},
			{
				Name:                EntityRmaItem,
				Table:               "rma_items",
				AllowedFilterFields: []string{"rma_request_id", "product_id"},
			},
		},
		Functions: []string{
			"submitRmaRequest",
			"approveRmaRequest",
			"rejectRmaRequest",
		},
	}
}
