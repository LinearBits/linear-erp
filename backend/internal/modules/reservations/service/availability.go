package service

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// reservationSlot is how long a booking occupies its table: two bookings for
// the same table layout conflict when their times are closer than this.
const reservationSlot = 2 * time.Hour

var reservationHoldingStatuses = []string{"pending", "draft", "scheduled", "confirmed"}

// reservationOccupyingStatuses are the bookings counted against a table: a
// seated party (completed) still sits at its table for the rest of its slot,
// so seating one does not free the table for the next booking.
var reservationOccupyingStatuses = append(slices.Clone(reservationHoldingStatuses), "completed")

func reservationHoldsTable(status string) bool {
	status = strings.ToLower(strings.TrimSpace(status))
	if status == "" {
		return true
	}
	for _, s := range reservationHoldingStatuses {
		if s == status {
			return true
		}
	}
	return false
}

// checkTableAvailability rejects a booking whose party does not fit the
// table layout's seat capacity, or whose table layout is already fully booked
// (table_count tables, at least one) within the booking slot.
func (s *Service) checkTableAvailability(ctx context.Context, id string, data map[string]any) error {
	if data == nil {
		return nil
	}
	tableID := strings.TrimSpace(conv.AsString(data["table_layout_id"]))
	if tableID == "" || !reservationHoldsTable(conv.AsString(data["status"])) {
		return nil
	}
	port := s.deps.CRUD
	// Locking the table layout serialises concurrent bookings of the same
	// table inside their write transactions, so two cannot both pass the
	// overlap count below.
	locked, _, err := port.ListForUpdate(ctx, "TableLayout", map[string]any{"id": tableID}, 1, 0)
	if err != nil && !apperr.IsNotFound(err) {
		return err
	}
	if len(locked) == 0 {
		return apperr.Validation("table_layout_id does not exist")
	}
	table := locked[0]
	if status := strings.TrimSpace(conv.AsString(table["status"])); strings.EqualFold(status, "inactive") ||
		conv.ToBool(table["archived"]) || conv.ToBool(table["voided"]) {
		return apperr.Validation("choose an active table layout")
	}
	partySize := conv.ToFloat64(data["party_size"])
	if seats := conv.ToFloat64(table["seat_capacity"]); seats > 0 && partySize > seats {
		return apperr.Validation(fmt.Sprintf("party of %d exceeds the table's %d seats", int(partySize), int(seats)))
	}

	at, ok := reservationTime(data["reservation_time"])
	if !ok {
		return nil
	}
	filters := map[string]any{
		"table_layout_id":  tableID,
		"status":           map[string]any{"$in": reservationOccupyingStatuses},
		"reservation_time": map[string]any{"$gt": at.Add(-reservationSlot), "$lt": at.Add(reservationSlot)},
	}
	if scope := tenant.FromContext(ctx); scope.CompanyID != "" {
		filters["company_id"] = scope.CompanyID
	}
	rows, err := pagination.ScanCapped(0, func(limit, offset int32) ([]map[string]any, error) {
		return port.ListData(ctx, "Reservation", filters, limit, offset)
	})
	if err != nil {
		return err
	}
	starts := make([]time.Time, 0, len(rows))
	for _, row := range rows {
		if conv.AsString(row["id"]) == id {
			continue
		}
		other, ok := reservationTime(row["reservation_time"])
		if ok {
			if gap := other.Sub(at); gap >= reservationSlot || gap <= -reservationSlot {
				continue
			}
		} else {
			other = at
		}
		starts = append(starts, other)
	}
	tables := max(1, int(conv.ToFloat64(table["table_count"])))
	slices.SortFunc(starts, time.Time.Compare)
	firstActive := 0
	for i, start := range starts {
		for !starts[firstActive].Add(reservationSlot).After(start) {
			firstActive++
		}
		if i-firstActive+1 >= tables {
			return apperr.Conflict("the table is already booked around that time")
		}
	}
	return nil
}

func reservationTime(v any) (time.Time, bool) {
	switch t := v.(type) {
	case time.Time:
		return t, !t.IsZero()
	case *time.Time:
		if t != nil {
			return *t, !t.IsZero()
		}
	case string:
		s := strings.TrimSpace(t)
		for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04", "2006-01-02 15:04:05"} {
			if parsed, err := time.Parse(layout, s); err == nil {
				return parsed, true
			}
		}
	}
	return time.Time{}, false
}

// BeforeCreateReservation / BeforeUpdateReservation run the availability check
// on every persisted write (imports and the entity service included).
func (s *Service) BeforeCreateReservation(ctx context.Context, data map[string]any) error {
	if err := s.validateReservationCompletion(ctx, data); err != nil {
		return err
	}
	return s.checkTableAvailability(ctx, conv.AsString(data["id"]), data)
}

// An update is checked as the stored booking with the patch applied, so moving
// a booking's time or party size is checked against its table too. data is
// already that merged booking (and an edit form sends every field back), so
// only a slot field whose value changes is a new claim on the table: a note on
// a booking whose table has since shrunk still saves.
func (s *Service) BeforeUpdateReservation(ctx context.Context, id string, data map[string]any) error {
	if data == nil {
		return nil
	}
	stored, err := s.deps.CRUD.Get(ctx, "Reservation", id)
	if err != nil {
		return err
	}
	if !crud.IsLifecyclePersist(ctx) {
		if err := refuseGenericReservationStatus(data, stored); err != nil {
			return err
		}
	}
	changed := false
	for _, f := range []string{"table_layout_id", "reservation_time", "party_size", "status"} {
		if v, ok := data[f]; ok && !sameSlotValue(v, stored[f]) {
			changed = true
		}
	}
	if !changed {
		return nil
	}
	merged := make(map[string]any, len(stored)+len(data))
	for k, v := range stored {
		merged[k] = v
	}
	for k, v := range data {
		merged[k] = v
	}
	if !sameSlotValue(stored["status"], merged["status"]) || !sameSlotValue(stored["reservation_time"], merged["reservation_time"]) {
		if err := s.validateReservationCompletion(ctx, merged); err != nil {
			return err
		}
	}
	// Seating a waiting party gives it its table and completes it in one save.
	// Recording a completion makes no claim of its own, so the table is checked
	// as the booking stood: the party must fit a table that is free there.
	if strings.EqualFold(strings.TrimSpace(conv.AsString(merged["status"])), "completed") &&
		reservationHoldsTable(conv.AsString(stored["status"])) &&
		!sameSlotValue(stored["table_layout_id"], merged["table_layout_id"]) {
		seated := maps.Clone(merged)
		seated["status"] = stored["status"]
		return s.checkTableAvailability(ctx, id, seated)
	}
	return s.checkTableAvailability(ctx, id, merged)
}

// AfterReservationLifecycle checks a restored booking that has not ended
// against its table: while it was archived the availability check skipped
// it, so its slot may have been booked since.
func (s *Service) AfterReservationLifecycle(ctx context.Context, id, action string, row map[string]any) error {
	if action != crud.LifecycleRestore {
		return nil
	}
	if at, ok := reservationTime(row["reservation_time"]); ok && !at.Add(reservationSlot).After(s.deps.Now(ctx)) {
		return nil
	}
	return s.checkTableAvailability(ctx, id, row)
}

func (s *Service) validateReservationCompletion(ctx context.Context, data map[string]any) error {
	if strings.EqualFold(strings.TrimSpace(conv.AsString(data["status"])), "completed") {
		at, ok := reservationTime(data["reservation_time"])
		if !ok || s.deps.Now(ctx).Before(at) {
			return apperr.Validation("a reservation can only be completed after it starts")
		}
	}
	return nil
}

// sameSlotValue compares a submitted slot field with the stored one: times by
// instant, everything else as written.
func sameSlotValue(a, b any) bool {
	if at, ok := reservationTime(a); ok {
		if bt, ok := reservationTime(b); ok {
			return at.Equal(bt)
		}
	}
	return fmt.Sprint(a) == fmt.Sprint(b)
}

// refuseGenericReservationStatus keeps confirm, cancel, and no-show on their
// functions. A save may keep the stored status or set pending, draft,
// scheduled, or completed.
func refuseGenericReservationStatus(data, stored map[string]any) error {
	raw, ok := data["status"]
	if !ok || raw == nil {
		return nil
	}
	next := strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
	current := ""
	if stored != nil {
		current = strings.ToLower(strings.TrimSpace(conv.AsString(stored["status"])))
	}
	if next == "" || next == current {
		return nil
	}
	// Completed, cancelled and no-show are final: a plain save cannot reopen
	// the reservation (it would claim its table again after the fact).
	switch current {
	case "completed", "cancelled", "no_show":
		return apperr.Validation("a " + strings.ReplaceAll(current, "_", "-") + " reservation keeps its status; make a new reservation instead")
	}
	switch next {
	case "pending", "draft", "scheduled", "completed":
		return nil
	default:
		return apperr.Validation("confirm, cancel, and no-show go through the reservation actions")
	}
}
