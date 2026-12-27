package workflow

import (
	"net/http"

	workflowlogic "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/logic"
)

type logicHTTPHandler func(*workflowlogic.LogicHTTP, http.ResponseWriter, *http.Request)

func (h *Handler) forwardLogicHTTP(w http.ResponseWriter, r *http.Request, fn logicHTTPHandler) {
	fn(h.logicHTTP(), w, r)
}

func (h *Handler) SimulateLogic(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).SimulateLogic)
}

func (h *Handler) ExecuteLogic(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).ExecuteLogic)
}

func (h *Handler) ListLogicExecutions(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).ListLogicExecutions)
}

func (h *Handler) GetLogicExecution(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).GetLogicExecution)
}

func (h *Handler) GetLogicBundle(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).GetLogicBundle)
}

func (h *Handler) PatchLogicEntityLinks(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).PatchLogicEntityLinks)
}

func (h *Handler) UpsertLogicGraph(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).UpsertLogicGraph)
}

func (h *Handler) ResetLogicSteps(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).ResetLogicSteps)
}

func (h *Handler) UnpublishLogic(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).UnpublishLogic)
}

func (h *Handler) ListRulePlaces(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).ListRulePlaces)
}

func (h *Handler) GetRuleGuide(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).GetRuleGuide)
}

func (h *Handler) TryRule(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).TryRule)
}

func (h *Handler) ListRecordDecisions(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).ListRecordDecisions)
}

func (h *Handler) PublishLogic(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).PublishLogic)
}

func (h *Handler) ListLogicRevisions(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).ListLogicRevisions)
}

func (h *Handler) ListLogicTemplates(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).ListLogicTemplates)
}

func (h *Handler) ExportLogicBundle(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).ExportLogicBundle)
}

func (h *Handler) ImportLogicBundle(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).ImportLogicBundle)
}

func (h *Handler) SaveLogicBundleTemplate(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).SaveLogicBundleTemplate)
}

func (h *Handler) InstallLogicTemplate(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).InstallLogicTemplate)
}

func (h *Handler) UpdateLogicTemplate(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).UpdateLogicTemplate)
}

func (h *Handler) DeleteLogicTemplate(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).DeleteLogicTemplate)
}

func (h *Handler) ValidateLogicBundle(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).ValidateLogicBundle)
}

func (h *Handler) GetLogicPlatformDefault(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).GetLogicPlatformDefault)
}

func (h *Handler) StartLogicProcess(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).StartLogicProcess)
}

func (h *Handler) ListScopedLogicProcessRuns(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).ListScopedLogicProcessRuns)
}

func (h *Handler) ListLogicProcessRuns(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).ListLogicProcessRuns)
}

func (h *Handler) GetLogicProcessRun(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).GetLogicProcessRun)
}

func (h *Handler) SignalLogicProcess(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).SignalLogicProcess)
}

func (h *Handler) CancelLogicProcess(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).CancelLogicProcess)
}

func (h *Handler) ListPlatformLogicCatalog(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).ListPlatformLogicCatalog)
}

func (h *Handler) GetPlatformLogicBundle(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).GetPlatformLogicBundle)
}

func (h *Handler) ValidatePlatformLogicBundle(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).ValidatePlatformLogicBundle)
}

func (h *Handler) ListLogicCatalog(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).ListLogicCatalog)
}

func (h *Handler) ListAllDecisionTables(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).ListAllDecisionTables)
}

func (h *Handler) ListDecisionTables(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).ListDecisionTables)
}

func (h *Handler) CreateDecisionTable(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).CreateDecisionTable)
}

func (h *Handler) GetDecisionTable(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).GetDecisionTable)
}

func (h *Handler) UpdateDecisionTable(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).UpdateDecisionTable)
}

func (h *Handler) DeleteDecisionTable(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).DeleteDecisionTable)
}

func (h *Handler) EvaluateDecisionTable(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).EvaluateDecisionTable)
}

func (h *Handler) EvaluateDecisionDraft(w http.ResponseWriter, r *http.Request) {
	h.forwardLogicHTTP(w, r, (*workflowlogic.LogicHTTP).EvaluateDecisionDraft)
}
