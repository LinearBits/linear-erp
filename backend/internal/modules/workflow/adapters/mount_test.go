package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

type stubCoreRoutes struct{}

func (stubCoreRoutes) ListWorkflows(http.ResponseWriter, *http.Request)                         {}
func (stubCoreRoutes) CreateWorkflow(http.ResponseWriter, *http.Request)                        {}
func (stubCoreRoutes) GetWorkflow(http.ResponseWriter, *http.Request)                           {}
func (stubCoreRoutes) UpdateWorkflow(http.ResponseWriter, *http.Request)                        {}
func (stubCoreRoutes) DeleteWorkflow(http.ResponseWriter, *http.Request)                        {}
func (stubCoreRoutes) SetEnabled(http.ResponseWriter, *http.Request)                            {}
func (stubCoreRoutes) ExecuteDev(http.ResponseWriter, *http.Request)                            {}
func (stubCoreRoutes) Execute(http.ResponseWriter, *http.Request)                               {}
func (stubCoreRoutes) RunNode(http.ResponseWriter, *http.Request)                               {}
func (stubCoreRoutes) TriggerWorkflowTest(http.ResponseWriter, *http.Request)                   {}
func (stubCoreRoutes) PreviewSchedule(http.ResponseWriter, *http.Request)                       {}
func (stubCoreRoutes) GetWorkflowSchedule(http.ResponseWriter, *http.Request)                   {}
func (stubCoreRoutes) SubmitWorkflowForApproval(http.ResponseWriter, *http.Request)             {}
func (stubCoreRoutes) PublishWorkflow(http.ResponseWriter, *http.Request)                       {}
func (stubCoreRoutes) GetAutomationCatalog(http.ResponseWriter, *http.Request)                  {}
func (stubCoreRoutes) GetDependencies(http.ResponseWriter, *http.Request)                       {}
func (stubCoreRoutes) GetWorkflowDependencies(http.ResponseWriter, *http.Request)               {}
func (stubCoreRoutes) StreamAutomationChanges(http.ResponseWriter, *http.Request)               {}
func (stubCoreRoutes) ListWorkflowRevisions(http.ResponseWriter, *http.Request)                 {}
func (stubCoreRoutes) ListPendingWorkflowRevisions(http.ResponseWriter, *http.Request)          {}
func (stubCoreRoutes) RestoreWorkflowDraftRevision(http.ResponseWriter, *http.Request)          {}
func (stubCoreRoutes) ApproveWorkflowRevision(http.ResponseWriter, *http.Request)               {}
func (stubCoreRoutes) RejectWorkflowRevision(http.ResponseWriter, *http.Request)                {}
func (stubCoreRoutes) WithdrawWorkflowRevision(http.ResponseWriter, *http.Request)              {}
func (stubCoreRoutes) RequestWorkflowLiveRestore(http.ResponseWriter, *http.Request)            {}
func (stubCoreRoutes) ListExecutions(http.ResponseWriter, *http.Request)                        {}
func (stubCoreRoutes) GetExecution(http.ResponseWriter, *http.Request)                          {}
func (stubCoreRoutes) CancelExecution(http.ResponseWriter, *http.Request)                       {}
func (stubCoreRoutes) RetryExecution(http.ResponseWriter, *http.Request)                        {}
func (stubCoreRoutes) GetEndpointTrigger(http.ResponseWriter, *http.Request)                    {}
func (stubCoreRoutes) RotateWebhookSecret(http.ResponseWriter, *http.Request)                   {}
func (stubCoreRoutes) ListCanvasTemplates(http.ResponseWriter, *http.Request)                   {}
func (stubCoreRoutes) GetTemplate(http.ResponseWriter, *http.Request)                           {}
func (stubCoreRoutes) ListTypes(http.ResponseWriter, *http.Request)                             {}
func (stubCoreRoutes) ListCanvasDocuments(http.ResponseWriter, *http.Request)                   {}
func (stubCoreRoutes) CreateCanvasTemplate(http.ResponseWriter, *http.Request)                  {}
func (stubCoreRoutes) UpdateCanvasTemplate(http.ResponseWriter, *http.Request)                  {}
func (stubCoreRoutes) DeleteCanvasTemplate(http.ResponseWriter, *http.Request)                  {}
func (stubCoreRoutes) InstantiateCanvasTemplate(http.ResponseWriter, *http.Request)             {}
func (stubCoreRoutes) ListLogicCatalog(http.ResponseWriter, *http.Request)                      {}
func (stubCoreRoutes) ListPlatformLogicCatalog(http.ResponseWriter, *http.Request)              {}
func (stubCoreRoutes) GetPlatformLogicBundle(http.ResponseWriter, *http.Request)                {}
func (stubCoreRoutes) ValidatePlatformLogicBundle(http.ResponseWriter, *http.Request)           {}
func (stubCoreRoutes) GetLogicBundle(http.ResponseWriter, *http.Request)                        {}
func (stubCoreRoutes) PatchLogicEntityLinks(http.ResponseWriter, *http.Request)                 {}
func (stubCoreRoutes) UpsertLogicGraph(http.ResponseWriter, *http.Request)                      {}
func (stubCoreRoutes) ResetLogicSteps(http.ResponseWriter, *http.Request)                       {}
func (stubCoreRoutes) PublishLogic(http.ResponseWriter, *http.Request)                          {}
func (stubCoreRoutes) SubmitLogicForApproval(http.ResponseWriter, *http.Request)                {}
func (stubCoreRoutes) ExportLogicBundle(http.ResponseWriter, *http.Request)                     {}
func (stubCoreRoutes) ImportLogicBundle(http.ResponseWriter, *http.Request)                     {}
func (stubCoreRoutes) SaveLogicBundleTemplate(http.ResponseWriter, *http.Request)               {}
func (stubCoreRoutes) ListLogicTemplates(http.ResponseWriter, *http.Request)                    {}
func (stubCoreRoutes) UpdateLogicTemplate(http.ResponseWriter, *http.Request)                   {}
func (stubCoreRoutes) DeleteLogicTemplate(http.ResponseWriter, *http.Request)                   {}
func (stubCoreRoutes) InstallLogicTemplate(http.ResponseWriter, *http.Request)                  {}
func (stubCoreRoutes) StartLogicProcess(http.ResponseWriter, *http.Request)                     {}
func (stubCoreRoutes) ListLogicProcessRuns(http.ResponseWriter, *http.Request)                  {}
func (stubCoreRoutes) ListScopedLogicProcessRuns(http.ResponseWriter, *http.Request)            {}
func (stubCoreRoutes) GetLogicProcessRun(http.ResponseWriter, *http.Request)                    {}
func (stubCoreRoutes) SignalLogicProcess(http.ResponseWriter, *http.Request)                    {}
func (stubCoreRoutes) CancelLogicProcess(http.ResponseWriter, *http.Request)                    {}
func (stubCoreRoutes) ListLogicRevisions(http.ResponseWriter, *http.Request)                    {}
func (stubCoreRoutes) ListPendingLogicRevisions(http.ResponseWriter, *http.Request)             {}
func (stubCoreRoutes) GetLogicApprovalGate(http.ResponseWriter, *http.Request)                  {}
func (stubCoreRoutes) SetLogicApprovalGate(http.ResponseWriter, *http.Request)                  {}
func (stubCoreRoutes) RestoreLogicDraftRevision(http.ResponseWriter, *http.Request)             {}
func (stubCoreRoutes) ApproveLogicRevision(http.ResponseWriter, *http.Request)                  {}
func (stubCoreRoutes) RejectLogicRevision(http.ResponseWriter, *http.Request)                   {}
func (stubCoreRoutes) WithdrawLogicRevision(http.ResponseWriter, *http.Request)                 {}
func (stubCoreRoutes) RequestLogicLiveRestore(http.ResponseWriter, *http.Request)               {}
func (stubCoreRoutes) ValidateLogicBundle(http.ResponseWriter, *http.Request)                   {}
func (stubCoreRoutes) GetLogicPlatformDefault(http.ResponseWriter, *http.Request)               {}
func (stubCoreRoutes) ListAllDecisionTables(http.ResponseWriter, *http.Request)                 {}
func (stubCoreRoutes) ListDecisionTables(http.ResponseWriter, *http.Request)                    {}
func (stubCoreRoutes) CreateDecisionTable(http.ResponseWriter, *http.Request)                   {}
func (stubCoreRoutes) GetDecisionTable(http.ResponseWriter, *http.Request)                      {}
func (stubCoreRoutes) UpdateDecisionTable(http.ResponseWriter, *http.Request)                   {}
func (stubCoreRoutes) DeleteDecisionTable(http.ResponseWriter, *http.Request)                   {}
func (stubCoreRoutes) EvaluateDecisionTable(http.ResponseWriter, *http.Request)                 {}
func (stubCoreRoutes) EvaluateDecisionDraft(http.ResponseWriter, *http.Request)                 {}
func (stubCoreRoutes) SimulateLogic(http.ResponseWriter, *http.Request)                         {}
func (stubCoreRoutes) ExecuteLogic(http.ResponseWriter, *http.Request)                          {}
func (stubCoreRoutes) ListLogicExecutions(http.ResponseWriter, *http.Request)                   {}
func (stubCoreRoutes) GetLogicExecution(http.ResponseWriter, *http.Request)                     {}
func (stubCoreRoutes) UnpublishLogic(http.ResponseWriter, *http.Request)                        {}
func (stubCoreRoutes) ListRulePlaces(http.ResponseWriter, *http.Request)                        {}
func (stubCoreRoutes) GetRuleGuide(http.ResponseWriter, *http.Request)                          {}
func (stubCoreRoutes) TryRule(http.ResponseWriter, *http.Request)                               {}
func (stubCoreRoutes) ListRecordDecisions(http.ResponseWriter, *http.Request)                   {}
func (stubCoreRoutes) GetRecordFields(http.ResponseWriter, *http.Request)                       {}
func (stubCoreRoutes) ListFeatureFlagRevisions(http.ResponseWriter, *http.Request)              {}
func (stubCoreRoutes) SubmitFeatureFlagBundle(http.ResponseWriter, *http.Request)               {}
func (stubCoreRoutes) ApproveFeatureFlagRevision(http.ResponseWriter, *http.Request)            {}
func (stubCoreRoutes) RejectFeatureFlagRevision(http.ResponseWriter, *http.Request)             {}
func (stubCoreRoutes) RequestFeatureFlagLiveRestore(http.ResponseWriter, *http.Request)         {}
func (stubCoreRoutes) ListPlatformFeatureFlagRevisions(http.ResponseWriter, *http.Request)      {}
func (stubCoreRoutes) SubmitPlatformFeatureFlagBundle(http.ResponseWriter, *http.Request)       {}
func (stubCoreRoutes) ApprovePlatformFeatureFlagRevision(http.ResponseWriter, *http.Request)    {}
func (stubCoreRoutes) RejectPlatformFeatureFlagRevision(http.ResponseWriter, *http.Request)     {}
func (stubCoreRoutes) RequestPlatformFeatureFlagLiveRestore(http.ResponseWriter, *http.Request) {}
func (stubCoreRoutes) EvaluateLayout(http.ResponseWriter, *http.Request)                        {}
func (stubCoreRoutes) GetWorkflowSharing(http.ResponseWriter, *http.Request)                    {}
func (stubCoreRoutes) SetWorkflowSharingVisibility(http.ResponseWriter, *http.Request)          {}
func (stubCoreRoutes) AddWorkflowSharingCollaborator(http.ResponseWriter, *http.Request)        {}
func (stubCoreRoutes) UpdateWorkflowSharingCollaborator(http.ResponseWriter, *http.Request)     {}
func (stubCoreRoutes) RemoveWorkflowSharingCollaborator(http.ResponseWriter, *http.Request)     {}
func (stubCoreRoutes) SetWorkflowSharingLink(http.ResponseWriter, *http.Request)                {}
func (stubCoreRoutes) PreviewExpression(http.ResponseWriter, *http.Request)                     {}
func (stubCoreRoutes) ListExpressionFunctions(http.ResponseWriter, *http.Request)               {}
func (stubCoreRoutes) ExecuteNode(http.ResponseWriter, *http.Request)                           {}
func (stubCoreRoutes) MountResourceRoutes(chi.Router)                                           {}

func TestMountCore_registersWorkflowListRoute(t *testing.T) {
	r := chi.NewRouter()
	MountCore(r, stubCoreRoutes{})

	req := httptest.NewRequest(http.MethodGet, "/tenants/tenant-1/workflows", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code == http.StatusNotFound {
		t.Fatal("expected /{tenantId}/workflows route to be registered")
	}
}

func TestMountHandlersCoverage_ExecutionsRoute(t *testing.T) {
	r := chi.NewRouter()
	MountCore(r, stubCoreRoutes{})

	req := httptest.NewRequest(http.MethodGet, "/tenants/tenant-1/executions", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code == http.StatusNotFound {
		t.Fatal("expected executions route at /{tenantId}/executions")
	}
}
