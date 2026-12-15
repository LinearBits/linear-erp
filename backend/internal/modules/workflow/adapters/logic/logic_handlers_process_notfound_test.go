package logic

import (
	"context"
	"errors"
	"net/http"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

var errBareProcessNotFound = errors.New("workflow: not found")

// missingProcessService answers the start, signal and cancel of a process
// with err.
type missingProcessService struct {
	stubLogicService
	err error
}

func (s missingProcessService) StartLogicProcess(context.Context, string, StartLogicProcessRequest) (any, error) {
	return nil, s.err
}

func (s missingProcessService) SignalLogicProcess(context.Context, string, SignalLogicProcessRequest) (any, error) {
	return nil, s.err
}

func (s missingProcessService) CancelLogicProcess(context.Context, string) (any, error) {
	return nil, s.err
}

func missingProcessHTTP(err error) *LogicHTTP {
	return NewLogicHTTP(LogicHTTPDeps{
		Svc:            missingProcessService{err: err},
		VerifyTenant:   func(*http.Request) error { return nil },
		CheckLogicView: func(context.Context) error { return nil },
		CheckLogicEdit: func(context.Context) error { return nil },
		RespondErr:     platformhttp.RespondError,
		DecodeJSON:     platformhttp.DecodeJSON,
		ErrNotFound:    errBareProcessNotFound,
	})
}

func processErrorMessage(body map[string]any) string {
	errBody, _ := body["error"].(map[string]any)
	message, _ := errBody["message"].(string)
	return message
}

// A process route that misses its rule or its run says which one is missing:
// a bare repository not-found is named by the handler, and the service's own
// typed "process run <id> not found" passes through.
func TestProcessHandlers_NameTheMissingRuleOrRun(t *testing.T) {
	const (
		startRoute   = "/tenants/{tenantId}/logic/{logicKey}/process/start"
		startTarget  = "/tenants/tenant-1/logic/approval.route/process/start"
		cancelRoute  = "/tenants/{tenantId}/logic-processes/{runId}/cancel"
		cancelTarget = "/tenants/tenant-1/logic-processes/run-1/cancel"
	)
	bare := missingProcessHTTP(errBareProcessNotFound)
	tests := []struct {
		name, route, target, body string
		handler                   http.HandlerFunc
		want                      string
	}{
		{"start", startRoute, startTarget, `{}`, bare.StartLogicProcess, "logic rule not found"},
		{"signal", signalRoute, signalTarget, `{"signalName":"approval.decision"}`, bare.SignalLogicProcess, "process run not found"},
		{"cancel", cancelRoute, cancelTarget, ``, bare.CancelLogicProcess, "process run not found"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			status, body := serveProcess(t, http.MethodPost, tc.route, tc.target, tc.body, tc.handler)
			if status != http.StatusNotFound || processErrorMessage(body) != tc.want {
				t.Fatalf("status=%d body=%v, want 404 %q", status, body, tc.want)
			}
		})
	}

	typed := apperr.NotFound("process run", "run-1")
	status, body := serveProcess(t, http.MethodPost, signalRoute, signalTarget, `{"signalName":"approval.decision"}`,
		missingProcessHTTP(typed).SignalLogicProcess)
	if status != http.StatusNotFound || processErrorMessage(body) != typed.Message {
		t.Fatalf("status=%d body=%v, want the service's own message %q", status, body, typed.Message)
	}
}
