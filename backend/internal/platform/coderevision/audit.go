package coderevision

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/audit"
)

// AuditWriter wraps revision lifecycle events.
type AuditWriter struct {
	writer audit.Writer
}

func NewAuditWriter(w audit.Writer) *AuditWriter {
	if w == nil {
		w = audit.NullWriter{}
	}
	return &AuditWriter{writer: w}
}

func (a *AuditWriter) LogSubmit(ctx context.Context, rev *Revision) {
	a.writer.Write(ctx, rev.ResourceType, rev.ResourceID, "config_revision.submit", map[string]any{
		"revision_id":     rev.ID,
		"revision_number": rev.RevisionNumber,
		"summary":         rev.ChangeSummary,
		"status":          rev.Status,
	})
}

func (a *AuditWriter) LogApprove(ctx context.Context, rev *Revision) {
	a.writer.Write(ctx, rev.ResourceType, rev.ResourceID, "config_revision.approve", map[string]any{
		"revision_id":     rev.ID,
		"revision_number": rev.RevisionNumber,
		"approved_by":     rev.ApprovedByID,
	})
}

func (a *AuditWriter) LogReject(ctx context.Context, rev *Revision) {
	a.writer.Write(ctx, rev.ResourceType, rev.ResourceID, "config_revision.reject", map[string]any{
		"revision_id": rev.ID,
		"reason":      rev.RejectionReason,
	})
}

func (a *AuditWriter) LogLiveRestoreRequest(ctx context.Context, rev *Revision, sourceID string) {
	a.writer.Write(ctx, rev.ResourceType, rev.ResourceID, "config_revision.live_restore_request", map[string]any{
		"revision_id":        rev.ID,
		"source_revision_id": sourceID,
	})
}
