package types

import (
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const (
	EntityEvent        = "Event"
	EntityEventSession = "EventSession"
)

// Statuses are the statuses stored for events and event sessions.
var Statuses = []string{"draft", "scheduled", "published", "active", "completed", "cancelled"}

// eventLifecycleFields change only through scheduleEvent, publishEvent,
// startEvent, completeEvent and cancelEvent. Generic creates and updates
// strip them; the lifecycle functions write them through the entity service.
var eventLifecycleFields = []string{"status", "cancel_reason"}

// archiveOnly removes a record by archiving it: its statuses have no
// voided, so a void would store a status the entity does not have.
const archiveOnly = pluginkit.FlagStandardIsolation | pluginkit.FlagArchivable

// PluginSpec returns the events entityplugin registration spec.
func PluginSpec() entityplugin.Spec {
	return entityplugin.Spec{
		ID:               "events",
		Title:            "Event Management",
		Description:      "Events and their sessions, from draft to published and completed",
		CatalogStatus:    "promoted",
		EnabledByDefault: true,
		Entities: []entityplugin.EntitySpec{
			{
				Name:             EntityEvent,
				Table:            "events",
				PolicyFlags:      archiveOnly,
				AllowedStatuses:  Statuses,
				DefaultStatus:    "draft",
				RequiredFields:   []string{"name", "starts_at"},
				RestrictedFields: eventLifecycleFields,
				Transitions: []pluginkit.StatusTransition{
					{From: "draft", To: "scheduled"},
					{From: "draft", To: "published"},
					{From: "scheduled", To: "published"},
					{From: "published", To: "active"},
					{From: "active", To: "completed"},
					{From: "draft", To: "cancelled"},
					{From: "scheduled", To: "cancelled"},
					{From: "published", To: "cancelled"},
					{From: "active", To: "cancelled"},
				},
			},
			{
				Name:            EntityEventSession,
				Table:           "event_sessions",
				PolicyFlags:     archiveOnly,
				AllowedStatuses: Statuses,
				DefaultStatus:   "scheduled",
				RequiredFields:  []string{"event_id", "starts_at"},
				// The box office lists one event's sessions (event_id is indexed) in
				// the order they run.
				AllowedFilterFields: []string{"event_id"},
				AllowedSortFields:   []string{"starts_at"},
			},
		},
		Permissions: []entityplugin.PermissionSpec{
			{Resource: "event", Actions: []string{"edit"}},
		},
		Functions: []string{
			"scheduleEvent",
			"publishEvent",
			"startEvent",
			"completeEvent",
			"cancelEvent",
		},
	}
}
