package templates

import (
	"context"
	"encoding/json"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
)

func (s *Service) overlayPublished(ctx context.Context, resource, id string, apply func(json.RawMessage) error) error {
	revisions, err := s.revs.ListWithOptions(ctx, resource, id, coderevision.ListOptions{
		Status: coderevision.StatusPublished,
		Limit:  1,
	})
	if err != nil {
		return err
	}
	if len(revisions) == 0 {
		return nil
	}
	return apply(revisions[0].Content)
}

func (s *Service) overlayPublishedPlatformLogicTemplate(ctx context.Context, tpl *wftypes.PlatformLogicTemplate) error {
	if tpl == nil {
		return nil
	}
	return s.overlayPublished(ctx, coderevision.ResourcePlatformLogicTemplate, tpl.ID, func(content json.RawMessage) error {
		return s.overlay.ApplyPublishedLogicTemplateContent(tpl, content)
	})
}

func (s *Service) overlayPublishedPlatformWorkflowTemplate(ctx context.Context, tpl *wftypes.PlatformWorkflowTemplate) error {
	if tpl == nil {
		return nil
	}
	return s.overlayPublished(ctx, coderevision.ResourcePlatformWorkflowTemplate, tpl.ID, func(content json.RawMessage) error {
		return s.overlay.ApplyPublishedWorkflowTemplateContent(tpl, content)
	})
}

// OverlayPublishedPlatformLogicTemplate lays the operator's published revision
// over a platform logic template row. The row is the operator's working copy
// and may hold an edit still waiting for approval; tenants get what was
// approved.
func (s *Service) OverlayPublishedPlatformLogicTemplate(ctx context.Context, tpl *wftypes.PlatformLogicTemplate) error {
	return s.overlayPublishedPlatformLogicTemplate(ctx, tpl)
}
