package workflow

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var workflowManifest = func() pluginkit.Manifest {
	m := pluginkit.New("workflow").
		Title("Workflow Automation").
		Description("Visual workflow canvas, logic engine, decision tables, a built-in node library and background scheduler.").
		EnabledByDefault().
		CatalogStatus("production").
		Provides(
			pluginkit.Capability(plugincaps.CapWorkflow),
			// Who owns a workflow, for the kernel's failed-run alert.
			pluginkit.Capability(plugincaps.CapWorkflowOwner),
		).
		Requires(
			pluginkit.Capability(plugincaps.CapAuthorization),
			pluginkit.Capability(plugincaps.CapAI),
			pluginkit.Capability(plugincaps.CapUserLookup),
		).
		// ERP workflow nodes mutate and query entity records across suites when their
		// provider suites are compiled and enabled.
		Uses(
			pluginkit.Capability(plugincaps.CapTaxCalculation),
			pluginkit.Capability(plugincaps.CapSalesLoyalty),
			pluginkit.Capability(plugincaps.CapSalesPricing),
			pluginkit.Capability(plugincaps.CapSalesPromotions),
			pluginkit.Capability(plugincaps.CapCatalogLookup),
			pluginkit.Capability(plugincaps.CapCustomerLookup),
			pluginkit.Capability(plugincaps.CapInventoryLookup),
			pluginkit.Capability(plugincaps.CapFinanceLookup),
			pluginkit.Capability(plugincaps.CapSalesLookup),
		).
		// manage is what running, retrying and cancelling a workflow requires;
		// configure is Settings > Workflow (and plugin governance).
		PermSet("workflow", "view", "create", "edit", "delete", "manage", "configure").
		PermSet("logicbundle", "view", "create", "edit", "delete", "publish").
		EntityWithPolicy("workflow", "workflows", pluginkit.FlagStandardIsolation|pluginkit.FlagSoftDeletable).
		// The engine inserts and updates a run. A generic write cannot start or move one.
		EntityWithPolicy("workflowexecution", "workflow_executions", pluginkit.FlagStandardIsolation|pluginkit.FlagSoftDeletable).
		WithEntityLifecycle(
			[]string{"idle", "submitted", "executing", "completed", "error", "cancelled", "paused", "exhausted", "skipped", "pending"},
			"pending",
			[]string{"workflow_id"},
		).
		WithEntityReadOnly().
		EntityWithPolicy("workflowtemplate", "workflow_templates", pluginkit.FlagStandardIsolation|pluginkit.FlagSoftDeletable).
		// A rule's draft is written on the rule's own routes, which ask for the
		// permission to change rules, take the rule's lock and check the table.
		EntityWithPolicy("decisiontable", "decision_tables", pluginkit.FlagStandardIsolation|pluginkit.FlagSoftDeletable).
		WithEntityLifecycle(nil, "", []string{"logic_key"}).
		WithEntityReadOnly().
		EntityWithPolicy("platformlogictemplate", "platform_logic_templates", pluginkit.FlagGlobal|pluginkit.FlagSoftDeletable).
		EntityWithPolicy("tenantlogictemplate", "tenant_logic_templates", pluginkit.FlagTenantScoped|pluginkit.FlagSoftDeletable).
		WithEntityLifecycle(nil, "", []string{"logic_key", "name"}).
		EntityWithPolicy("platformworkflowtemplate", "platform_workflow_templates", pluginkit.FlagGlobal|pluginkit.FlagSoftDeletable).
		EntityWithPolicy("tenantworkflowtemplate", "tenant_workflow_templates", pluginkit.FlagTenantScoped|pluginkit.FlagSoftDeletable).
		WithEntityLifecycle(nil, "", []string{"template_key", "name"}).
		Functions("executeWorkflow", "getWorkflowSettingsInfo", "setWorkflowRuleSwitches").
		Routes("/workflow").
		Publishes("workflow.run.completed", "workflow.run.failed").
		Build()
	// ERP shell + workflow canvas call /api/v1/workflow/* (workflow-api-client.ts).
	m.MountAtRoot = true
	return m
}()

func (m *WorkflowModule) Manifest() pluginkit.Manifest { return workflowManifest }

var _ pluginkit.Plugin = (*WorkflowModule)(nil)
