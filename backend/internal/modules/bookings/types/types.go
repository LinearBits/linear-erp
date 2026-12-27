package types

import (
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const (
	EntityBookingService = "BookingService"
	EntityAppointment    = "Appointment"
)

// archiveOnly removes a record by archiving it. A void stores the status
// 'voided', which these tables' status checks refuse.
const archiveOnly = pluginkit.FlagStandardIsolation | pluginkit.FlagArchivable

// PluginSpec returns the bookings entityplugin registration spec.
func PluginSpec() entityplugin.Spec {
	return entityplugin.Spec{
		ID:               "bookings",
		Title:            "Appointment Bookings",
		Description:      "Bookable services and the customer appointments made for them",
		CatalogStatus:    "promoted",
		EnabledByDefault: true,
		Entities: []entityplugin.EntitySpec{
			{
				Name:                EntityBookingService,
				Table:               "booking_services",
				PolicyFlags:         archiveOnly,
				AllowedStatuses:     []string{"active", "inactive"},
				DefaultStatus:       "active",
				RequiredFields:      []string{"name"},
				AllowedFilterFields: []string{"category"},
			},
			{
				Name:            EntityAppointment,
				Table:           "appointments",
				PolicyFlags:     archiveOnly,
				AllowedStatuses: []string{"draft", "scheduled", "confirmed", "completed", "cancelled", "no_show"},
				DefaultStatus:   "scheduled",
				RequiredFields:  []string{"appointment_start"},
				// The calendar loads a date range, so appointment_start must be a filter.
				AllowedFilterFields: []string{
					"customer_id", "service_id", "staff_id", "appointment_start", "invoice_id", "sale_id", "cancellation_status",
				},
				// The sale or invoice that billed the booking is set by billing only.
				// A visitor's request id and link belong to the booking page.
				RestrictedFields: []string{"invoice_id", "sale_id", "billed_at", "booked_online", "online_request_id", "manage_token",
					// What the company's cancellation rule asks, and how it was settled.
					"cancellation_status", "cancellation_fee", "cancellation_refund_percent",
					"cancellation_settled_by", "cancellation_document_id", "cancellation_note"},
				AllowedSortFields: []string{"appointment_start", "appointment_end"},
				Transitions: []pluginkit.StatusTransition{
					{From: "draft", To: "confirmed"},
					{From: "scheduled", To: "confirmed"},
					{From: "draft", To: "cancelled"},
					{From: "scheduled", To: "cancelled"},
					{From: "confirmed", To: "cancelled"},
					{From: "scheduled", To: "no_show"},
					{From: "confirmed", To: "no_show"},
					{From: "scheduled", To: "completed"},
					{From: "confirmed", To: "completed"},
				},
			},
		},
		Permissions: []entityplugin.PermissionSpec{
			{Resource: "appointment", Actions: []string{"edit"}},
			// The booking page is set up by whoever keeps the services.
			{Resource: "bookingservice", Actions: []string{"view", "edit"}},
		},
		Functions: []string{
			"confirmBooking",
			"cancelBooking",
			"cancelBookingForCustomer",
			"markNoShow",
			"completeBooking",
			"billBooking",
			"getBookingCancellation",
			"settleBookingCancellation",
			"listAppointmentMessages",
			"getBookingPage",
			"saveBookingPage",
			"replaceBookingPageLink",
		},
		// A visitor books on the company's page and, with the link in the
		// confirmation, sees and changes that booking.
		PublicRoutes: []string{"/booking-pages", "/booking-visits"},
		Provides:     []pluginkit.Capability{pluginkit.Capability(plugincaps.CapBookingBilling)},
		Requires:     []pluginkit.Capability{plugincaps.CapAuthorization},
		// The booking page offers no times on company holidays. Sales gives back
		// what a cancelled booking was billed. Inventory chooses the units of a
		// service sold as a tracked product.
		Uses: []pluginkit.Capability{plugincaps.CapHRCalendar, plugincaps.CapBookingRefunds, plugincaps.CapInventoryStock},
	}
}
