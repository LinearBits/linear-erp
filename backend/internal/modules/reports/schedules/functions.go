package schedules

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/reportdoc"
)

// RegisterFunctions wires the schedules page. Seeing schedules follows the
// Reports page; setting one up or sending one takes figures out of the app, so
// it needs the right to export reports. Which reports, and whose schedules, the
// service decides from what the caller may read.
func RegisterFunctions(registry *functions.Registry, s *Service) {
	const report = "report"
	functions.RegisterTyped(registry, "listReportSchedules",
		func(ctx context.Context, _ struct{}) (*Page, error) { return s.List(ctx) },
		functions.WithPermission(report, plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "listReportScheduleRuns", s.Runs,
		functions.WithPermission(report, plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "saveReportSchedule", s.Save, functions.WithPermission(report, plugincaps.ActionExport))
	functions.RegisterTyped(registry, "setReportScheduleActive", s.SetActive, functions.WithPermission(report, plugincaps.ActionExport))
	functions.RegisterTyped(registry, "deleteReportSchedule", s.Delete, functions.WithPermission(report, plugincaps.ActionExport))
	functions.RegisterTyped(registry, "sendReportSchedule", s.SendNow, functions.WithPermission(report, plugincaps.ActionExport))
}

func (k kind) daysWord() string {
	switch reportdoc.DaysOf(k.id) {
	case reportdoc.AsOf:
		return "as_of"
	case reportdoc.Live:
		return "now"
	default:
		return "span"
	}
}
