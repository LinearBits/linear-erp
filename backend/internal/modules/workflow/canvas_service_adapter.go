package workflow

import (
	"context"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	workflowcanvas "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/canvas"
)

// canvasServiceAdapter implements canvas.CanvasService on *Service.
type canvasServiceAdapter struct{ *Service }

func (a canvasServiceAdapter) CanvasCatalog(ctx context.Context) workflowcanvas.CanvasCatalogResponse {
	return a.Service.CanvasCatalog(ctx)
}

func (a canvasServiceAdapter) CanvasDocuments(ctx context.Context, filter workflowcanvas.CanvasDocumentsFilter) (workflowcanvas.CanvasDocumentsPage, error) {
	return a.Service.CanvasDocuments(ctx, filter)
}

func (a canvasServiceAdapter) CreateTemplate(ctx context.Context, req wftypes.CreateTemplateRequest) (*wftypes.WorkflowTemplate, error) {
	return a.Service.CreateTemplate(ctx, req)
}

func (a canvasServiceAdapter) UpdateTemplate(ctx context.Context, id string, req wftypes.UpdateTemplateRequest) (*wftypes.WorkflowTemplate, error) {
	return a.Service.UpdateTemplate(ctx, id, req)
}

func (a canvasServiceAdapter) DeleteTemplate(ctx context.Context, id string) error {
	return a.Service.DeleteTemplate(ctx, id)
}

func (a canvasServiceAdapter) CreateWorkflowFromCanvasTemplate(ctx context.Context, templateID string, req wftypes.InstantiateTemplateRequest) (*wftypes.Workflow, error) {
	return a.Service.CreateWorkflowFromCanvasTemplate(ctx, templateID, req)
}

func (a canvasServiceAdapter) EvaluateLayout(ctx context.Context, req workflowcanvas.LayoutEvaluateRequest) (workflowcanvas.LayoutEvaluateResponse, error) {
	return a.Service.CanvasEvaluateLayout(ctx, req)
}

func (a canvasServiceAdapter) GetShareSettings(ctx context.Context, workflowID string) (workflowcanvas.ShareSettings, error) {
	return a.Service.GetShareSettings(ctx, workflowID)
}

func (a canvasServiceAdapter) SetShareVisibility(ctx context.Context, workflowID, visibility string) (workflowcanvas.ShareSettings, error) {
	return a.Service.SetShareVisibility(ctx, workflowID, visibility)
}

func (a canvasServiceAdapter) AddShareCollaborator(ctx context.Context, workflowID, email, role string) (workflowcanvas.ShareSettings, error) {
	return a.Service.AddShareCollaborator(ctx, workflowID, email, role)
}

func (a canvasServiceAdapter) UpdateShareCollaborator(ctx context.Context, workflowID, userID, role string) (workflowcanvas.ShareSettings, error) {
	return a.Service.UpdateShareCollaborator(ctx, workflowID, userID, role)
}

func (a canvasServiceAdapter) RemoveShareCollaborator(ctx context.Context, workflowID, userID string) (workflowcanvas.ShareSettings, error) {
	return a.Service.RemoveShareCollaborator(ctx, workflowID, userID)
}

func (a canvasServiceAdapter) SetShareLink(ctx context.Context, workflowID string, enabled bool, expiresAt *time.Time) (workflowcanvas.ShareSettings, error) {
	return a.Service.SetShareLink(ctx, workflowID, enabled, expiresAt)
}
