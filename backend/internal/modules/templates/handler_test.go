package templates

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	templateshttp "github.com/LinearBits/linear-erp/internal/modules/templates/handlers/http"
	templatetypes "github.com/LinearBits/linear-erp/internal/modules/templates/types"
	"github.com/LinearBits/linear-erp/internal/pkg/templateengine"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

type mockTemplatesService struct {
	crud.Service
}

func (m *mockTemplatesService) RenderDocument(context.Context, templatetypes.RenderDocumentRequest) (*templatetypes.RenderedDocument, error) {
	return &templatetypes.RenderedDocument{HTML: "<p>ok</p>"}, nil
}
func (m *mockTemplatesService) StandardTemplate() string { return "standard" }
func (m *mockTemplatesService) PreviewContent(context.Context, string, string) (*templatetypes.RenderedDocument, error) {
	return &templatetypes.RenderedDocument{HTML: "<p>preview</p>"}, nil
}
func (m *mockTemplatesService) ValidateContent(content string) error {
	if content == "" {
		return errors.New("content is required")
	}
	return nil
}
func (m *mockTemplatesService) ListPartials(context.Context, string, string) ([]templateengine.TemplatePartial, error) {
	return nil, nil
}
func (m *mockTemplatesService) UpsertPartial(context.Context, templateengine.TemplatePartial) error {
	return nil
}

func setupTestHandler() (*chi.Mux, *templateshttp.Routes) {
	svc := &mockTemplatesService{}
	h := templateshttp.NewRoutes(svc, authztest.RealAuthorizationPort())
	r := chi.NewRouter()
	h.Mount(r)
	return r, h
}

func TestHandleRender(t *testing.T) {
	router, _ := setupTestHandler()
	body, _ := json.Marshal(templatetypes.RenderDocumentRequest{Category: "invoice", EntityID: "inv-1"})
	req := httptest.NewRequest("POST", "/render", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(testutil.AdminContext(t))

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestHandleValidate(t *testing.T) {
	router, _ := setupTestHandler()
	body, _ := json.Marshal(map[string]string{"content": "hello {{name}}"})
	req := httptest.NewRequest("POST", "/validate", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(testutil.AdminContext(t))

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestHandleListPartials_EmptyReturnsArray(t *testing.T) {
	router, _ := setupTestHandler()
	req := httptest.NewRequest(http.MethodGet, "/partials", nil)
	req = req.WithContext(testutil.AdminContext(t))
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (body: %s)", rec.Code, rec.Body.String())
	}
	var response struct {
		Data []templateengine.TemplatePartial `json:"data"`
		Meta map[string]any                   `json:"meta"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Data == nil {
		t.Fatalf("expected an empty partials array, got %s", rec.Body.String())
	}
	if total, ok := response.Meta["total"].(float64); !ok || total != 0 {
		t.Fatalf("expected total 0, got %#v", response.Meta["total"])
	}
}
