package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

var activeStatuses = []string{"active", "inactive"}

var reservationStatuses = []string{"pending", "draft", "scheduled", "confirmed", "completed", "cancelled", "no_show"}

var reservationRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "reservation_time", Message: "reservation_time is required"},
}
var tableLayoutRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "name", Message: "table layout name is required"},
}

func NormalizeReservationCreate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, reservationRequiredStrings, false); err != nil {
		return err
	}
	if err := requireReservationTime(data); err != nil {
		return err
	}
	if err := entityplugin.NormalizePositiveInt(data, "party_size", 1, true); err != nil {
		return err
	}
	if err := requireReservableOnCreate(data); err != nil {
		return err
	}
	return normalizeStatus(data, reservationStatuses, "scheduled")
}

// requireReservableOnCreate rejects a reservation opened already confirmed,
// cancelled, or no-show. Those statuses are reached through confirm, cancel,
// and markReservationNoShow. completed is a direct record of a seated party.
func requireReservableOnCreate(data map[string]any) error {
	rawStatus, ok := data["status"]
	if !ok || rawStatus == nil {
		return nil
	}
	status := strings.ToLower(strings.TrimSpace(conv.AsString(rawStatus)))
	switch status {
	case "", "pending", "draft", "scheduled", "completed":
		return nil
	default:
		return apperr.Validation("reservation status must be pending, draft, scheduled, or completed on create")
	}
}

func NormalizeReservationUpdate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, reservationRequiredStrings, true); err != nil {
		return err
	}
	if err := requireReservationTime(data); err != nil {
		return err
	}
	if err := entityplugin.NormalizePositiveInt(data, "party_size", 0, false); err != nil {
		return err
	}
	return normalizeStatusUpdate(data, reservationStatuses)
}

func NormalizeTableLayoutCreate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, tableLayoutRequiredStrings, false); err != nil {
		return err
	}
	if err := normalizeNonNegativeInt(data, "table_count"); err != nil {
		return err
	}
	if err := normalizeNonNegativeInt(data, "seat_capacity"); err != nil {
		return err
	}
	return normalizeStatus(data, activeStatuses, "active")
}

func NormalizeTableLayoutUpdate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, tableLayoutRequiredStrings, true); err != nil {
		return err
	}
	if err := normalizeNonNegativeInt(data, "table_count"); err != nil {
		return err
	}
	if err := normalizeNonNegativeInt(data, "seat_capacity"); err != nil {
		return err
	}
	return normalizeStatusUpdate(data, activeStatuses)
}

func normalizeStatus(data map[string]any, allowed []string, fallback string) error {
	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: allowed, Default: fallback, Message: "invalid reservation status"}, false)
}

func normalizeStatusUpdate(data map[string]any, allowed []string) error {
	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: allowed, Default: "", Message: "invalid reservation status"}, true)
}

func normalizeNonNegativeInt(data map[string]any, field string) error {
	val, ok := data[field]
	if !ok || val == nil {
		return nil
	}
	intVal, ok := conv.AsWholeInt(val)
	if !ok {
		return apperr.Validation(field + " must be a valid integer")
	}
	if intVal < 0 {
		return apperr.Validation(field + " cannot be negative")
	}
	data[field] = intVal
	return nil
}

// requireReservationTime refuses a reservation_time the availability check
// cannot read: an unreadable time was stored as given and skipped the
// capacity and double-booking checks altogether.
func requireReservationTime(data map[string]any) error {
	raw, present := data["reservation_time"]
	if !present {
		return nil
	}
	if _, ok := reservationTime(raw); !ok {
		return apperr.Validation("reservation_time must be a date and time (for example 2026-11-01T19:00:00Z)")
	}
	return nil
}
