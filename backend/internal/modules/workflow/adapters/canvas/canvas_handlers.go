package canvas

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// CanvasService is the canvas API surface used by HTTP handlers.
type CanvasService interface {
	CanvasCatalog(ctx context.Context) CanvasCatalogResponse
	CanvasDocuments(ctx context.Context, filter CanvasDocumentsFilter) (CanvasDocumentsPage, error)
	CreateTemplate(ctx context.Context, req wftypes.CreateTemplateRequest) (*wftypes.WorkflowTemplate, error)
	UpdateTemplate(ctx context.Context, id string, req wftypes.UpdateTemplateRequest) (*wftypes.WorkflowTemplate, error)
	DeleteTemplate(ctx context.Context, id string) error
	CreateWorkflowFromCanvasTemplate(ctx context.Context, templateID string, req wftypes.InstantiateTemplateRequest) (*wftypes.Workflow, error)
	EvaluateLayout(ctx context.Context, req LayoutEvaluateRequest) (LayoutEvaluateResponse, error)
	GetShareSettings(ctx context.Context, workflowID string) (ShareSettings, error)
	SetShareVisibility(ctx context.Context, workflowID, visibility string) (ShareSettings, error)
	AddShareCollaborator(ctx context.Context, workflowID, email, role string) (ShareSettings, error)
	UpdateShareCollaborator(ctx context.Context, workflowID, userID, role string) (ShareSettings, error)
	RemoveShareCollaborator(ctx context.Context, workflowID, userID string) (ShareSettings, error)
	SetShareLink(ctx context.Context, workflowID string, enabled bool, expiresAt *time.Time) (ShareSettings, error)
}

// ShareMember is one collaborator on a shared workflow.
type ShareMember struct {
	UserID    string `json:"userId"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	AvatarURL string `json:"avatarUrl"`
	Role      string `json:"role"`
	AddedAt   string `json:"addedAt"`
}

// ShareSettings is the full sharing state for a workflow (the client replaces
// local state with this payload).
type ShareSettings struct {
	Visibility  string        `json:"visibility"`
	Members     []ShareMember `json:"members"`
	ShareLink   string        `json:"shareLink,omitempty"`
	LinkEnabled bool          `json:"linkEnabled"`
	// LinkExpiresAt is when the enabled link stops working (RFC 3339, UTC);
	// absent for a link without a deadline.
	LinkExpiresAt string `json:"linkExpiresAt,omitempty"`
}

// LayoutEvaluateNode is one node position input for layout evaluation.
type LayoutEvaluateNode struct {
	ID       string   `json:"id"`
	Width    float64  `json:"width"`
	Height   float64  `json:"height"`
	Position Position `json:"position"`
}

// Position is a 2D canvas coordinate.
type Position struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// LayoutEvaluateEdge connects two nodes for layout evaluation.
type LayoutEvaluateEdge struct {
	Source string `json:"source"`
	Target string `json:"target"`
}

// LayoutEvaluateRequest is the body for POST /layout/evaluate.
type LayoutEvaluateRequest struct {
	Nodes     []LayoutEvaluateNode `json:"nodes"`
	Edges     []LayoutEvaluateEdge `json:"edges"`
	Direction string               `json:"direction"`
	NodeSep   float64              `json:"nodeSep"`
	RankSep   float64              `json:"rankSep"`
}

// LayoutEvaluateResponse is the layout evaluation result.
type LayoutEvaluateResponse struct {
	Nodes []LayoutEvaluateNode `json:"nodes"`
}

// CanvasHTTPDeps bundles callbacks from the workflow handler layer.
type CanvasHTTPDeps struct {
	Svc                 CanvasService
	Guard               func(*http.Request, string) error
	VerifyTenant        func(*http.Request) error
	CheckViewPermission func(*http.Request) error
	RespondErr          func(http.ResponseWriter, *http.Request, error)
	// ErrNotFound is the repository's bare not-found error; handlers answer it
	// with a 404 that names the resource.
	ErrNotFound error
}

// CanvasHTTP serves canvas HTTP endpoints.
type CanvasHTTP struct {
	deps CanvasHTTPDeps
}

// NewCanvasHTTP constructs a canvas HTTP handler bundle.
func NewCanvasHTTP(deps CanvasHTTPDeps) *CanvasHTTP {
	return &CanvasHTTP{deps: deps}
}

// Resources a canvas endpoint can report as missing.
const (
	resourceTemplate = "workflow template"
	resourceWorkflow = "workflow"
)

// fail answers a failed request through the module's error mapper. A bare
// repository not-found is reported as a 404 naming the resource the endpoint
// serves; typed errors keep their own status and message.
func (h *CanvasHTTP) fail(w http.ResponseWriter, r *http.Request, err error, resource string) {
	if h.deps.ErrNotFound != nil && errors.Is(err, h.deps.ErrNotFound) {
		err = apperr.NotFoundMsg(resource + " not found")
	}
	h.deps.RespondErr(w, r, err)
}

func (h *CanvasHTTP) guard(w http.ResponseWriter, r *http.Request, action string) bool {
	if err := h.deps.Guard(r, action); err != nil {
		platformhttp.RespondError(w, r, err)
		return false
	}
	return true
}

// CreateCanvasTemplate handles POST /{tenantId}/canvas/templates.
func (h *CanvasHTTP) CreateCanvasTemplate(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "canvas_create_template")
	if !h.guard(w, r, plugincaps.ActionCreate) {
		return
	}
	var req wftypes.CreateTemplateRequest
	if err := platformhttp.DecodeJSON(r, &req); err != nil {
		platformhttp.RespondError(w, r, apperr.BadRequest("invalid request body"))
		return
	}
	if req.Name == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("name is required"))
		return
	}
	tpl, err := h.deps.Svc.CreateTemplate(r.Context(), req)
	if err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusCreated, tpl)
}

// UpdateCanvasTemplate handles PUT /{tenantId}/canvas/templates/{id}.
func (h *CanvasHTTP) UpdateCanvasTemplate(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "canvas_update_template")
	if !h.guard(w, r, plugincaps.ActionEdit) {
		return
	}
	var req wftypes.UpdateTemplateRequest
	if err := platformhttp.DecodeJSON(r, &req); err != nil {
		platformhttp.RespondError(w, r, apperr.BadRequest("invalid request body"))
		return
	}
	if req.Name == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("name is required"))
		return
	}
	tpl, err := h.deps.Svc.UpdateTemplate(r.Context(), chi.URLParam(r, "id"), req)
	if err != nil {
		h.fail(w, r, err, resourceTemplate)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, tpl)
}

// DeleteCanvasTemplate handles DELETE /{tenantId}/canvas/templates/{id}.
func (h *CanvasHTTP) DeleteCanvasTemplate(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "canvas_delete_template")
	if !h.guard(w, r, plugincaps.ActionDelete) {
		return
	}
	if err := h.deps.Svc.DeleteTemplate(r.Context(), chi.URLParam(r, "id")); err != nil {
		h.fail(w, r, err, resourceTemplate)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// InstantiateCanvasTemplate handles POST /{tenantId}/canvas/templates/{id}/instantiate.
func (h *CanvasHTTP) InstantiateCanvasTemplate(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "canvas_instantiate_template")
	if !h.guard(w, r, plugincaps.ActionCreate) {
		return
	}
	var req wftypes.InstantiateTemplateRequest
	if err := platformhttp.DecodeJSON(r, &req); err != nil {
		platformhttp.RespondError(w, r, apperr.BadRequest("invalid request body"))
		return
	}
	wf, err := h.deps.Svc.CreateWorkflowFromCanvasTemplate(r.Context(), chi.URLParam(r, "id"), req)
	if err != nil {
		h.fail(w, r, err, resourceTemplate)
		return
	}
	// The installer is told at once which steps address a role nobody holds.
	wftypes.DescribeForCaller(r.Context(), h.deps.Svc, wf)
	platformhttp.RespondJSON(w, http.StatusCreated, wf)
}

// ListCanvasDocuments handles GET /{tenantId}/canvas/documents.
func (h *CanvasHTTP) ListCanvasDocuments(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "canvas_documents")
	if !h.guard(w, r, plugincaps.ActionView) {
		return
	}
	page, err := h.deps.Svc.CanvasDocuments(r.Context(), ParseCanvasDocumentsFilter(r.URL.Query()))
	if err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	if page.Documents == nil {
		page.Documents = []CanvasDocumentSummary{}
	}
	platformhttp.RespondJSON(w, http.StatusOK, page)
}

// EvaluateLayout handles POST /{tenantId}/layout/evaluate.
func (h *CanvasHTTP) EvaluateLayout(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "evaluate_layout")
	if !h.guard(w, r, plugincaps.ActionView) {
		return
	}
	var req LayoutEvaluateRequest
	if err := platformhttp.DecodeJSON(r, &req); err != nil {
		platformhttp.RespondError(w, r, apperr.BadRequest("invalid request body"))
		return
	}
	res, err := h.deps.Svc.EvaluateLayout(r.Context(), req)
	if err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, res)
}

// GetWorkflowSharing handles GET /{tenantId}/workflows/{id}/sharing.
func (h *CanvasHTTP) GetWorkflowSharing(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "workflow_sharing_get")
	if !h.guard(w, r, plugincaps.ActionView) {
		return
	}
	settings, err := h.deps.Svc.GetShareSettings(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, err, resourceWorkflow)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, settings)
}

// SetWorkflowSharingVisibility handles PUT /{tenantId}/workflows/{id}/sharing/visibility.
func (h *CanvasHTTP) SetWorkflowSharingVisibility(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "workflow_sharing_visibility")
	if !h.guard(w, r, plugincaps.ActionEdit) {
		return
	}
	var req struct {
		Visibility string `json:"visibility"`
	}
	if err := platformhttp.DecodeJSON(r, &req); err != nil {
		platformhttp.RespondError(w, r, apperr.BadRequest("invalid request body"))
		return
	}
	settings, err := h.deps.Svc.SetShareVisibility(r.Context(), chi.URLParam(r, "id"), req.Visibility)
	if err != nil {
		h.fail(w, r, err, resourceWorkflow)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, settings)
}

// AddWorkflowSharingCollaborator handles POST /{tenantId}/workflows/{id}/sharing/collaborators.
func (h *CanvasHTTP) AddWorkflowSharingCollaborator(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "workflow_sharing_add_collaborator")
	if !h.guard(w, r, plugincaps.ActionEdit) {
		return
	}
	var req struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if err := platformhttp.DecodeJSON(r, &req); err != nil {
		platformhttp.RespondError(w, r, apperr.BadRequest("invalid request body"))
		return
	}
	settings, err := h.deps.Svc.AddShareCollaborator(r.Context(), chi.URLParam(r, "id"), req.Email, req.Role)
	if err != nil {
		h.fail(w, r, err, resourceWorkflow)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, settings)
}

// UpdateWorkflowSharingCollaborator handles PUT /{tenantId}/workflows/{id}/sharing/collaborators/{userId}.
func (h *CanvasHTTP) UpdateWorkflowSharingCollaborator(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "workflow_sharing_update_collaborator")
	if !h.guard(w, r, plugincaps.ActionEdit) {
		return
	}
	var req struct {
		Role string `json:"role"`
	}
	if err := platformhttp.DecodeJSON(r, &req); err != nil {
		platformhttp.RespondError(w, r, apperr.BadRequest("invalid request body"))
		return
	}
	// The collaborator id is the member's user id.
	settings, err := h.deps.Svc.UpdateShareCollaborator(r.Context(), chi.URLParam(r, "id"), platformhttp.DecodedURLParam(r, "userId"), req.Role)
	if err != nil {
		h.fail(w, r, err, resourceWorkflow)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, settings)
}

// RemoveWorkflowSharingCollaborator handles DELETE /{tenantId}/workflows/{id}/sharing/collaborators/{userId}.
func (h *CanvasHTTP) RemoveWorkflowSharingCollaborator(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "workflow_sharing_remove_collaborator")
	if !h.guard(w, r, plugincaps.ActionEdit) {
		return
	}
	settings, err := h.deps.Svc.RemoveShareCollaborator(r.Context(), chi.URLParam(r, "id"), platformhttp.DecodedURLParam(r, "userId"))
	if err != nil {
		h.fail(w, r, err, resourceWorkflow)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, settings)
}

// SetWorkflowSharingLink handles POST /{tenantId}/workflows/{id}/sharing/link.
func (h *CanvasHTTP) SetWorkflowSharingLink(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "workflow_sharing_link")
	if !h.guard(w, r, plugincaps.ActionEdit) {
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
		// ExpiresAt optionally bounds the public link's lifetime (RFC 3339).
		ExpiresAt *time.Time `json:"expiresAt,omitempty"`
	}
	if err := platformhttp.DecodeJSON(r, &req); err != nil {
		platformhttp.RespondError(w, r, apperr.BadRequest("invalid request body"))
		return
	}
	settings, err := h.deps.Svc.SetShareLink(r.Context(), chi.URLParam(r, "id"), req.Enabled, req.ExpiresAt)
	if err != nil {
		h.fail(w, r, err, resourceWorkflow)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, settings)
}
