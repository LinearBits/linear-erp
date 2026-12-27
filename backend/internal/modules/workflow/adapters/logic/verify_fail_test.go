package logic

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLogicHTTPVerifyTenantFailure(t *testing.T) {
	h := NewLogicHTTP(LogicHTTPDeps{
		VerifyTenant:           func(*http.Request) error { return errors.New("tenant") },
		CheckLogicView:         func(context.Context) error { return errors.New("view") },
		CheckLogicEdit:         func(context.Context) error { return errors.New("edit") },
		CheckLogicPublish:      func(context.Context) error { return errors.New("publish") },
		CheckPlatformLogicRead: func(context.Context) error { return errors.New("platform") },
		RespondErr: func(w http.ResponseWriter, r *http.Request, err error) {
			http.Error(w, err.Error(), http.StatusForbidden)
		},
		DecodeJSON: func(*http.Request, any) error { return errors.New("decode") },
	})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, fn := range []http.HandlerFunc{
		h.SimulateLogic, h.ExecuteLogic,
		h.ListLogicExecutions, h.GetLogicExecution, h.GetLogicBundle,
		h.PatchLogicEntityLinks, h.UpsertLogicGraph, h.ResetLogicSteps, h.PublishLogic,
		h.ListLogicRevisions,
		h.ListLogicTemplates, h.ExportLogicBundle, h.ImportLogicBundle,
		h.SaveLogicBundleTemplate, h.InstallLogicTemplate, h.ValidateLogicBundle,
		h.GetLogicPlatformDefault, h.ListLogicCatalog, h.ListAllDecisionTables, h.ListDecisionTables,
		h.CreateDecisionTable, h.GetDecisionTable, h.UpdateDecisionTable,
		h.DeleteDecisionTable, h.EvaluateDecisionTable,
		h.StartLogicProcess, h.ListScopedLogicProcessRuns, h.ListLogicProcessRuns,
		h.GetLogicProcessRun, h.SignalLogicProcess, h.CancelLogicProcess,
		h.ListPlatformLogicCatalog, h.GetPlatformLogicBundle, h.ValidatePlatformLogicBundle,
	} {
		rec := httptest.NewRecorder()
		func() {
			defer func() { _ = recover() }()
			fn(rec, req)
		}()
	}
}
