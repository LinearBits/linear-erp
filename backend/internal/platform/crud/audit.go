package crud

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/entitystore"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"

	"github.com/google/uuid"
)

// RepoAuditWriter writes audit entries to the audit_logs table via the
// generic entity repository. It never blocks or returns errors to the caller;
// failures are logged and swallowed.
type RepoAuditWriter struct {
	repo entitystore.EntityRepository
}

func NewRepoAuditWriter(repo entitystore.EntityRepository) *RepoAuditWriter {
	return &RepoAuditWriter{repo: repo}
}

func (w *RepoAuditWriter) WriteEntry(ctx context.Context, entry audit.Entry) {
	entry = audit.RedactEntry(entry)
	scope := tenant.FromContext(ctx)
	actorID := entry.UserID
	if actorID == "" {
		actorID = logging.UserIDFromContext(ctx)
	}
	if actorID == "" {
		actorID = scope.UserID
	}
	if actorID == "" {
		actorID = "system"
	}
	if entry.ImpersonatorID == "" {
		entry.ImpersonatorID, entry.ImpersonatorRole = scope.ImpersonatorID, scope.ImpersonatorRole
	}
	if entry.RequestID == "" {
		entry.RequestID = logging.RequestIDFromContext(ctx)
	}
	payload := map[string]any{
		"id":                uuid.NewString(),
		"entity_type":       entry.EntityType,
		"entity_id":         entry.EntityID,
		"action":            entry.Action,
		"actor_id":          actorID,
		"impersonator_id":   entry.ImpersonatorID,
		"impersonator_role": entry.ImpersonatorRole,
		"request_id":        entry.RequestID,
	}
	if entry.TenantID != "" {
		payload["tenant_id"] = entry.TenantID
	}
	if entry.CompanyID != "" {
		payload["company_id"] = entry.CompanyID
	}
	if entry.Metadata != nil {
		if meta, err := json.Marshal(entry.Metadata); err == nil {
			payload["metadata"] = json.RawMessage(meta)
		}
	}
	if !entry.Timestamp.IsZero() {
		payload["created_at"] = entry.Timestamp
	} else {
		payload["created_at"] = time.Now()
	}
	if _, err := w.repo.Create(ctx, "AuditLog", payload); err != nil {
		logCtx := logging.WithOperation(ctx, "crud", "audit_write")
		logging.InfraEvent(
			logCtx, slog.LevelWarn, "crud.audit.write_failed",
			slog.String("entity_type", entry.EntityType),
			slog.String("entity_id", entry.EntityID),
			slog.String("action", entry.Action),
			logging.ErrorAttr(err),
		)
	}
}

func (w *RepoAuditWriter) Write(ctx context.Context, entityType, entityID, action string, payload map[string]any) {
	w.WriteEntry(ctx, audit.Entry{
		EntityType: entityType,
		EntityID:   entityID,
		Action:     action,
		Metadata:   payload,
		Timestamp:  time.Now(),
	})
}

func (w *RepoAuditWriter) WriteCreate(ctx context.Context, entityType, entityID string, data map[string]any) {
	w.WriteEntry(ctx, audit.Entry{
		EntityType: entityType,
		EntityID:   entityID,
		Action:     "create",
		Metadata:   data,
		Timestamp:  time.Now(),
	})
}

func (w *RepoAuditWriter) WriteUpdate(ctx context.Context, entityType, entityID string, before, after map[string]any) {
	w.WriteEntry(ctx, audit.Entry{
		EntityType: entityType,
		EntityID:   entityID,
		Action:     "update",
		Metadata:   after,
		Timestamp:  time.Now(),
	})
}

func (w *RepoAuditWriter) WriteDelete(ctx context.Context, entityType, entityID string, before map[string]any) {
	w.WriteEntry(ctx, audit.Entry{
		EntityType: entityType,
		EntityID:   entityID,
		Action:     "delete",
		Metadata:   before,
		Timestamp:  time.Now(),
	})
}

// Compile-time check.
var _ audit.Writer = (*RepoAuditWriter)(nil)

// NoopAuditWriter discards audit entries. Useful for tests.
type NoopAuditWriter struct{}

func (NoopAuditWriter) WriteEntry(_ context.Context, _ audit.Entry)                     {}
func (NoopAuditWriter) Write(_ context.Context, _, _, _ string, _ map[string]any)       {}
func (NoopAuditWriter) WriteCreate(_ context.Context, _, _ string, _ map[string]any)    {}
func (NoopAuditWriter) WriteUpdate(_ context.Context, _, _ string, _, _ map[string]any) {}
func (NoopAuditWriter) WriteDelete(_ context.Context, _, _ string, _ map[string]any)    {}

var _ audit.Writer = NoopAuditWriter{}
