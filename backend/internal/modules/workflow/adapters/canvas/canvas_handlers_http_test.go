package canvas

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

type stubCanvasService struct{}

func (stubCanvasService) CanvasCatalog(context.Context) CanvasCatalogResponse {
	return CanvasCatalogResponse{
		Nodes:    []NodeCatalogEntry{{Key: "noop", Kind: "action", Category: "core", Title: "No-op"}},
		Triggers: []TriggerCatalogEntry{{Type: "manual", Title: "Manual", Category: "core"}},
		Logic:    []LogicCatalogEntry{{Key: "demo.logic", Title: "Demo", Module: "core", Representation: "graph"}},
	}
}

func (stubCanvasService) CanvasDocuments(_ context.Context, filter CanvasDocumentsFilter) (CanvasDocumentsPage, error) {
	return CanvasDocumentsPage{
		Documents: []CanvasDocumentSummary{{ID: "wf-1", Name: "Order flow", Kind: "workflow"}},
		Meta:      wftypes.ListWorkflowsMeta{Total: 41, Page: filter.Page, Size: filter.Size},
	}, nil
}

func (stubCanvasService) CreateTemplate(_ context.Context, _ wftypes.CreateTemplateRequest) (*wftypes.WorkflowTemplate, error) {
	return nil, nil
}

func (stubCanvasService) UpdateTemplate(_ context.Context, _ string, _ wftypes.UpdateTemplateRequest) (*wftypes.WorkflowTemplate, error) {
	return nil, nil
}

func (stubCanvasService) DeleteTemplate(_ context.Context, _ string) error { return nil }

func (stubCanvasService) CreateWorkflowFromCanvasTemplate(_ context.Context, _ string, _ wftypes.InstantiateTemplateRequest) (*wftypes.Workflow, error) {
	return nil, nil
}

func (stubCanvasService) EvaluateLayout(_ context.Context, _ LayoutEvaluateRequest) (LayoutEvaluateResponse, error) {
	return LayoutEvaluateResponse{}, nil
}

func (stubCanvasService) GetShareSettings(_ context.Context, _ string) (ShareSettings, error) {
	return ShareSettings{}, nil
}

func (stubCanvasService) SetShareVisibility(_ context.Context, _, _ string) (ShareSettings, error) {
	return ShareSettings{}, nil
}

func (stubCanvasService) AddShareCollaborator(_ context.Context, _, _, _ string) (ShareSettings, error) {
	return ShareSettings{}, nil
}

func (stubCanvasService) UpdateShareCollaborator(_ context.Context, _, _, _ string) (ShareSettings, error) {
	return ShareSettings{}, nil
}

func (stubCanvasService) RemoveShareCollaborator(_ context.Context, _, _ string) (ShareSettings, error) {
	return ShareSettings{}, nil
}

func (stubCanvasService) SetShareLink(_ context.Context, _ string, _ bool, _ *time.Time) (ShareSettings, error) {
	return ShareSettings{}, nil
}

var _ CanvasService = stubCanvasService{}

func testCanvasHTTP() *CanvasHTTP {
	return NewCanvasHTTP(CanvasHTTPDeps{
		Svc: stubCanvasService{},
		Guard: func(*http.Request, string) error {
			return nil
		},
		VerifyTenant: func(*http.Request) error { return nil },
		RespondErr:   platformhttp.RespondError,
	})
}

func TestListCanvasDocuments_HTTP(t *testing.T) {
	h := testCanvasHTTP()
	r := chi.NewRouter()
	r.Get("/tenants/{tenantId}/canvas/documents", h.ListCanvasDocuments)

	req := httptest.NewRequest(http.MethodGet, "/tenants/tenant-1/canvas/documents?page=2&size=20", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var env struct {
		Data struct {
			Documents []map[string]any          `json:"documents"`
			Meta      wftypes.ListWorkflowsMeta `json:"meta"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(env.Data.Documents) != 1 {
		t.Fatalf("unexpected documents: %#v", env.Data)
	}
	if want := (wftypes.ListWorkflowsMeta{Total: 41, Page: 2, Size: 20}); env.Data.Meta != want {
		t.Fatalf("meta = %+v, want %+v", env.Data.Meta, want)
	}
}
