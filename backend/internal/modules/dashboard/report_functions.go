package dashboard

import (
	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// RegisterReportFunctions registers the ad hoc report functions. They follow
// the Reports page (report:view); the service then asks, per report, for
// view permission on the kind of record the report reads.
func RegisterReportFunctions(registry *functions.Registry, reports types.ReportService) {
	functions.RegisterTyped(registry, "listReportDatasets", reports.ListReportDatasets,
		functions.WithPermission("report", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "runReport", reports.RunReport,
		functions.WithPermission("report", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "listReportFieldValues", reports.ListReportFieldValues,
		functions.WithPermission("report", plugincaps.ActionView), functions.WithReadOnly())
}
