package types

import (
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const (
	EntityShift    = "Shift"
	EntitySchedule = "Schedule"
)

// Schedule and shift statuses. A schedule is drafted, then published to its
// employees, and may be cancelled. Its shifts carry the schedule's status; a
// single published shift can also be cancelled on its own.
const (
	StatusDraft     = "draft"
	StatusPublished = "published"
	StatusCancelled = "cancelled"
)

// Statuses lists every schedule and shift status.
var Statuses = []string{StatusDraft, StatusPublished, StatusCancelled}

// PluginSpec returns the scheduling entityplugin registration spec.
func PluginSpec() entityplugin.Spec {
	return entityplugin.Spec{
		ID:               "scheduling",
		Title:            "Employee Scheduling",
		Description:      "Employee shift rosters: draft a schedule of shifts, publish it to employees, cancel it",
		CatalogStatus:    "production",
		EnabledByDefault: false,
		Entities: []entityplugin.EntitySpec{
			{
				Name:  EntitySchedule,
				Table: "schedules",
				// Deleted (drafts only) or cancelled; never archived or voided.
				PolicyFlags:       pluginkit.FlagStandardIsolation,
				AllowedSortFields: []string{"start_date", "end_date"},
				RequiredFields:    []string{"name", "start_date", "end_date"},
				AllowedStatuses:   Statuses,
				DefaultStatus:     StatusDraft,
				RestrictedFields:  []string{"published_at"},
				Transitions: []pluginkit.StatusTransition{
					{From: StatusDraft, To: StatusPublished},
					{From: StatusDraft, To: StatusCancelled},
					{From: StatusPublished, To: StatusCancelled},
				},
			},
			{
				Name:        EntityShift,
				Table:       "shifts",
				PolicyFlags: pluginkit.FlagStandardIsolation,
				// The rota reads a week of one schedule's (or one employee's)
				// shifts.
				AllowedFilterFields: []string{"schedule_id", "employee_id", "shift_start", "shift_end"},
				AllowedSortFields:   []string{"shift_start"},
				RequiredFields:      []string{"schedule_id", "employee_id", "shift_start", "shift_end"},
				AllowedStatuses:     Statuses,
				DefaultStatus:       StatusDraft,
				Transitions: []pluginkit.StatusTransition{
					{From: StatusDraft, To: StatusPublished},
					{From: StatusDraft, To: StatusCancelled},
					{From: StatusPublished, To: StatusCancelled},
				},
			},
		},
		Requires:  []pluginkit.Capability{plugincaps.CapAuthorization},
		Functions: []string{"publishSchedule", "cancelSchedule", "cancelShift", "getMyShifts", "checkSchedule", "findShiftCover"},
	}
}
