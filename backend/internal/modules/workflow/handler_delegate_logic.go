package workflow

import (
	"context"
	"encoding/json"

	workflowlogic "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/logic"
	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
)

type logicServiceAdapter struct {
	svc *Service
}

func (a *logicServiceAdapter) ExecuteLogic(ctx context.Context, logicKey string, req workflowlogic.ExecuteLogicRequest) (any, error) {
	return a.svc.ExecuteLogic(runner.OnlyAsking(ctx), logicKey, ExecuteLogicRequest{
		Input:            req.Input,
		TableID:          req.TableID,
		RequirePublished: req.RequirePublished,
	})
}

func (a *logicServiceAdapter) ListLogicExecutions(ctx context.Context, logicKey string, limit int) (any, error) {
	return a.svc.ListLogicExecutions(ctx, logicKey, limit)
}

func (a *logicServiceAdapter) GetLogicExecution(ctx context.Context, id string) (any, error) {
	return a.svc.GetLogicExecution(ctx, id)
}

func (a *logicServiceAdapter) GetLogicBundle(ctx context.Context, logicKey string) (any, error) {
	return a.svc.GetLogicBundle(ctx, logicKey)
}

func (a *logicServiceAdapter) UpdateLogicEntityLinks(ctx context.Context, logicKey string, entityTypes []string) (any, error) {
	return a.svc.UpdateLogicEntityLinks(ctx, logicKey, entityTypes)
}

func (a *logicServiceAdapter) UpsertLogicGraph(ctx context.Context, logicKey string, req workflowlogic.UpsertLogicGraphRequest) (any, error) {
	return a.svc.UpsertLogicGraph(ctx, logicKey, workflowbundle.UpsertGraphRequest{Graph: req.Graph, Version: req.Version})
}

func (a *logicServiceAdapter) ResetLogicSteps(ctx context.Context, logicKey string, req workflowlogic.ResetLogicStepsRequest) (any, error) {
	return a.svc.ResetLogicSteps(ctx, logicKey, workflowbundle.ResetStepsRequest{LeaveOut: req.LeaveOut, Version: req.Version})
}

func (a *logicServiceAdapter) UnpublishLogic(ctx context.Context, logicKey string) (any, error) {
	return a.svc.UnpublishLogic(ctx, logicKey)
}

func (a *logicServiceAdapter) ListRulePlaces(ctx context.Context) (any, error) {
	return a.svc.ListRulePlaces(ctx)
}

func (a *logicServiceAdapter) RuleGuide(ctx context.Context, logicKey string) (any, error) {
	return a.svc.RuleGuide(ctx, logicKey)
}

func (a *logicServiceAdapter) TryRule(ctx context.Context, logicKey string, req workflowlogic.TryRuleRequest) (any, error) {
	return a.svc.TryRule(ctx, logicKey, req)
}

func (a *logicServiceAdapter) ListRecordDecisions(ctx context.Context, entityType, entityID string, limit int) (any, error) {
	return a.svc.ListRecordDecisions(ctx, entityType, entityID, limit)
}

func (a *logicServiceAdapter) PublishLogic(ctx context.Context, logicKey, changeSummary string) (any, error) {
	return a.svc.PublishLogic(ctx, logicKey, changeSummary)
}

func (a *logicServiceAdapter) ListLogicRevisions(ctx context.Context, logicKey string) (any, error) {
	return a.svc.ListLogicRevisions(ctx, logicKey)
}

func (a *logicServiceAdapter) ListLogicTemplates(ctx context.Context) (any, error) {
	return a.svc.ListLogicTemplates(ctx)
}

func (a *logicServiceAdapter) ExportLogicBundle(ctx context.Context, logicKey string) (any, error) {
	return a.svc.ExportLogicBundle(ctx, logicKey)
}

func (a *logicServiceAdapter) ImportLogicBundle(ctx context.Context, logicKey string, payload workflowlogic.LogicBundleExport) (any, error) {
	export, err := logicBundleExportFromDTO(payload)
	if err != nil {
		return nil, err
	}
	return a.svc.ImportLogicBundle(ctx, logicKey, export)
}

func (a *logicServiceAdapter) SaveLogicBundleTemplate(ctx context.Context, logicKey string, req workflowlogic.SaveLogicBundleTemplateRequest) (any, error) {
	return a.svc.SaveLogicBundleTemplate(ctx, logicKey, workflowbundle.SaveTemplateRequest{
		Name:        req.Name,
		Description: req.Description,
		Tags:        req.Tags,
	})
}

func (a *logicServiceAdapter) InstallLogicTemplate(ctx context.Context, templateID string) (any, error) {
	return a.svc.InstallLogicTemplate(ctx, templateID)
}

func (a *logicServiceAdapter) UpdateLogicTemplate(ctx context.Context, templateID string, req workflowlogic.UpdateLogicBundleTemplateRequest) (any, error) {
	return a.svc.UpdateLogicTemplate(ctx, templateID, workflowbundle.UpdateTemplateRequest{
		Name:        req.Name,
		Description: req.Description,
	})
}

func (a *logicServiceAdapter) DeleteLogicTemplate(ctx context.Context, templateID string) error {
	return a.svc.DeleteLogicTemplate(ctx, templateID)
}

func (a *logicServiceAdapter) ValidateLogicBundle(ctx context.Context, logicKey string) (any, error) {
	return a.svc.ValidateLogicBundle(ctx, logicKey)
}

func (a *logicServiceAdapter) GetPlatformLogicBundle(ctx context.Context, logicKey string) (any, error) {
	return a.svc.GetPlatformLogicBundle(ctx, logicKey)
}

// StartLogicProcess starts a process run from the API. A run of the approval
// routing rule is the other half of an approval request and is started only
// with one: started here it would wait for a decision no request can bring,
// and the runs page refuses to answer or cancel it (see SignalLogicProcess).
func (a *logicServiceAdapter) StartLogicProcess(ctx context.Context, logicKey string, req workflowlogic.StartLogicProcessRequest) (any, error) {
	if logicKey == route.ApprovalRouteLogicKey {
		return nil, errApprovalRunStartedByRequest
	}
	return a.svc.StartLogicProcess(ctx, logicKey, StartLogicProcessRequest{
		Input:          req.Input,
		IdempotencyKey: req.IdempotencyKey,
		Async:          req.Async,
	})
}

var errApprovalRunStartedByRequest = apperr.Forbidden("Approval routing runs start with an approval request: submit the record for approval instead. To try the rule, simulate it.")

func (a *logicServiceAdapter) ListLogicProcessRuns(ctx context.Context, query workflowlogic.ProcessRunListQuery) (any, error) {
	return a.svc.ListLogicProcessRuns(ctx, ProcessRunListQuery{
		LogicKey: query.LogicKey,
		Status:   query.Status,
		Limit:    query.Limit,
		Cursor:   query.Cursor,
	})
}

func (a *logicServiceAdapter) GetLogicProcessRun(ctx context.Context, runID string) (any, error) {
	return a.svc.GetLogicProcessRun(ctx, runID)
}

// SignalLogicProcess answers a waiting run from the runs page. A run of the
// approval routing rule waits for the decision on its approval request: that
// decision is made in the Approvals inbox, where the request's approvers, and
// never its requester, decide it and the record moves with it. Answering the
// run here would let any rule editor approve their own request and leave the
// request pending, so it is refused.
func (a *logicServiceAdapter) SignalLogicProcess(ctx context.Context, runID string, req workflowlogic.SignalLogicProcessRequest) (any, error) {
	run, err := a.svc.GetLogicProcessRun(ctx, runID)
	if err != nil {
		return nil, err
	}
	if run.LogicKey == route.ApprovalRouteLogicKey {
		return nil, errApprovalRunDecidedInInbox
	}
	return a.svc.SignalLogicProcess(ctx, runID, SignalLogicProcessRequest(req))
}

var errApprovalRunDecidedInInbox = apperr.Forbidden("This run waits for an approval request. Decide the request in Approvals.")

// CancelLogicProcess cancels a run from the runs page. A run of the approval
// routing rule is the other half of an approval request: cancelled here, the
// request would stay in its approvers' inbox and their decision would reach
// nothing. Such a run ends with its request: decided or cancelled in
// Approvals, or withdrawn with its record.
func (a *logicServiceAdapter) CancelLogicProcess(ctx context.Context, runID string) (any, error) {
	run, err := a.svc.GetLogicProcessRun(ctx, runID)
	if err != nil {
		return nil, err
	}
	if run.LogicKey == route.ApprovalRouteLogicKey {
		return nil, errApprovalRunCancelledInInbox
	}
	return a.svc.CancelLogicProcess(ctx, runID)
}

var errApprovalRunCancelledInInbox = apperr.Forbidden("This run waits for an approval request. Cancel the request in Approvals, or withdraw the record it is about.")

func (a *logicServiceAdapter) ListPlatformLogicCatalog(ctx context.Context) any {
	return a.svc.ListPlatformLogicCatalog(ctx)
}

func (a *logicServiceAdapter) ValidatePlatformLogicBundle(ctx context.Context, logicKey string) (any, error) {
	return a.svc.ValidatePlatformLogicBundle(ctx, logicKey)
}

func (a *logicServiceAdapter) ListLogicCatalogFiltered(ctx context.Context, entityType string) (any, error) {
	entries, err := a.svc.ListLogicCatalog(ctx)
	if err != nil {
		return nil, err
	}
	return filterCatalogByEntityType(entries, entityType), nil
}

func (a *logicServiceAdapter) ListAllDecisionTables(ctx context.Context) (any, error) {
	return a.svc.ListAllCompanyDecisionTables(ctx)
}

func (a *logicServiceAdapter) ListDecisionTables(ctx context.Context, logicKey string) (any, error) {
	return a.svc.ListDecisionTables(ctx, logicKey)
}

func (a *logicServiceAdapter) CreateDecisionTable(ctx context.Context, logicKey string, req workflowlogic.UpsertDecisionTableRequest) (any, error) {
	return a.svc.CreateDecisionTable(ctx, logicKey, decisiontable.UpsertDecisionTableRequest{
		Name:        req.Name,
		Description: req.Description,
		Content:     req.Content,
	})
}

func (a *logicServiceAdapter) GetDecisionTable(ctx context.Context, id string) (any, error) {
	return a.svc.GetDecisionTable(ctx, id)
}

func (a *logicServiceAdapter) UpdateDecisionTable(ctx context.Context, id string, req workflowlogic.UpsertDecisionTableRequest) (any, error) {
	return a.svc.UpdateDecisionTable(ctx, id, decisiontable.UpsertDecisionTableRequest{
		Name:        req.Name,
		Description: req.Description,
		Content:     req.Content,
		Version:     req.Version,
	})
}

func (a *logicServiceAdapter) DeleteDecisionTable(ctx context.Context, id string) error {
	return a.svc.DeleteDecisionTable(ctx, id)
}

func (a *logicServiceAdapter) EvaluateDecisionTable(ctx context.Context, id string, input map[string]any) (any, error) {
	return a.svc.EvaluateDecisionTable(ctx, id, input)
}

func (a *logicServiceAdapter) EvaluateDecisionDraft(ctx context.Context, logicKey string, content []byte, input map[string]any) (any, error) {
	return a.svc.EvaluateDecisionDraft(ctx, logicKey, content, input)
}

func logicBundleExportFromDTO(payload workflowlogic.LogicBundleExport) (workflowbundle.Export, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return workflowbundle.Export{}, err
	}
	var export workflowbundle.Export
	if err := json.Unmarshal(raw, &export); err != nil {
		// The request decoded, so what does not fit is the shape of the
		// bundle the client sent (tables that are not a list of tables).
		return workflowbundle.Export{}, apperr.BadRequest("invalid logic bundle: " + err.Error())
	}
	return export, nil
}
