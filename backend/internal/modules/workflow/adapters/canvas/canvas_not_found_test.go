package canvas

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

var errBareNotFound = errors.New("workflow: not found")

// missingCanvasService answers template and sharing calls with err.
type missingCanvasService struct {
	stubCanvasService
	err error
}

func (s missingCanvasService) DeleteTemplate(context.Context, string) error { return s.err }

func (s missingCanvasService) CreateWorkflowFromCanvasTemplate(context.Context, string, wftypes.InstantiateTemplateRequest) (*wftypes.Workflow, error) {
	return nil, s.err
}

func (s missingCanvasService) GetShareSettings(context.Context, string) (ShareSettings, error) {
	return ShareSettings{}, s.err
}

func missingCanvasRouter(err error) http.Handler {
	h := NewCanvasHTTP(CanvasHTTPDeps{
		Svc:          missingCanvasService{err: err},
		Guard:        func(*http.Request, string) error { return nil },
		VerifyTenant: func(*http.Request) error { return nil },
		RespondErr:   platformhttp.RespondError,
		ErrNotFound:  errBareNotFound,
	})
	r := chi.NewRouter()
	r.Delete("/canvas/templates/{id}", h.DeleteCanvasTemplate)
	r.Post("/canvas/templates/{id}/instantiate", h.InstantiateCanvasTemplate)
	r.Get("/workflows/{id}/sharing", h.GetWorkflowSharing)
	return r
}

// A missing canvas template used to be reported as "workflow not found". The
// template routes now name the template, the sharing routes the workflow, and
// a typed not-found keeps the message its service gave it.
func TestCanvasHandlers_NameTheMissingResource(t *testing.T) {
	bare := missingCanvasRouter(errBareNotFound)
	tests := []struct {
		method, path, body, want string
	}{
		{http.MethodDelete, "/canvas/templates/tpl-1", "", "workflow template not found"},
		{http.MethodPost, "/canvas/templates/tpl-1/instantiate", `{}`, "workflow template not found"},
		{http.MethodGet, "/workflows/wf-1/sharing", "", "workflow not found"},
	}
	for _, tc := range tests {
		rec := httptest.NewRecorder()
		bare.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)))
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"`+tc.want+`"`) {
			t.Errorf("%s %s: status=%d body=%s, want 404 %q", tc.method, tc.path, rec.Code, rec.Body.String(), tc.want)
		}
	}

	typed := missingCanvasRouter(apperr.NotFoundMsg("share link not found or disabled"))
	rec := httptest.NewRecorder()
	typed.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/workflows/wf-1/sharing", nil))
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "share link not found or disabled") {
		t.Fatalf("a typed not-found must keep its message: status=%d body=%s", rec.Code, rec.Body.String())
	}
}
