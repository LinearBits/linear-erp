package repository

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// PosAuditEventType enumerates the auditable actions in the POS session module.
type PosAuditEventType string

const (
	AuditEventBind                 PosAuditEventType = "device.bind"
	AuditEventUnbind               PosAuditEventType = "device.unbind"
	AuditEventVerify               PosAuditEventType = "device.verify"
	AuditEventLinkGenerate         PosAuditEventType = "link.generate"
	AuditEventLinkClaim            PosAuditEventType = "link.claim"
	AuditEventLinkRevoke           PosAuditEventType = "link.revoke"
	AuditEventCashierLogin         PosAuditEventType = "cashier.login"
	AuditEventCashierOut           PosAuditEventType = "cashier.logout"
	AuditEventStaffClock           PosAuditEventType = "staff.clock"
	AuditEventSecurityConfigUpdate PosAuditEventType = "security.config_update"
)

// PosAuditEntry is the row we write to pos_audit_log.
type PosAuditEntry struct {
	ID         string            `json:"id"`
	TenantID   string            `json:"tenant_id"`
	EventType  PosAuditEventType `json:"event_type"`
	DeviceID   string            `json:"device_id,omitempty"`
	RegisterID string            `json:"register_id,omitempty"`
	CompanyID  string            `json:"company_id,omitempty"`
	Actor      string            `json:"actor,omitempty"`
	ClientIP   string            `json:"client_ip,omitempty"`
	Meta       map[string]any    `json:"meta,omitempty"`
	CreatedAt  time.Time         `json:"created_at"`
}

// EmitAuditEvent writes an audit row to Postgres. Errors are logged but never
// propagated so audit failures do not break business logic.
func (s *Store) EmitAuditEvent(ctx context.Context, entry PosAuditEntry) {
	if entry.ID == "" {
		entry.ID = uuid.NewString()
	}
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now().UTC()
	}

	var metaJSON []byte
	if entry.Meta != nil {
		metaJSON, _ = json.Marshal(entry.Meta)
	}

	const q = `INSERT INTO pos_audit_log
		(id, tenant_id, event_type, device_id, register_id, company_id,
		 actor, client_ip, meta, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`

	if _, err := s.Db.Exec(
		ctx, q,
		entry.ID,
		entry.TenantID,
		string(entry.EventType),
		NullableStr(entry.DeviceID),
		NullableStr(entry.RegisterID),
		NullableStr(entry.CompanyID),
		NullableStr(entry.Actor),
		NullableStr(entry.ClientIP),
		nullableJSON(metaJSON),
		entry.CreatedAt,
	); err != nil {
		// Audit failures are non-fatal — log but don't propagate.
		logging.InfraEvent(
			ctx,
			slog.LevelError,
			"pos_session.audit.write_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "pos_session.repository.audit.EmitAuditEvent"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
			slog.String("module", "pos_session"),
			slog.String("operation", "emit_audit_event"),
		)
	}
}

// nullableJSON returns nil when b is empty/nil, otherwise the raw bytes.
func nullableJSON(b []byte) any {
	return conv.NullIfEmptyBytes(b)
}
