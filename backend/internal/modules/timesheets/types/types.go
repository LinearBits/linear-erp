package types

import (
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const (
	EntityProject        = "Project"
	EntityTimesheet      = "Timesheet"
	EntityTimesheetEntry = "TimesheetEntry"
)

// archiveOnly removes a record by archiving it. A void stores the status
// 'voided', which these tables' status checks refuse.
const archiveOnly = pluginkit.FlagStandardIsolation | pluginkit.FlagArchivable

// PluginSpec returns the timesheets entityplugin registration spec.
func PluginSpec() entityplugin.Spec {
	return entityplugin.Spec{
		ID:               "timesheets",
		Title:            "Time Tracking",
		Description:      "Projects and the timesheets of hours logged against them",
		CatalogStatus:    "promoted",
		EnabledByDefault: false,
		Entities: []entityplugin.EntitySpec{
			// Projects are what time is booked against (timesheet_entries.project_id).
			{Name: EntityProject, Table: "projects", PolicyFlags: pluginkit.FlagStandardIsolation, RequiredFields: []string{"name"}, AllowedSortFields: []string{"start_date"}},
			{
				Name:                EntityTimesheet,
				Table:               "timesheets",
				PolicyFlags:         archiveOnly,
				AllowedStatuses:     []string{"draft", "submitted", "approved", "rejected", "archived"},
				DefaultStatus:       "draft",
				RequiredFields:      []string{"name"},
				AllowedFilterFields: []string{"employee_id"},
				// Stamped by submitTimesheet; a client write could redate an
				// approved timesheet's submission.
				RestrictedFields: []string{"submitted_at", "rejection_reason", "reopened_at", "reopened_by_id", "reopen_reason"},
				Transitions: []pluginkit.StatusTransition{
					{From: "draft", To: "submitted"},
					{From: "rejected", To: "submitted"},
					{From: "submitted", To: "approved"},
					{From: "submitted", To: "rejected"},
					{From: "approved", To: "draft"},
				},
			},
			// Manual entries are written through the generic API (guarded by
			// the timesheets service); attendance sync writes its own. An entry
			// is removed by deleting it, which the service guards: it is neither
			// archivable nor voidable, since archive, restore and void run no
			// guard and changed the hours of an approved (payable) timesheet.
			{
				Name: EntityTimesheetEntry, Table: "timesheet_entries", PolicyFlags: pluginkit.FlagStandardIsolation,
				AllowedFilterFields: []string{"timesheet_id", "employee_id"},
				AllowedSortFields:   []string{"work_date"},
			},
		},
		Permissions: []entityplugin.PermissionSpec{
			{Resource: "timesheet", Actions: []string{"edit", "approve"}},
			{Resource: "project", Actions: []string{"view", "create", "edit", "delete"}},
		},
		Functions: []string{
			"getPendingTimesheetApprovalIds",
			"submitTimesheet",
			"approveTimesheet",
			"rejectTimesheet",
			"reopenTimesheet",
		},
		// A timesheet that takes entries again takes the attendance recorded
		// while it was locked. The overtime rule of a company is told the days
		// off and the employee's role.
		Uses: []pluginkit.Capability{plugincaps.CapHRAttendance, plugincaps.CapHRCalendar, plugincaps.CapUserLookup, plugincaps.CapAuthorization},
	}
}
