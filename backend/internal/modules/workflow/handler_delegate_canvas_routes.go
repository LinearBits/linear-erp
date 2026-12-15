package workflow

import (
	"net/http"

	workflowcanvas "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/canvas"
)

type canvasHTTPHandler func(*workflowcanvas.CanvasHTTP, http.ResponseWriter, *http.Request)

func (h *Handler) forwardCanvasHTTP(w http.ResponseWriter, r *http.Request, fn canvasHTTPHandler) {
	fn(h.canvasHTTP(), w, r)
}

func (h *Handler) CreateCanvasTemplate(w http.ResponseWriter, r *http.Request) {
	h.forwardCanvasHTTP(w, r, (*workflowcanvas.CanvasHTTP).CreateCanvasTemplate)
}

func (h *Handler) UpdateCanvasTemplate(w http.ResponseWriter, r *http.Request) {
	h.forwardCanvasHTTP(w, r, (*workflowcanvas.CanvasHTTP).UpdateCanvasTemplate)
}

func (h *Handler) DeleteCanvasTemplate(w http.ResponseWriter, r *http.Request) {
	h.forwardCanvasHTTP(w, r, (*workflowcanvas.CanvasHTTP).DeleteCanvasTemplate)
}

func (h *Handler) InstantiateCanvasTemplate(w http.ResponseWriter, r *http.Request) {
	h.forwardCanvasHTTP(w, r, (*workflowcanvas.CanvasHTTP).InstantiateCanvasTemplate)
}

func (h *Handler) ListCanvasDocuments(w http.ResponseWriter, r *http.Request) {
	h.forwardCanvasHTTP(w, r, (*workflowcanvas.CanvasHTTP).ListCanvasDocuments)
}

func (h *Handler) EvaluateLayout(w http.ResponseWriter, r *http.Request) {
	h.forwardCanvasHTTP(w, r, (*workflowcanvas.CanvasHTTP).EvaluateLayout)
}

func (h *Handler) GetWorkflowSharing(w http.ResponseWriter, r *http.Request) {
	h.forwardCanvasHTTP(w, r, (*workflowcanvas.CanvasHTTP).GetWorkflowSharing)
}

func (h *Handler) SetWorkflowSharingVisibility(w http.ResponseWriter, r *http.Request) {
	h.forwardCanvasHTTP(w, r, (*workflowcanvas.CanvasHTTP).SetWorkflowSharingVisibility)
}

func (h *Handler) AddWorkflowSharingCollaborator(w http.ResponseWriter, r *http.Request) {
	h.forwardCanvasHTTP(w, r, (*workflowcanvas.CanvasHTTP).AddWorkflowSharingCollaborator)
}

func (h *Handler) UpdateWorkflowSharingCollaborator(w http.ResponseWriter, r *http.Request) {
	h.forwardCanvasHTTP(w, r, (*workflowcanvas.CanvasHTTP).UpdateWorkflowSharingCollaborator)
}

func (h *Handler) RemoveWorkflowSharingCollaborator(w http.ResponseWriter, r *http.Request) {
	h.forwardCanvasHTTP(w, r, (*workflowcanvas.CanvasHTTP).RemoveWorkflowSharingCollaborator)
}

func (h *Handler) SetWorkflowSharingLink(w http.ResponseWriter, r *http.Request) {
	h.forwardCanvasHTTP(w, r, (*workflowcanvas.CanvasHTTP).SetWorkflowSharingLink)
}
