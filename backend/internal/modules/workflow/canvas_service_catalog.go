package workflow

import (
	"context"

	workflowcanvas "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/canvas"
)

// CanvasCatalog returns the unified palette payload from the service-visible node registry.
func (s *Service) CanvasCatalog(ctx context.Context) workflowcanvas.CanvasCatalogResponse {
	return workflowcanvas.BuildCanvasCatalog(s.NodeTypes(ctx), canvasLogicCatalog())
}

func canvasLogicCatalog() []workflowcanvas.LogicCatalogEntry {
	entries := LogicCatalog()
	out := make([]workflowcanvas.LogicCatalogEntry, len(entries))
	for i, e := range entries {
		out[i] = workflowcanvas.LogicCatalogEntry{
			Key:            e.Key,
			Title:          e.Title,
			Description:    e.Description,
			Module:         e.Module,
			Kind:           e.Kind,
			Representation: e.Representation,
			Status:         e.Status,
			Source:         e.Source,
			Published:      e.Published,
			Tags:           e.Tags,
			InputSchema:    e.InputSchema,
			OutputSchema:   e.OutputSchema,
		}
	}
	return out
}
