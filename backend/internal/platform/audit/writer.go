package audit

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entitystore"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const auditLogEntity = "AuditLog"

// ChangeSet captures the before/after diff for a single field mutation.
type ChangeSet struct {
	Field    string `json:"field"`
	OldValue any    `json:"old_value"`
	NewValue any    `json:"new_value"`
}

// Entry is a rich audit log entry that captures the full context of a mutation
// including before/after diffs, IP address, and identity.
type Entry struct {
	EntityType       string         `json:"entity_type"`
	EntityID         string         `json:"entity_id"`
	EntityName       string         `json:"entity_name,omitempty"` // what people call the record
	Action           string         `json:"action"`                // create, update, delete
	TenantID         string         `json:"tenant_id"`
	CompanyID        string         `json:"company_id"`
	UserID           string         `json:"user_id"`
	PluginID         string         `json:"plugin_id,omitempty"` // originating plugin, if known
	ImpersonatorID   string         `json:"impersonator_id,omitempty"`
	ImpersonatorRole string         `json:"impersonator_role,omitempty"`
	RequestID        string         `json:"request_id"`
	IPAddress        string         `json:"ip_address,omitempty"`
	Severity         string         `json:"severity,omitempty"` // "" or SeverityHigh
	Changes          []ChangeSet    `json:"changes,omitempty"`
	Metadata         map[string]any `json:"metadata,omitempty"`
	Timestamp        time.Time      `json:"timestamp"`
}

// Writer is the unified interface for recording audit trails.
type Writer interface {
	WriteEntry(ctx context.Context, entry Entry)
	Write(ctx context.Context, entityType, entityID, action string, payload map[string]any)
	WriteCreate(ctx context.Context, entityType, entityID string, data map[string]any)
	WriteUpdate(ctx context.Context, entityType, entityID string, before, after map[string]any)
	WriteDelete(ctx context.Context, entityType, entityID string, before map[string]any)
}

// NullWriter is a no-op implementation of Writer used when no audit backend is
// configured. It satisfies the null-object pattern so callers never need to
// nil-check before calling Write/WriteEntry/WriteCreate/WriteUpdate/WriteDelete.
type NullWriter struct{}

func (NullWriter) WriteEntry(_ context.Context, _ Entry)                           {}
func (NullWriter) Write(_ context.Context, _, _, _ string, _ map[string]any)       {}
func (NullWriter) WriteCreate(_ context.Context, _, _ string, _ map[string]any)    {}
func (NullWriter) WriteUpdate(_ context.Context, _, _ string, _, _ map[string]any) {}
func (NullWriter) WriteDelete(_ context.Context, _, _ string, _ map[string]any)    {}

// AsyncWriter writes enhanced audit log entries to the AuditLog entity via the
// generic repository. It supports before/after diff tracking for updates.
// Uses a WorkerPool for non-blocking, shutdown-coordinated persistence.
type AsyncWriter struct {
	sink WorkSink
}

// NewWriter creates an AsyncWriter that submits to the given pool. The pool must
// be started before use and shut down during application exit.
func NewWriter(_ entitystore.EntityRepository, pool *WorkerPool) *AsyncWriter {
	return NewWriterWithSink(pool)
}

// NewWriterWithSink creates an AsyncWriter backed by any audit work sink.
func NewWriterWithSink(sink WorkSink) *AsyncWriter {
	if sink == nil {
		sink = noopWorkSink{}
	}
	return &AsyncWriter{sink: sink}
}

// WriteCreate logs an entity creation. The full payload is stored as metadata.
func (w *AsyncWriter) WriteCreate(ctx context.Context, entityType, entityID string, data map[string]any) {
	entry := w.baseEntry(ctx, entityType, entityID, "create")
	entry.Metadata = redactSensitive(data)
	w.persist(ctx, entry)
}

// WriteUpdate computes the diff between before and after states and logs
// only the fields that changed. Both maps are redacted before diffing so
// sensitive fields (passwords, tokens, PII) are never written verbatim.
func (w *AsyncWriter) WriteUpdate(ctx context.Context, entityType, entityID string, before, after map[string]any) {
	entry := w.baseEntry(ctx, entityType, entityID, "update")
	// Compared as written: two redacted values are equal, and a changed bank
	// account would go unrecorded. persist redacts the values it keeps.
	entry.Changes = computeDiff(before, after)
	if len(entry.Changes) == 0 {
		return
	}
	w.persist(ctx, entry)
}

// WriteDelete logs an entity deletion. The entity state before deletion is
// captured in metadata.
func (w *AsyncWriter) WriteDelete(ctx context.Context, entityType, entityID string, before map[string]any) {
	entry := w.baseEntry(ctx, entityType, entityID, "delete")
	entry.Metadata = redactSensitive(before)
	w.persist(ctx, entry)
}

// WriteEntry logs a raw Entry directly, fulfilling the Writer interface.
func (w *AsyncWriter) WriteEntry(ctx context.Context, entry Entry) {
	w.persist(ctx, entry)
}

// Write logs a raw event with payload directly, fulfilling the Writer interface.
func (w *AsyncWriter) Write(ctx context.Context, entityType, entityID, action string, payload map[string]any) {
	entry := w.baseEntry(ctx, entityType, entityID, action)
	entry.Metadata = redactSensitive(payload)
	w.persist(ctx, entry)
}

func (w *AsyncWriter) baseEntry(ctx context.Context, entityType, entityID, action string) Entry {
	return NewEntry(ctx, entityType, entityID, action)
}

// NewEntry is an entry for what the caller of ctx is doing now, with nothing
// recorded of the change yet.
func NewEntry(ctx context.Context, entityType, entityID, action string) Entry {
	scope := tenant.FromContext(ctx)
	tenantID := logging.TenantIDFromContext(ctx)
	if tenantID == "" {
		tenantID = scope.TenantID
	}
	companyID := logging.CompanyIDFromContext(ctx)
	if companyID == "" {
		companyID = scope.CompanyID
	}
	userID := logging.UserIDFromContext(ctx)
	if userID == "" {
		userID = scope.UserID
	}
	return Entry{
		EntityType:       entityType,
		EntityID:         entityID,
		Action:           action,
		TenantID:         tenantID,
		CompanyID:        companyID,
		UserID:           userID,
		ImpersonatorID:   scope.ImpersonatorID,
		ImpersonatorRole: scope.ImpersonatorRole,
		RequestID:        logging.RequestIDFromContext(ctx),
		IPAddress:        ipFromContext(ctx),
		Timestamp:        time.Now(),
	}
}

func (w *AsyncWriter) persist(ctx context.Context, entry Entry) {
	entry = RedactEntry(entry)
	if !hasRequiredAuditScope(entry) {
		logging.InfraEvent(
			ctx, slog.LevelDebug, "audit.write_skipped_missing_scope",
			slog.String("entity_type", entry.EntityType),
			slog.String("entity_id", entry.EntityID),
			slog.String("action", entry.Action),
			slog.Bool("has_tenant_id", entry.TenantID != ""),
			slog.Bool("has_company_id", entry.CompanyID != ""),
		)
		return
	}

	// Build payload synchronously; submit to pool for async persistence.
	// Pool handles shutdown drain so no audit entries are lost on SIGTERM.
	changesJSON, err := json.Marshal(entry.Changes)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "audit.marshal_changes_failed",
			slog.String("entity_type", entry.EntityType),
			logging.ErrorAttr(err),
		)
	}

	payload := map[string]any{
		"id":                uuid.New().String(),
		"entity_type":       entry.EntityType,
		"entity_id":         entry.EntityID,
		"action":            entry.Action,
		"actor_id":          entry.UserID,
		"plugin_id":         entry.PluginID,
		"impersonator_id":   entry.ImpersonatorID,
		"impersonator_role": entry.ImpersonatorRole,
		"request_id":        entry.RequestID,
		"ip_address":        entry.IPAddress,
		"created_at":        entry.Timestamp,
	}
	if entry.EntityName != "" {
		payload["entity_name"] = entry.EntityName
	}
	if entry.Severity != "" {
		payload["severity"] = entry.Severity
	}
	if entry.TenantID != "" {
		payload["tenant_id"] = entry.TenantID
	}
	if entry.CompanyID != "" {
		payload["company_id"] = entry.CompanyID
	}

	if len(entry.Changes) > 0 && err == nil {
		payload["changes"] = json.RawMessage(changesJSON)
	}
	if entry.Metadata != nil {
		metaJSON, metaErr := json.Marshal(entry.Metadata)
		if metaErr != nil {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "audit.marshal_metadata_failed",
				slog.String("entity_type", entry.EntityType),
				logging.ErrorAttr(metaErr),
			)
		} else {
			payload["metadata"] = json.RawMessage(metaJSON)
		}
	}

	submit := func() {
		if ok := w.sink.Submit(WorkItem{
			Payload:   payload,
			TenantID:  entry.TenantID,
			CompanyID: entry.CompanyID,
			UserID:    entry.UserID,
			RequestID: entry.RequestID,
		}); !ok {
			logSubmitDrop(ctx, entry.EntityType, w.sink.Stats())
		}
	}
	if ctx.Value(onlyCommittedKey{}) != nil && db.AfterCommit(ctx, submit) {
		return
	}
	submit()
}

type onlyCommittedKey struct{}

// OnlyCommitted returns a context whose entries are written once the
// transaction they belong to has committed. An entry is normally written when
// the change is made, so one for a change that is rolled back stays: a caller
// that tries a change to see whether it would work needs this.
func OnlyCommitted(ctx context.Context) context.Context {
	return context.WithValue(ctx, onlyCommittedKey{}, true)
}

// hasRequiredAuditScope returns true when the entry carries enough scope to be
// meaningful. TenantID alone is sufficient: many security-critical entities
// (users, roles, auth tokens, companies, backups, webhooks) are FlagTenantScoped
// but NOT FlagCompanyScoped, so their audit entries have a non-empty TenantID
// but an empty CompanyID. Requiring both caused those writes to be silently
// dropped. CompanyID is still captured when present (it is stored in the payload
// via the conditional blocks in persist). The debug log below ("audit.write_skipped_missing_scope")
// now fires ONLY when TenantID is also absent, i.e. a truly context-free
// background call — operators should not treat it as a normal audit event.
func hasRequiredAuditScope(entry Entry) bool {
	return entry.TenantID != ""
}

type ipContextKey string

const ipKey ipContextKey = "client_ip"

// WithIPAddress stores the client IP in context for audit logging.
func WithIPAddress(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, ipKey, ip)
}

func ipFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(ipKey).(string); ok {
		return v
	}
	return ""
}

// IPFromContext returns the client IP stored by WithIPAddress, or "".
// Exported for use by cross-package audit writers (e.g. impersonation audit).
func IPFromContext(ctx context.Context) string {
	return ipFromContext(ctx)
}
