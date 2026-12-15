package timesheets

import (
	timesheetsservice "github.com/LinearBits/linear-erp/internal/modules/timesheets/service"
	timesheetstypes "github.com/LinearBits/linear-erp/internal/modules/timesheets/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func init() {
	pluginkit.RegisterModule(pluginManifest, func(deps pluginkit.ServiceDeps, _ any) pluginkit.Module {
		return NewModule(deps)
	})
}

type Module struct{ pluginkit.Plugin }

func NewModule(deps pluginkit.ServiceDeps) *Module {
	spec := timesheetstypes.PluginSpec()
	svc := timesheetsservice.New(deps)
	svc.RegisterApprovalOutcome()
	return &Module{Plugin: entityplugin.NewPromotedModule(deps, spec, pluginManifest, entityplugin.PromotedOptions{
		Configurers: map[string]entityplugin.EntityConfigMutator{
			timesheetstypes.EntityProject:        svc.ProjectConfig(),
			timesheetstypes.EntityTimesheet:      svc.TimesheetConfig(),
			timesheetstypes.EntityTimesheetEntry: svc.TimesheetEntryConfig(),
		},
		Functions: entityplugin.WithFunctionRegistry(func(registry *functions.Registry) {
			timesheetsservice.RegisterFunctions(registry, svc)
		}),
	})}
}

var _ pluginkit.Plugin = (*Module)(nil)
