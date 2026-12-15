package workflow

import (
	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// ResolvedLogicBundle is a logic bundle with three-tier provenance.
type ResolvedLogicBundle struct {
	Bundle     *workflowbundle.Bundle
	Provenance wftypes.TemplateProvenance
}

const (
	logicSourceTenant           = workflowbundle.LogicSourceTenant
	logicSourcePlatform         = workflowbundle.LogicSourcePlatform
	logicBundleExportVersion    = workflowbundle.BundleExportVersion
	logicTemplateSourcePlatform = workflowbundle.TemplateSourcePlatform
	logicTemplateSourceVariant  = workflowbundle.TemplateSourceVariant
	logicTemplateSourceTenant   = workflowbundle.TemplateSourceTenant
)

func platformDefaultGraph(logicKey string) (*wftypes.WorkflowGraph, bool) {
	return workflowbundle.PlatformDefaultGraph(logicKey)
}

func platformLogicTemplateID(logicKey string) string {
	return workflowbundle.PlatformTemplateID(logicKey)
}

func tenantLogicTemplateID(id string) string {
	return workflowbundle.TenantTemplateID(id)
}

func parseTenantLogicTemplateID(templateID string) (string, bool) {
	return workflowbundle.ParseTenantTemplateID(templateID)
}
