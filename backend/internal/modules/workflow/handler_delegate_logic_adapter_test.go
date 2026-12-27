package workflow

import (
	"testing"

	workflowlogic "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/logic"
)

func TestLogicServiceAdapter_Methods(t *testing.T) {
	svc := newDelegateTestHandler(t, &delegateWorkflowPool{}).svc()
	adapter := &logicServiceAdapter{svc: svc}
	ctx := extendedDelegateCtx()

	_, _ = adapter.ListLogicTemplates(ctx)
	_, _ = adapter.ListLogicCatalogFiltered(ctx, "sale")
	_, _ = adapter.ListDecisionTables(ctx, "pricing")
	_, _ = adapter.ListLogicExecutions(ctx, "pricing", 10)
	_, _ = adapter.GetLogicBundle(ctx, "pricing")
	_, _ = adapter.ListLogicRevisions(ctx, "pricing")
	_, _ = adapter.ExportLogicBundle(ctx, "pricing")
	_ = adapter.ListPlatformLogicCatalog(ctx)
	_, _ = adapter.ValidateLogicBundle(ctx, "pricing")
	_, _ = adapter.ListLogicProcessRuns(ctx, workflowlogic.ProcessRunListQuery{LogicKey: "pricing", Limit: 10})
	_, _ = adapter.GetPlatformLogicBundle(ctx, "pricing")
	_, _ = adapter.ValidatePlatformLogicBundle(ctx, "pricing")
	_, _ = adapter.UpdateLogicEntityLinks(ctx, "pricing", []string{"sale"})
	_, _ = adapter.UpsertLogicGraph(ctx, "pricing", workflowlogic.UpsertLogicGraphRequest{})
	_, _ = adapter.ResetLogicSteps(ctx, "pricing", workflowlogic.ResetLogicStepsRequest{})
	_, _ = adapter.PublishLogic(ctx, "pricing", "summary")
	_, _ = adapter.SaveLogicBundleTemplate(ctx, "pricing", workflowlogic.SaveLogicBundleTemplateRequest{Name: "tpl"})
	_, _ = adapter.UpdateLogicTemplate(ctx, "tenant:tpl-1", workflowlogic.UpdateLogicBundleTemplateRequest{Name: "renamed"})
	_ = adapter.DeleteLogicTemplate(ctx, "tenant:tpl-1")
	_, _ = adapter.InstallLogicTemplate(ctx, "tpl-1")
	_ = adapter.DeleteDecisionTable(ctx, "dt-1")
}

func TestLogicServiceAdapter_ImportBundle(t *testing.T) {
	svc := newDelegateTestHandler(t, &delegateWorkflowPool{}).svc()
	adapter := &logicServiceAdapter{svc: svc}
	ctx := extendedDelegateCtx()
	_, err := adapter.ImportLogicBundle(ctx, "pricing", workflowlogic.LogicBundleExport{
		LogicKey: "pricing",
		Version:  1,
	})
	_ = err
}

func TestLogicServiceAdapter_ExecuteAndProcess(t *testing.T) {
	svc := newDelegateTestHandler(t, &delegateWorkflowPool{}).svc()
	adapter := &logicServiceAdapter{svc: svc}
	ctx := extendedDelegateCtx()
	_, _ = adapter.GetLogicProcessRun(ctx, "run-1")
	_, _ = adapter.GetLogicExecution(ctx, "exec-1")
	_, _ = adapter.EvaluateDecisionTable(ctx, "dt-1", map[string]any{"x": 1})
	_, _ = adapter.ListLogicProcessRuns(ctx, workflowlogic.ProcessRunListQuery{LogicKey: "pricing", Status: "running", Limit: 10})
}
