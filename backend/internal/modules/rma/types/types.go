package types

import (
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const (
	EntityRmaRequest = "RmaRequest"
	EntityRmaItem    = "RmaItem"
)

// Statuses are the statuses stored for an RMA request. The database check
// allows the same set.
var Statuses = []string{StatusDraft, StatusSubmitted, StatusApproved, StatusRejected, StatusReceived, StatusClosed}

const (
	StatusDraft     = "draft"
	StatusSubmitted = "submitted"
	StatusApproved  = "approved"
	StatusRejected  = "rejected"
	// StatusReceived is a request whose goods arrived, in part or in full.
	StatusReceived = "received"
	// StatusClosed is a request that was settled, or ended without it.
	StatusClosed = "closed"
)

// ResolutionNone is a request closed with nothing given back.
const ResolutionNone = "none"

// ResultFields are what settling or closing a request writes on it. Reopening
// clears them.
var ResultFields = []string{
	"resolution", "restocking_fee_percent", "restocking_fee", "credited_total",
	"return_id", "return_number", "credit_note_id", "credit_note_number",
	"refund_payment_id", "refund_payment_number", "replacement_order_id", "replacement_order_number",
	"closed_at", "closed_by_id", "close_reason",
}

// lifecycleFields are written only by the functions of this module; generic
// creates and updates strip them.
var lifecycleFields = append([]string{
	"status", "submitted_at", "approved_at", "approved_by_id", "rejected_at", "rejection_reason",
	"sale_id", "invoice_id", "source_number", "currency", "received_at", "received_by_id",
}, ResultFields...)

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
		Permissions:      []entityplugin.PermissionSpec{{Resource: "rmarequest", Actions: []string{"view", "create", "edit"}}},
		Entities: []entityplugin.EntitySpec{
			{
				Name:                EntityRmaRequest,
				Table:               "rma_requests",
				PolicyFlags:         archiveOnly,
				AllowedStatuses:     Statuses,
				DefaultStatus:       "draft",
				RequiredFields:      []string{"reason"},
				RestrictedFields:    lifecycleFields,
				AllowedFilterFields: []string{"customer_id", "sale_id", "invoice_id"},
				Transitions: []pluginkit.StatusTransition{
					{From: "draft", To: "submitted"},
					{From: "submitted", To: "approved"},
					{From: "submitted", To: "rejected"},
					{From: "approved", To: "received"},
					{From: "approved", To: "closed"},
					{From: "received", To: "closed"},
					{From: "received", To: "approved"},
					{From: "closed", To: "received"},
					{From: "closed", To: "approved"},
				},
			},
			{
				Name:                EntityRmaItem,
				Table:               "rma_items",
				PolicyFlags:         archiveOnly,
				RestrictedFields:    []string{"source_line", "received_quantity", "received"},
				AllowedFilterFields: []string{"rma_request_id", "product_id"},
			},
		},
		Functions: []string{
			"submitRmaRequest",
			"approveRmaRequest",
			"rejectRmaRequest",
			"getRmaSource",
			"createRmaFromDocument",
			"linkRmaDocument",
			"receiveRmaRequest",
			"settleRmaRequest",
			"closeRmaRequest",
			"reopenRmaRequest",
		},
		// A request is settled by the sales app, and what cannot be sold again
		// leaves stock in the inventory app; without them it is only approved.
		Uses: []pluginkit.Capability{plugincaps.CapReturnSettlement, plugincaps.CapInventoryStock, plugincaps.CapAuthorization},
	}
}
