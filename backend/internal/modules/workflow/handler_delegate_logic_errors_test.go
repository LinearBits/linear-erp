package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	workflowlogic "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/logic"
	revisionshandlers "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/revisions"
	workflowlifecycle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/lifecycle"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func failedPublishValidation() error {
	return &workflowlifecycle.PublishValidationError{Report: workflowlifecycle.ValidationReport{
		Valid: false,
		Checks: []workflowlifecycle.ValidationCheck{
			{ID: "catalog", Label: "Catalog entry", Status: workflowlifecycle.StatusPass},
			{ID: "jdm_valid", Label: "Decision tables are valid", Status: workflowlifecycle.StatusFail, Detail: "row 3: unknown operator"},
			{ID: "golden_fixtures", Label: "Golden fixtures", Status: workflowlifecycle.StatusFail},
		},
	}}
}

// errorBody is the standard error envelope.
type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Status  int    `json:"status"`
		Details struct {
			Validation   workflowlifecycle.ValidationReport `json:"validation"`
			FailedChecks []string                           `json:"failedChecks"`
		} `json:"details"`
	} `json:"error"`
	Data json.RawMessage `json:"data"`
}

func decodeErrorBody(t *testing.T, rec *httptest.ResponseRecorder) errorBody {
	t.Helper()
	var body errorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	return body
}

func TestRespondAPIError_ClassifiesErrors(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{"failed publish validation", failedPublishValidation(), http.StatusUnprocessableEntity, "validation_error"},
		{"wrapped publish validation", fmt.Errorf("submit: %w", failedPublishValidation()), http.StatusUnprocessableEntity, "validation_error"},
		{"repository not found", errNotFound, http.StatusNotFound, "not_found"},
		{"typed validation", apperr.Validation("decision table content is empty"), http.StatusUnprocessableEntity, "validation_error"},
		{"typed conflict", apperr.Conflict("the graph changed since it was loaded"), http.StatusConflict, "conflict"},
		{"typed bad request", apperr.BadRequest("invalid JSON payload"), http.StatusBadRequest, "bad_request"},
		{"unclassified failure", errors.New("connection reset by peer"), http.StatusInternalServerError, "internal_error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			respondAPIError(rec, httptest.NewRequest(http.MethodPost, "/", nil), tt.err)
			body := decodeErrorBody(t, rec)
			if rec.Code != tt.wantStatus || body.Error.Code != tt.wantCode || body.Error.Status != tt.wantStatus {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			if len(body.Data) != 0 {
				t.Fatalf("an error has no data envelope: %s", rec.Body.String())
			}
		})
	}
}

// publishRejectingLogic fails every publish with a validation report;
// submitRejectingRevisions does the same for submit.
type publishRejectingLogic struct{ workflowlogic.LogicService }

func (publishRejectingLogic) PublishLogic(context.Context, string, string) (any, error) {
	return nil, failedPublishValidation()
}

type submitRejectingRevisions struct {
	revisionshandlers.RevisionService
}

func (submitRejectingRevisions) SubmitLogicForApproval(context.Context, string, string) (*coderevision.Revision, error) {
	return nil, failedPublishValidation()
}

// Publish and submit run the same checks; a rule that fails them must be
// reported the same way by both, with the report a client can render.
func TestPublishAndSubmit_ReportAFailedValidationTheSameWay(t *testing.T) {
	allow := func(context.Context) error { return nil }
	tenantOK := func(*http.Request) error { return nil }
	logicHTTP := workflowlogic.NewLogicHTTP(workflowlogic.LogicHTTPDeps{
		Svc: publishRejectingLogic{}, VerifyTenant: tenantOK, CheckLogicPublish: allow,
		RespondErr: respondAPIError, ErrNotFound: errNotFound,
	})
	revisionsHTTP := revisionshandlers.NewHTTP(revisionshandlers.HTTPDeps{
		Svc: submitRejectingRevisions{}, VerifyTenant: tenantOK, CheckLogicPublish: allow,
		RespondErr: respondAPIError, ErrNotFound: errNotFound,
	})
	router := chi.NewRouter()
	router.Post("/logic/{logicKey}/publish", logicHTTP.PublishLogic)
	router.Post("/logic/{logicKey}/submit", revisionsHTTP.SubmitLogicForApproval)

	for _, path := range []string{"/logic/pricing.resolve/publish", "/logic/pricing.resolve/submit"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, nil))
		body := decodeErrorBody(t, rec)
		if rec.Code != http.StatusUnprocessableEntity || body.Error.Code != "validation_error" {
			t.Fatalf("%s: status=%d body=%s", path, rec.Code, rec.Body.String())
		}
		report := body.Error.Details.Validation
		if report.Valid || len(report.Checks) != 3 || report.Checks[1].ID != "jdm_valid" || report.Checks[1].Detail != "row 3: unknown operator" {
			t.Fatalf("%s: the report must travel in error.details.validation: %s", path, rec.Body.String())
		}
		if got := body.Error.Details.FailedChecks; len(got) != 2 || got[0] != "jdm_valid" || got[1] != "golden_fixtures" {
			t.Fatalf("%s: failedChecks=%v", path, got)
		}
		if body.Error.Message == "" {
			t.Fatalf("%s: missing message: %s", path, rec.Body.String())
		}
	}
}
