package bookings

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// personalData is what a booking and the messages sent for it keep about the customer.
var personalData = []pluginkit.PersonalTable{
	{
		Table: "appointments", Of: pluginkit.PersonCustomer, Label: "Bookings",
		Names: []string{"invitee_name"},
		Clear: []string{"description", "contact_phone", "invitee_email", "invitee_phone", "invitee_notes", "cancellation_reason", "cancellation_note", "manage_token"},
		Set:   map[string]string{"invitee_timezone": "'UTC'"},
		Blockers: []pluginkit.PersonalBlocker{
			{Where: "t.appointment_start > now() AND t.status IN ('draft', 'scheduled', 'confirmed') AND NOT COALESCE(t.voided, false)", Reason: "Bookings still to come: %d. Cancel them first."},
		},
	},
}
