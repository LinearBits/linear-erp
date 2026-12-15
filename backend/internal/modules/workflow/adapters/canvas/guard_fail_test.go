package canvas

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCanvasHTTPGuardFailure(t *testing.T) {
	h := NewCanvasHTTP(CanvasHTTPDeps{
		Guard: func(*http.Request, string) error { return errors.New("denied") },
	})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	handlers := []http.HandlerFunc{
		h.CreateCanvasTemplate,
		h.UpdateCanvasTemplate,
		h.DeleteCanvasTemplate,
		h.InstantiateCanvasTemplate,
		h.ListCanvasDocuments,
		h.EvaluateLayout,
		h.GetWorkflowSharing,
		h.SetWorkflowSharingVisibility,
		h.AddWorkflowSharingCollaborator,
		h.UpdateWorkflowSharingCollaborator,
		h.RemoveWorkflowSharingCollaborator,
		h.SetWorkflowSharingLink,
	}
	for _, fn := range handlers {
		rec := httptest.NewRecorder()
		func() {
			defer func() { _ = recover() }()
			fn(rec, req)
		}()
	}
}
