package service

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/bookings/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

var bookingServiceStatuses = []string{"active", "inactive"}
var appointmentStatuses = []string{"draft", "scheduled", "confirmed", "completed", "cancelled", "no_show"}

var bookingServiceRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "name", Message: "booking service name is required"},
}
var appointmentRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "appointment_start", Message: "appointment_start is required"},
}

func NormalizeBookingServiceCreate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, bookingServiceRequiredStrings, false); err != nil {
		return err
	}
	if err := entityplugin.NormalizePositiveInt(data, "duration_minutes", 30, true); err != nil {
		return err
	}
	if err := entityplugin.NormalizeNonNegativeFloat(data, "price"); err != nil {
		return err
	}
	if err := entityplugin.NormalizePositiveInt(data, "capacity", 1, true); err != nil {
		return err
	}
	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: bookingServiceStatuses, Default: "active", Message: "invalid booking status"}, false)
}

func NormalizeBookingServiceUpdate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, bookingServiceRequiredStrings, true); err != nil {
		return err
	}
	if err := entityplugin.NormalizePositiveInt(data, "duration_minutes", 0, false); err != nil {
		return err
	}
	if err := entityplugin.NormalizePositiveInt(data, "capacity", 0, false); err != nil {
		return err
	}
	if err := entityplugin.NormalizeNonNegativeFloat(data, "price"); err != nil {
		return err
	}
	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: bookingServiceStatuses, Default: "", Message: "invalid booking status"}, true)
}

func NormalizeAppointmentCreate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, appointmentRequiredStrings, false); err != nil {
		return err
	}
	if err := normalizeAppointmentWindow(data); err != nil {
		return err
	}
	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: appointmentStatuses, Default: "scheduled", Message: "invalid booking status"}, false)
}

func NormalizeAppointmentUpdate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, appointmentRequiredStrings, true); err != nil {
		return err
	}
	if err := normalizeAppointmentWindow(data); err != nil {
		return err
	}
	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: appointmentStatuses, Default: "", Message: "invalid booking status"}, true)
}

// normalizeAppointmentWindow checks the times present in data. A blank end is
// stored as NULL so the database derives it from the booking service's
// duration.
func normalizeAppointmentWindow(data map[string]any) error {
	start, err := parseAppointmentTime(data, "appointment_start")
	if err != nil {
		return err
	}
	end, err := parseAppointmentTime(data, "appointment_end")
	if err != nil {
		return err
	}
	if _, ok := data["appointment_end"]; ok && end == nil {
		data["appointment_end"] = nil
	}
	return checkAppointmentOrder(start, end)
}

func checkAppointmentOrder(start, end *time.Time) error {
	if start != nil && end != nil && !end.After(*start) {
		return apperr.Validation("appointment_end must be after appointment_start")
	}
	return nil
}

// appointmentGrace tolerates clock skew and walk-ins: a booking may start up
// to this long ago, and a no-show may be recorded this long after the start.
const appointmentGrace = 15 * time.Minute

// Statuses that still hold a future slot; a new appointment in one of them
// cannot start in the past.
var upcomingAppointmentStatuses = map[string]bool{"draft": true, "scheduled": true, "confirmed": true}

// ValidateAppointmentCreate runs after normalization on the full create
// document. appointment_end, when omitted, is derived from the booking
// service's duration by the database slot guard.
func (s *Service) ValidateAppointmentCreate(ctx context.Context, data map[string]any) error {
	if err := refuseGenericAppointmentStatus(appointmentStatusOf(data), ""); err != nil {
		return err
	}
	start, err := parseAppointmentTime(data, "appointment_start")
	if err != nil || start == nil {
		return err
	}
	now := s.deps.Now(ctx)
	status := appointmentStatusOf(data)
	if upcomingAppointmentStatuses[status] && startsInPast(*start, now) {
		return apperr.Validation("appointment_start cannot be in the past")
	}
	if status == "completed" && start.After(now) {
		return apperr.Validation("an appointment can only be completed after it starts")
	}
	if holdsAppointmentSlot(status) {
		return s.requireActiveBookingService(ctx, data)
	}
	return nil
}

// ValidateAppointmentUpdate runs on the merged (stored + patch) document. A
// start may only be moved into the past by a record that no longer holds a
// slot (completed, cancelled, no-show), so notes on a past booking stay
// editable.
func (s *Service) ValidateAppointmentUpdate(ctx context.Context, id string, data map[string]any) error {
	start, err := parseAppointmentTime(data, "appointment_start")
	if err != nil {
		return err
	}
	end, err := parseAppointmentTime(data, "appointment_end")
	if err != nil {
		return err
	}
	if err := checkAppointmentOrder(start, end); err != nil {
		return err
	}
	var before map[string]any
	if strings.TrimSpace(id) != "" {
		before, err = s.deps.CRUD.Get(ctx, types.EntityAppointment, id)
		if err != nil {
			return err
		}
	}
	status, previousStatus := appointmentStatusOf(data), appointmentStatusOf(before)
	if !crud.IsLifecyclePersist(ctx) {
		if err := refuseGenericAppointmentStatus(status, previousStatus); err != nil {
			return err
		}
	}
	now := s.deps.Now(ctx)
	beforeStart, _ := parseAppointmentTime(before, "appointment_start")
	startMoved := !sameAppointmentTime(beforeStart, start)
	if start != nil && upcomingAppointmentStatuses[status] && startsInPast(*start, now) && startMoved {
		return apperr.Validation("appointment_start cannot be in the past")
	}
	if status == "completed" && start != nil && start.After(now) && (previousStatus != status || startMoved) {
		return apperr.Validation("an appointment can only be completed after it starts")
	}
	if err := checkNoShowTiming(data, start, now); err != nil {
		return err
	}
	// However it is completed (completeBooking, a plain save, a workflow), a
	// priced booking nobody billed is billed on an invoice in this write.
	if status == "completed" && previousStatus != "completed" {
		if err := s.billBooking(ctx, data, plugincaps.UnitPick{}); err != nil {
			return err
		}
	}
	if holdsAppointmentSlot(status) {
		beforeEnd, _ := parseAppointmentTime(before, "appointment_end")
		if !holdsAppointmentSlot(previousStatus) || startMoved || !sameAppointmentTime(beforeEnd, end) ||
			conv.AsString(before["staff_id"]) != conv.AsString(data["staff_id"]) ||
			conv.AsString(before["service_id"]) != conv.AsString(data["service_id"]) {
			return s.requireActiveBookingService(ctx, data)
		}
	}
	return nil
}

func sameAppointmentTime(before, next *time.Time) bool {
	if before == nil || next == nil {
		return before == next
	}
	return before.Equal(*next)
}

func holdsAppointmentSlot(status string) bool {
	return status == "scheduled" || status == "confirmed"
}

func (s *Service) requireActiveBookingService(ctx context.Context, data map[string]any) error {
	id := strings.TrimSpace(conv.AsString(data["service_id"]))
	if id == "" {
		return nil
	}
	rows, _, err := s.deps.CRUD.ListForUpdate(ctx, types.EntityBookingService, map[string]any{"id": id}, 1, 0)
	if err != nil {
		return err
	}
	if len(rows) == 0 || conv.ToBool(rows[0]["archived"]) || conv.ToBool(rows[0]["voided"]) ||
		!strings.EqualFold(conv.AsString(rows[0]["status"]), "active") {
		return apperr.Validation("choose an active booking service")
	}
	return nil
}

// Statuses a generic save may set. Confirm, cancel, and no-show stay on
// confirmBooking, cancelBooking, and markNoShow.
var genericAppointmentStatuses = map[string]bool{"draft": true, "scheduled": true, "completed": true}

// closedAppointmentStatuses are final: the visit happened, was called off, or
// was missed. A plain save cannot reopen one (a completed appointment set back
// to scheduled would hold its slot again and could be cancelled or marked
// no-show after the fact).
var closedAppointmentStatuses = map[string]bool{"completed": true, "cancelled": true, "no_show": true}

func refuseGenericAppointmentStatus(next, stored string) error {
	if next == "" || next == stored {
		return nil
	}
	if closedAppointmentStatuses[stored] {
		return apperr.Validation("a " + strings.ReplaceAll(stored, "_", "-") + " appointment keeps its status; book a new appointment instead")
	}
	if genericAppointmentStatuses[next] {
		return nil
	}
	return apperr.Validation("confirm, cancel, and no-show go through the booking actions")
}

func startsInPast(start, now time.Time) bool {
	return start.Before(now.Add(-appointmentGrace))
}

func appointmentStatusOf(data map[string]any) string {
	return strings.ToLower(strings.TrimSpace(conv.AsString(data["status"])))
}

func checkNoShowTiming(data map[string]any, start *time.Time, now time.Time) error {
	if appointmentStatusOf(data) != "no_show" {
		return nil
	}
	if start == nil {
		return apperr.Validation("appointment_start is required to mark an appointment no-show")
	}
	if now.Before(start.Add(appointmentGrace)) {
		return apperr.Validation("an appointment can only be marked no-show after its start time has passed")
	}
	return nil
}

// parseAppointmentTime reads an RFC 3339 date-time with an explicit offset
// (what the form's datetime-local field and the database both produce).
func parseAppointmentTime(data map[string]any, field string) (*time.Time, error) {
	switch v := data[field].(type) {
	case nil:
		return nil, nil
	case time.Time:
		if v.IsZero() {
			return nil, nil
		}
		return &v, nil
	case *time.Time:
		if v == nil || v.IsZero() {
			return nil, nil
		}
		t := *v
		return &t, nil
	case string:
		raw := strings.TrimSpace(v)
		if raw == "" {
			return nil, nil
		}
		if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
			return &t, nil
		}
	}
	return nil, apperr.Validation(field + " must be an RFC 3339 date-time with a time zone offset")
}

func minutesAfter(t time.Time, minutes int) time.Time {
	return t.Add(time.Duration(minutes) * time.Minute)
}
