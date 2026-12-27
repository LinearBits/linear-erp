package logic

import (
	"context"
)

type stubLogicService struct{}

func (stubLogicService) ExecuteLogic(_ context.Context, _ string, _ ExecuteLogicRequest) (any, error) {
	return map[string]any{"result": "simulated"}, nil
}
func (stubLogicService) ListLogicExecutions(_ context.Context, _ string, _ int) (any, error) {
	return []any{map[string]any{"id": "exec-1"}}, nil
}
func (stubLogicService) GetLogicExecution(_ context.Context, _ string) (any, error) { return nil, nil }
func (stubLogicService) GetLogicBundle(_ context.Context, _ string) (any, error) {
	return map[string]any{"logicKey": "demo", "version": 1}, nil
}
func (stubLogicService) UpdateLogicEntityLinks(_ context.Context, _ string, _ []string) (any, error) {
	return nil, nil
}
func (stubLogicService) ResetLogicSteps(_ context.Context, _ string, _ ResetLogicStepsRequest) (any, error) {
	return map[string]any{"key": "demo"}, nil
}

func (stubLogicService) UpsertLogicGraph(_ context.Context, _ string, _ UpsertLogicGraphRequest) (any, error) {
	return nil, nil
}
func (stubLogicService) PublishLogic(_ context.Context, _, _ string) (any, error) { return nil, nil }
func (stubLogicService) UnpublishLogic(_ context.Context, _ string) (any, error)  { return nil, nil }
func (stubLogicService) ListRulePlaces(_ context.Context) (any, error) {
	return map[string]any{"records": []any{}, "actions": []any{}}, nil
}
func (stubLogicService) RuleGuide(_ context.Context, _ string) (any, error) {
	return map[string]any{"reads": []any{}, "answers": []any{}}, nil
}
func (stubLogicService) TryRule(_ context.Context, _ string, _ TryRuleRequest) (any, error) {
	return map[string]any{"allowed": true}, nil
}
func (stubLogicService) ListRecordDecisions(_ context.Context, entityType, entityID string, _ int) (any, error) {
	return []any{map[string]any{"id": "exec-1", "record": entityType + "/" + entityID}}, nil
}
func (stubLogicService) ListLogicRevisions(_ context.Context, _ string) (any, error) { return nil, nil }
func (stubLogicService) ListLogicTemplates(_ context.Context) (any, error)           { return nil, nil }
func (stubLogicService) ExportLogicBundle(_ context.Context, _ string) (any, error) {
	return nil, nil
}
func (stubLogicService) ImportLogicBundle(_ context.Context, _ string, _ LogicBundleExport) (any, error) {
	return nil, nil
}
func (stubLogicService) SaveLogicBundleTemplate(_ context.Context, _ string, _ SaveLogicBundleTemplateRequest) (any, error) {
	return nil, nil
}
func (stubLogicService) InstallLogicTemplate(_ context.Context, _ string) (any, error) {
	return nil, nil
}
func (stubLogicService) UpdateLogicTemplate(_ context.Context, _ string, _ UpdateLogicBundleTemplateRequest) (any, error) {
	return nil, nil
}
func (stubLogicService) DeleteLogicTemplate(_ context.Context, _ string) error {
	return nil
}
func (stubLogicService) ValidateLogicBundle(_ context.Context, _ string) (any, error) {
	return nil, nil
}
func (stubLogicService) GetPlatformLogicBundle(_ context.Context, _ string) (any, error) {
	return nil, nil
}
func (stubLogicService) StartLogicProcess(_ context.Context, _ string, _ StartLogicProcessRequest) (any, error) {
	return nil, nil
}
func (stubLogicService) ListLogicProcessRuns(_ context.Context, _ ProcessRunListQuery) (any, error) {
	return nil, nil
}
func (stubLogicService) GetLogicProcessRun(_ context.Context, _ string) (any, error) { return nil, nil }
func (stubLogicService) SignalLogicProcess(_ context.Context, _ string, _ SignalLogicProcessRequest) (any, error) {
	return nil, nil
}
func (stubLogicService) CancelLogicProcess(_ context.Context, _ string) (any, error) { return nil, nil }
func (stubLogicService) ListPlatformLogicCatalog(_ context.Context) any              { return nil }
func (stubLogicService) ValidatePlatformLogicBundle(_ context.Context, _ string) (any, error) {
	return nil, nil
}
func (stubLogicService) ListLogicCatalogFiltered(_ context.Context, _ string) (any, error) {
	return nil, nil
}
func (stubLogicService) ListAllDecisionTables(_ context.Context) (any, error) {
	return nil, nil
}
func (stubLogicService) ListDecisionTables(_ context.Context, _ string) (any, error) {
	return nil, nil
}
func (stubLogicService) CreateDecisionTable(_ context.Context, _ string, _ UpsertDecisionTableRequest) (any, error) {
	return nil, nil
}
func (stubLogicService) GetDecisionTable(_ context.Context, _ string) (any, error) { return nil, nil }
func (stubLogicService) UpdateDecisionTable(_ context.Context, _ string, _ UpsertDecisionTableRequest) (any, error) {
	return nil, nil
}
func (stubLogicService) DeleteDecisionTable(_ context.Context, _ string) error { return nil }
func (stubLogicService) EvaluateDecisionTable(_ context.Context, _ string, _ map[string]any) (any, error) {
	return nil, nil
}
func (stubLogicService) EvaluateDecisionDraft(_ context.Context, _ string, _ []byte, _ map[string]any) (any, error) {
	return nil, nil
}

var _ LogicService = stubLogicService{}
