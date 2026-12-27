package logic

import "context"

// LogicService is the logic HTTP surface used by tenant and platform handlers.
type LogicService interface {
	ExecuteLogic(ctx context.Context, logicKey string, req ExecuteLogicRequest) (any, error)
	ListLogicExecutions(ctx context.Context, logicKey string, limit int) (any, error)
	GetLogicExecution(ctx context.Context, id string) (any, error)
	GetLogicBundle(ctx context.Context, logicKey string) (any, error)
	UpdateLogicEntityLinks(ctx context.Context, logicKey string, entityTypes []string) (any, error)
	UpsertLogicGraph(ctx context.Context, logicKey string, req UpsertLogicGraphRequest) (any, error)
	ResetLogicSteps(ctx context.Context, logicKey string, req ResetLogicStepsRequest) (any, error)
	PublishLogic(ctx context.Context, logicKey, changeSummary string) (any, error)
	UnpublishLogic(ctx context.Context, logicKey string) (any, error)
	ListRulePlaces(ctx context.Context) (any, error)
	RuleGuide(ctx context.Context, logicKey string) (any, error)
	TryRule(ctx context.Context, logicKey string, req TryRuleRequest) (any, error)
	ListRecordDecisions(ctx context.Context, entityType, entityID string, limit int) (any, error)
	ListLogicRevisions(ctx context.Context, logicKey string) (any, error)
	ListLogicTemplates(ctx context.Context) (any, error)
	ExportLogicBundle(ctx context.Context, logicKey string) (any, error)
	ImportLogicBundle(ctx context.Context, logicKey string, payload LogicBundleExport) (any, error)
	SaveLogicBundleTemplate(ctx context.Context, logicKey string, req SaveLogicBundleTemplateRequest) (any, error)
	UpdateLogicTemplate(ctx context.Context, templateID string, req UpdateLogicBundleTemplateRequest) (any, error)
	DeleteLogicTemplate(ctx context.Context, templateID string) error
	InstallLogicTemplate(ctx context.Context, templateID string) (any, error)
	ValidateLogicBundle(ctx context.Context, logicKey string) (any, error)
	GetPlatformLogicBundle(ctx context.Context, logicKey string) (any, error)
	StartLogicProcess(ctx context.Context, logicKey string, req StartLogicProcessRequest) (any, error)
	ListLogicProcessRuns(ctx context.Context, query ProcessRunListQuery) (any, error)
	GetLogicProcessRun(ctx context.Context, runID string) (any, error)
	SignalLogicProcess(ctx context.Context, runID string, req SignalLogicProcessRequest) (any, error)
	CancelLogicProcess(ctx context.Context, runID string) (any, error)
	ListPlatformLogicCatalog(ctx context.Context) any
	ValidatePlatformLogicBundle(ctx context.Context, logicKey string) (any, error)
	ListLogicCatalogFiltered(ctx context.Context, entityType string) (any, error)
	ListAllDecisionTables(ctx context.Context) (any, error)
	ListDecisionTables(ctx context.Context, logicKey string) (any, error)
	CreateDecisionTable(ctx context.Context, logicKey string, req UpsertDecisionTableRequest) (any, error)
	GetDecisionTable(ctx context.Context, id string) (any, error)
	UpdateDecisionTable(ctx context.Context, id string, req UpsertDecisionTableRequest) (any, error)
	DeleteDecisionTable(ctx context.Context, id string) error
	EvaluateDecisionTable(ctx context.Context, id string, input map[string]any) (any, error)
	EvaluateDecisionDraft(ctx context.Context, logicKey string, content []byte, input map[string]any) (any, error)
}
