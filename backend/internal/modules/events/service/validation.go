package service

import (
	"context"
	"strings"
	"time"

	eventstypes "github.com/LinearBits/linear-erp/internal/modules/events/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

var eventStatusRule = entityplugin.StatusRule{
	Allowed: eventstypes.Statuses,
	Message: "invalid event status",
}

var eventRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "name", Message: "event name is required"},
	{Field: "starts_at", Message: "starts_at is required"},
}
var eventSessionRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "event_id", Message: "event_id is required"},
	{Field: "starts_at", Message: "starts_at is required"},
}

var eventOptionalStrings = []string{"ends_at", "event_code", "venue", "description", "organizer_id", "cancel_reason"}
var eventSessionOptionalStrings = []string{"ends_at", "session_code", "room", "name", "speaker_id"}

func NormalizeEventCreate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, eventRequiredStrings, false); err != nil {
		return err
	}
	normalizeOptionalStrings(data, eventOptionalStrings)
	if err := normalizeCapacity(data); err != nil {
		return err
	}
	if err := validateEventTimes(data); err != nil {
		return err
	}
	if err := requireInitialStatus(data, "draft", "event status must be draft on create; use lifecycle actions to advance"); err != nil {
		return err
	}
	rule := eventStatusRule
	rule.Default = "draft"
	return entityplugin.NormalizeStatusRule(data, rule, false)
}

func NormalizeEventUpdate(ctx context.Context, data map[string]any) error {
	if err := normalizeEventUpdateFields(ctx, data); err != nil {
		return err
	}
	// A lifecycle persist includes the new status. Generic writes have already
	// had status stripped, so accepting a known status here does not open a bypass.
	return entityplugin.NormalizeStatusRule(data, eventStatusRule, true)
}

// normalizeEventUpdateFields validates an event patch. Status is left as the
// lifecycle action set it; generic writes never reach here with status or
// cancel_reason because those fields are restricted.
func normalizeEventUpdateFields(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, eventRequiredStrings, true); err != nil {
		return err
	}
	normalizeOptionalStrings(data, eventOptionalStrings)
	if err := normalizeCapacity(data); err != nil {
		return err
	}
	return validateEventTimes(data)
}

func NormalizeEventSessionCreate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, eventSessionRequiredStrings, false); err != nil {
		return err
	}
	normalizeOptionalStrings(data, eventSessionOptionalStrings)
	if err := normalizeCapacity(data); err != nil {
		return err
	}
	if err := validateEventTimes(data); err != nil {
		return err
	}
	if err := requireInitialStatus(data, "scheduled", "event session status must be scheduled on create; use a status update to advance"); err != nil {
		return err
	}
	rule := eventStatusRule
	rule.Default = "scheduled"
	return entityplugin.NormalizeStatusRule(data, rule, false)
}

func NormalizeEventSessionUpdate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, eventSessionRequiredStrings, true); err != nil {
		return err
	}
	normalizeOptionalStrings(data, eventSessionOptionalStrings)
	if err := normalizeCapacity(data); err != nil {
		return err
	}
	if err := validateEventTimes(data); err != nil {
		return err
	}
	return entityplugin.NormalizeStatusRule(data, eventStatusRule, true)
}

func normalizeOptionalStrings(data map[string]any, fields []string) {
	for _, field := range fields {
		entityplugin.NormalizeNullableString(data, field)
	}
}

// requireInitialStatus rejects a create that names a status other than the
// one lifecycle (or a later session edit) is allowed to leave.
func requireInitialStatus(data map[string]any, initial, message string) error {
	rawStatus, ok := data["status"]
	if !ok || rawStatus == nil {
		return nil
	}
	status := strings.ToLower(strings.TrimSpace(conv.AsString(rawStatus)))
	if status != "" && status != initial {
		return apperr.Validation(message)
	}
	return nil
}

func normalizeCapacity(data map[string]any) error {
	val, ok := data["capacity"]
	if !ok || val == nil {
		return nil
	}
	iVal, okInt := conv.AsWholeInt64(val)
	if !okInt {
		return apperr.Validation("capacity must be a valid integer")
	}
	if iVal < 0 {
		return apperr.Validation("capacity cannot be negative")
	}
	data["capacity"] = iVal
	return nil
}

func ValidateEventTimesUpdate(_ context.Context, _ string, data map[string]any) error {
	return validateEventTimes(data)
}

func (s *Service) ValidateEventSessionCreate(ctx context.Context, data map[string]any) error {
	if data == nil {
		return nil
	}
	return s.requireLiveParentEvent(ctx, strings.TrimSpace(conv.AsString(data["event_id"])))
}

func (s *Service) ValidateEventSessionUpdate(ctx context.Context, id string, data map[string]any) error {
	if err := validateEventTimes(data); err != nil {
		return err
	}
	if s == nil || s.deps.CRUD == nil || data == nil {
		return nil
	}
	nextEventID := strings.TrimSpace(conv.AsString(data["event_id"]))
	if nextEventID == "" {
		return nil
	}
	stored, err := s.deps.CRUD.Get(ctx, eventstypes.EntityEventSession, id)
	if err == nil && stored != nil && strings.TrimSpace(conv.AsString(stored["event_id"])) == nextEventID {
		return nil
	}
	return s.requireLiveParentEvent(ctx, nextEventID)
}

func (s *Service) requireLiveParentEvent(ctx context.Context, eventID string) error {
	if eventID == "" {
		return apperr.Validation("event_id is required")
	}
	if s == nil || s.deps.CRUD == nil {
		return nil
	}
	event, err := s.deps.CRUD.Get(ctx, eventstypes.EntityEvent, eventID)
	if err != nil || event == nil {
		return apperr.Validation("event " + eventID + " was not found")
	}
	if conv.ToBool(event["archived"]) || conv.ToBool(event["voided"]) {
		return apperr.Validation("event " + eventID + " is archived or voided")
	}
	switch entityplugin.StatusOf(event) {
	case "cancelled", "completed":
		return apperr.Validation("sessions cannot be added to a cancelled or completed event")
	}
	return nil
}

// validateEventTimes rejects a starts_at or ends_at that is present and not a
// timestamp, and an end that falls before the start when both are in the payload.
func validateEventTimes(data map[string]any) error {
	start, hasStart, err := eventTime(data, "starts_at")
	if err != nil {
		return err
	}
	end, hasEnd, err := eventTime(data, "ends_at")
	if err != nil {
		return err
	}
	if hasStart && hasEnd && end.Before(start) {
		return apperr.Validation("ends_at must be on or after starts_at")
	}
	return nil
}

func eventTime(data map[string]any, field string) (time.Time, bool, error) {
	val, ok := data[field]
	if !ok || val == nil {
		return time.Time{}, false, nil
	}
	if instant, ok := val.(time.Time); ok {
		return instant, true, nil
	}
	raw, ok := val.(string)
	if !ok {
		return time.Time{}, false, apperr.Validation(field + " must be an RFC3339 timestamp")
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, false, nil
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02"} {
		if parsed, err := time.Parse(layout, raw); err == nil {
			return parsed, true, nil
		}
	}
	return time.Time{}, false, apperr.Validation(field + " must be an RFC3339 timestamp")
}
