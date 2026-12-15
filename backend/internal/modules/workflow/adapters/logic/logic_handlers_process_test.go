package logic

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/go-chi/chi/v5"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

// processServiceSpy records what the process handlers pass to the service and
// answers with the configured results.
type processServiceSpy struct {
	stubLogicService
	signals   []SignalLogicProcessRequest
	signalRun string
	signalErr error
	queries   []ProcessRunListQuery
	page      any
	listErr   error
	cancelErr error
}

func (s *processServiceSpy) SignalLogicProcess(_ context.Context, runID string, req SignalLogicProcessRequest) (any, error) {
	s.signalRun = runID
	s.signals = append(s.signals, req)
	return map[string]any{"id": runID, "status": "success"}, s.signalErr
}

func (s *processServiceSpy) ListLogicProcessRuns(_ context.Context, query ProcessRunListQuery) (any, error) {
	s.queries = append(s.queries, query)
	return s.page, s.listErr
}

func (s *processServiceSpy) CancelLogicProcess(context.Context, string) (any, error) {
	return map[string]any{"status": "cancelled"}, s.cancelErr
}

func processHTTP(svc LogicService) *LogicHTTP {
	return NewLogicHTTP(LogicHTTPDeps{
		Svc:            svc,
		VerifyTenant:   func(*http.Request) error { return nil },
		CheckLogicView: func(context.Context) error { return nil },
		CheckLogicEdit: func(context.Context) error { return nil },
		RespondErr:     platformhttp.RespondError,
		DecodeJSON:     platformhttp.DecodeJSON,
	})
}

// serveProcess routes one request to handler and returns the status and the
// decoded JSON body.
func serveProcess(t *testing.T, method, route, target, body string, handler http.HandlerFunc) (int, map[string]any) {
	t.Helper()
	r := chi.NewRouter()
	r.Method(method, route, handler)
	req := httptest.NewRequest(method, target, bytes.NewBufferString(body))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	var decoded map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("%s %s: body is not JSON: %s", method, target, rec.Body.String())
	}
	return rec.Code, decoded
}

const (
	signalRoute  = "/tenants/{tenantId}/logic-processes/{runId}/signal"
	signalTarget = "/tenants/tenant-1/logic-processes/run-1/signal"
)

// The signal body is {signalName, waitNodeId?, payload?} and nothing else. A
// drifting client (the studio posted a flat {signal, decision}) used to be
// decoded leniently into an empty request and resumed the run with no
// decision.
func TestSignalLogicProcess_RejectsBodiesThatAreNotASignalRequest(t *testing.T) {
	for _, tc := range []struct {
		name, body    string
		unknownFields []any
	}{
		{name: "flat signal and decision", body: `{"signal":"approval","decision":"approved"}`, unknownFields: []any{"decision", "signal"}},
		{name: "extra field beside a valid request", body: `{"signalName":"approval.decision","payload":{},"decision":"approved"}`, unknownFields: []any{"decision"}},
		{name: "wrong case", body: `{"signalname":"approval.decision"}`, unknownFields: []any{"signalname"}},
		{name: "no signal name", body: `{"payload":{"decision":"approved"}}`},
		{name: "blank signal name", body: `{"signalName":"  "}`},
		{name: "null signal name", body: `{"signalName":null}`},
		{name: "signal name is not a string", body: `{"signalName":7}`},
		{name: "blank wait node id", body: `{"signalName":"approval.decision","waitNodeId":" "}`},
		{name: "null wait node id", body: `{"signalName":"approval.decision","waitNodeId":null}`},
		{name: "wait node id is not a string", body: `{"signalName":"approval.decision","waitNodeId":2}`},
		{name: "wait node id in another case", body: `{"signalName":"approval.decision","waitNodeID":"wait"}`, unknownFields: []any{"waitNodeID"}},
		{name: "payload is a string", body: `{"signalName":"approval.decision","payload":"approved"}`},
		{name: "payload is an array", body: `{"signalName":"approval.decision","payload":["approved"]}`},
		{name: "body is not an object", body: `["approval.decision"]`},
		{name: "empty body", body: ``},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &processServiceSpy{}
			status, body := serveProcess(t, http.MethodPost, signalRoute, signalTarget, tc.body, processHTTP(svc).SignalLogicProcess)
			if status != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body=%v", status, body)
			}
			if len(svc.signals) != 0 {
				t.Fatalf("the run was signalled with %+v", svc.signals)
			}
			errBody, _ := body["error"].(map[string]any)
			if errBody["code"] != string(apperr.CodeBadRequest) {
				t.Fatalf("error = %v, want a typed bad_request", body)
			}
			if tc.unknownFields != nil {
				details, _ := errBody["details"].(map[string]any)
				if !reflect.DeepEqual(details["unknownFields"], tc.unknownFields) {
					t.Fatalf("error details = %v, want unknownFields %v", errBody["details"], tc.unknownFields)
				}
			}
		})
	}
}

func TestSignalLogicProcess_PassesTheSignalToTheRun(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       SignalLogicProcessRequest
	}{
		{
			name: "decision in payload",
			body: `{"signalName":"approval.decision","payload":{"decision":"rejected","reason":"over budget"}}`,
			want: SignalLogicProcessRequest{SignalName: "approval.decision", Payload: map[string]any{"decision": "rejected", "reason": "over budget"}},
		},
		{
			name: "the wait step the caller answers",
			body: `{"signalName":"approval.decision","waitNodeId":"level-1","payload":{"decision":"approved"}}`,
			want: SignalLogicProcessRequest{SignalName: "approval.decision", WaitNodeID: "level-1", Payload: map[string]any{"decision": "approved"}},
		},
		{name: "no payload", body: `{"signalName":"session.recount"}`, want: SignalLogicProcessRequest{SignalName: "session.recount"}},
		{name: "null payload", body: `{"signalName":"session.recount","payload":null}`, want: SignalLogicProcessRequest{SignalName: "session.recount"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &processServiceSpy{}
			status, body := serveProcess(t, http.MethodPost, signalRoute, signalTarget, tc.body, processHTTP(svc).SignalLogicProcess)
			if status != http.StatusOK {
				t.Fatalf("status = %d, body=%v", status, body)
			}
			if svc.signalRun != "run-1" || len(svc.signals) != 1 || !reflect.DeepEqual(svc.signals[0], tc.want) {
				t.Fatalf("service got run=%q signals=%+v, want %+v", svc.signalRun, svc.signals, tc.want)
			}
			if data, _ := body["data"].(map[string]any); data["id"] != "run-1" {
				t.Fatalf("response = %v, want the run in the data envelope", body)
			}
		})
	}
}

// A signal the run is not waiting for, and a cancel of a finished run, are
// conflicts for the client to resolve, not server errors.
func TestProcessHandlers_ReportInvalidRunStateAsConflict(t *testing.T) {
	conflict := apperr.Conflict(`process run is waiting for signal "approval.decision", not "session.recount"`).
		WithDetails(map[string]any{"waitNodeId": "wait", "waitSignalName": "approval.decision"})
	svc := &processServiceSpy{signalErr: conflict, cancelErr: apperr.Conflict("process run already finished (status success)")}
	h := processHTTP(svc)

	status, body := serveProcess(t, http.MethodPost, signalRoute, signalTarget, `{"signalName":"session.recount"}`, h.SignalLogicProcess)
	errBody, _ := body["error"].(map[string]any)
	details, _ := errBody["details"].(map[string]any)
	if status != http.StatusConflict || errBody["code"] != string(apperr.CodeConflict) ||
		details["waitSignalName"] != "approval.decision" || details["waitNodeId"] != "wait" {
		t.Fatalf("signal: status=%d body=%v, want 409 naming the awaited step and signal", status, body)
	}

	status, body = serveProcess(t, http.MethodPost, "/tenants/{tenantId}/logic-processes/{runId}/cancel",
		"/tenants/tenant-1/logic-processes/run-1/cancel", "", h.CancelLogicProcess)
	errBody, _ = body["error"].(map[string]any)
	if status != http.StatusConflict || errBody["code"] != string(apperr.CodeConflict) {
		t.Fatalf("cancel: status=%d body=%v, want 409", status, body)
	}
}

func TestListProcessRuns_ReadsThePageQuery(t *testing.T) {
	page := map[string]any{"runs": []any{map[string]any{"id": "run-9"}}, "nextCursor": "next-page"}
	for _, tc := range []struct {
		name, route, target string
		handler             func(*LogicHTTP) http.HandlerFunc
		want                ProcessRunListQuery
	}{
		{
			name:    "scoped list",
			route:   "/tenants/{tenantId}/logic-processes/runs",
			target:  "/tenants/tenant-1/logic-processes/runs?status=waiting&logicKey=approval.route&limit=7&cursor=abc",
			handler: func(h *LogicHTTP) http.HandlerFunc { return h.ListScopedLogicProcessRuns },
			want:    ProcessRunListQuery{LogicKey: "approval.route", Status: "waiting", Limit: 7, Cursor: "abc"},
		},
		{
			name:    "list of one logic key",
			route:   "/tenants/{tenantId}/logic/{logicKey}/process/runs",
			target:  "/tenants/tenant-1/logic/pos.session.close/process/runs?status=success&limit=10000000",
			handler: func(h *LogicHTTP) http.HandlerFunc { return h.ListLogicProcessRuns },
			want:    ProcessRunListQuery{LogicKey: "pos.session.close", Status: "success", Limit: 10000000},
		},
		{
			name:    "unreadable limit falls back to the default page size",
			route:   "/tenants/{tenantId}/logic-processes/runs",
			target:  "/tenants/tenant-1/logic-processes/runs?limit=many",
			handler: func(h *LogicHTTP) http.HandlerFunc { return h.ListScopedLogicProcessRuns },
			want:    ProcessRunListQuery{},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &processServiceSpy{page: page}
			status, body := serveProcess(t, http.MethodGet, tc.route, tc.target, "", tc.handler(processHTTP(svc)))
			if status != http.StatusOK || len(svc.queries) != 1 || svc.queries[0] != tc.want {
				t.Fatalf("status=%d queries=%+v, want %+v", status, svc.queries, tc.want)
			}
			if !reflect.DeepEqual(body["data"], page) {
				t.Fatalf("response = %v, want the page in the data envelope", body)
			}
		})
	}
}

func TestListProcessRuns_ReportsBadQueriesAsBadRequest(t *testing.T) {
	svc := &processServiceSpy{listErr: apperr.BadRequest(`unknown process run status "done"`)}
	status, body := serveProcess(t, http.MethodGet, "/tenants/{tenantId}/logic-processes/runs",
		"/tenants/tenant-1/logic-processes/runs?status=done", "", processHTTP(svc).ListScopedLogicProcessRuns)
	if status != http.StatusBadRequest {
		t.Fatalf("status=%d body=%v, want 400", status, body)
	}
}
