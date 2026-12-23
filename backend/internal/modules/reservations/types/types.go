package types

import (
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const (
	EntityReservation = "Reservation"
	EntityTableLayout = "TableLayout"
)

// archiveOnly removes a record by archiving it: its statuses have no
// voided, so a void would store a status the entity does not have.
const archiveOnly = pluginkit.FlagStandardIsolation | pluginkit.FlagArchivable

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
					"table_layout_id", "reservation_time", "customer_id",
				},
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
		},
	}
}
