package types

import (
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const (
	EntityReservation = "Reservation"
	EntityTableLayout = "TableLayout"
)

// archiveOnly removes a record by archiving it: its statuses have no
// voided, so a void would store a status the entity does not have.
const archiveOnly = pluginkit.FlagStandardIsolation | pluginkit.FlagArchivable

// ServerFields are what the seating rule and the deposit actions write; a form
// or an import never does.
var ServerFields = []string{
	"turn_minutes", "deposit_status", "deposit_amount", "deposit_payment_id",
	"deposit_move_id", "deposit_request_key", "deposit_note",
}

// PluginSpec returns the reservations entityplugin registration spec.
func PluginSpec() entityplugin.Spec {
	return entityplugin.Spec{
		ID:               "reservations",
		Title:            "Table Reservations",
		Description:      "Table layouts and the reservations booked against them",
		CatalogStatus:    "promoted",
		EnabledByDefault: true,
		Entities: []entityplugin.EntitySpec{
			{
				Name:            EntityReservation,
				Table:           "reservations",
				PolicyFlags:     archiveOnly,
				AllowedStatuses: []string{"pending", "draft", "scheduled", "confirmed", "completed", "cancelled", "no_show"},
				DefaultStatus:   "scheduled",
				RequiredFields:  []string{"reservation_time"},
				AllowedFilterFields: []string{
					"table_layout_id", "reservation_time", "customer_id", "deposit_status",
				},
				AllowedSortFields: []string{"reservation_time"},
				RestrictedFields:  ServerFields,
				Transitions: []pluginkit.StatusTransition{
					{From: "pending", To: "confirmed"},
					{From: "draft", To: "confirmed"},
					{From: "scheduled", To: "confirmed"},
					{From: "pending", To: "cancelled"},
					{From: "draft", To: "cancelled"},
					{From: "scheduled", To: "cancelled"},
					{From: "confirmed", To: "cancelled"},
					{From: "scheduled", To: "no_show"},
					{From: "confirmed", To: "no_show"},
				},
			},
			{Name: EntityTableLayout, Table: "table_layouts", PolicyFlags: archiveOnly, RequiredFields: []string{"name"}},
		},
		Functions: []string{
			"confirmReservation",
			"cancelReservation",
			"markReservationNoShow",
			"listReservationMessages",
			"getReservationDeposit",
			"takeReservationDeposit",
			"settleReservationDeposit",
			"waiveReservationDeposit",
			"undoReservationDeposit",
		},
		// Sales takes, returns and books a guest's deposit.
		Requires: []pluginkit.Capability{plugincaps.CapAuthorization},
		Uses:     []pluginkit.Capability{plugincaps.CapVisitDeposits},
	}
}
