package templates

import (
	"context"
	"time"

	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// Repository is the persistence surface for template resolution and COW.
type Repository interface {
	ListDecisionTables(ctx context.Context, logicKey string) ([]decisiontable.DecisionTable, error)
	GetLogicWorkflow(ctx context.Context, logicKey string) (*wftypes.Workflow, error)
	GetTenantLogicTemplateByKey(ctx context.Context, tenantID, logicKey, variantKey string) (*wftypes.TenantLogicTemplate, error)
	GetPlatformLogicTemplateByKey(ctx context.Context, logicKey, variantKey string) (*wftypes.PlatformLogicTemplate, error)
	GetPlatformLogicTemplate(ctx context.Context, id string) (*wftypes.PlatformLogicTemplate, error)
	HasCompanyLogicOverride(ctx context.Context, logicKey string) (bool, error)
	CreateDecisionTable(ctx context.Context, dt *decisiontable.DecisionTable) error
	SetDecisionTableLineage(ctx context.Context, id, sourceTemplateID, scope string, version int, customizedAt time.Time) error
	UpsertLogicWorkflow(ctx context.Context, logicKey string, graph wftypes.WorkflowGraph, name string) (*wftypes.Workflow, error)
	SetLogicWorkflowLineage(ctx context.Context, workflowID string, prov wftypes.TemplateProvenance, templateKey string) error
	DeleteCompanyLogicOverride(ctx context.Context, logicKey string) error
	UpsertTenantLogicTemplate(ctx context.Context, t *wftypes.TenantLogicTemplate) error
	GetPlatformWorkflowTemplate(ctx context.Context, id string) (*wftypes.PlatformWorkflowTemplate, error)
	UpsertTenantWorkflowTemplate(ctx context.Context, t *wftypes.TenantWorkflowTemplate) error
	GetTenantWorkflowTemplateByKey(ctx context.Context, tenantID, templateKey string) (*wftypes.TenantWorkflowTemplate, error)
	GetPlatformWorkflowTemplateByKey(ctx context.Context, templateKey string) (*wftypes.PlatformWorkflowTemplate, error)
}
