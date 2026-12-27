package service

import (
	"cmp"
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/bookings/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/bookingsettings"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/visitmail"
)

// erpBookingOrigin marks the company's own appointments. The host's personal
// scheduler and interviews share the table and send their own mail.
const erpBookingOrigin = "erp"

// CustomerMail is the desk that emails customers about their appointments.
func CustomerMail(deps pluginkit.ServiceDeps, manageURL func(context.Context, map[string]any) (string, error)) visitmail.Desk {
	return visitmail.Desk{
		Deps: deps, Entity: types.EntityAppointment, Noun: "appointment", ManageURL: manageURL,
		On:      func(s bookingsettings.Settings) bool { return s.AppointmentEmails },
		TextsOn: func(s bookingsettings.Settings) bool { return s.AppointmentTexts },
		Read: func(ctx context.Context, row map[string]any) (visitmail.Visit, error) {
			v := visitmail.Visit{
				Title: "Appointment",
				Name:  conv.AsString(row["invitee_name"]), Email: conv.AsString(row["invitee_email"]),
				CustomerID: strings.TrimSpace(conv.AsString(row["customer_id"])),
				Phone:      cmp.Or(strings.TrimSpace(conv.AsString(row["invitee_phone"])), strings.TrimSpace(conv.AsString(row["contact_phone"]))),
			}
			start, err := parseAppointmentTime(row, "appointment_start")
			if err != nil || start == nil {
				return v, err
			}
			v.Start = *start
			minutes := 30
			if id := strings.TrimSpace(conv.AsString(row["service_id"])); id != "" {
				svc, err := deps.CRUD.Get(ctx, types.EntityBookingService, id)
				if err != nil && !apperr.IsNotFound(err) {
					return v, err
				}
				if name := strings.TrimSpace(conv.AsString(svc["name"])); name != "" {
					v.Title = name
				}
				if n := conv.ToInt(svc["duration_minutes"]); n > 0 {
					minutes = n
				}
			}
			// The database gives an appointment without an end its service's length.
			end, err := parseAppointmentTime(row, "appointment_end")
			if err != nil {
				return v, err
			}
			if v.End = minutesAfter(v.Start, minutes); end != nil {
				v.End = *end
			}
			if origin := strings.TrimSpace(conv.AsString(row["booking_origin"])); origin == "" || origin == erpBookingOrigin {
				status := appointmentStatusOf(row)
				v.Expected, v.Cancelled = holdsAppointmentSlot(status), status == "cancelled"
				v.Requested = status == "draft" && conv.ToBool(row["booked_online"])
			}
			return v, nil
		},
	}
}
