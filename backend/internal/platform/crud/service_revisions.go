package crud

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/maps"
	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *CRUDService) Rollback(ctx context.Context, revisionID string) (map[string]any, error) {
	// 1. Fetch the revision record, scoped to THIS service's entity so a
	// revision belonging to a different entity type cannot drive an update here.
	// The full row: a list of revisions leaves the snapshots out.
	filters := map[string]any{"id": revisionID, "entity_name": s.cfg.EntityName, "__full_row": true}
	rows, _, err := s.repo.List(ctx, "entity_revisions", filters, 1, 0)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "crud.revision.fetch_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "crud.service.Rollback"),
			slog.String(logging.FieldFailureStep, "list_revisions"),
			slog.String("entity", s.cfg.EntityName),
			slog.String("revision_id", revisionID),
		)
		return nil, fmt.Errorf("fetch revision: %w", err)
	}
	if len(rows) == 0 {
		return nil, apperr.NotFound("Revision", revisionID)
	}

	rev := rows[0]
	// Defense in depth: reject a revision whose entity_name doesn't match.
	if Stringify(rev["entity_name"]) != s.cfg.EntityName {
		return nil, apperr.NotFound("Revision", revisionID)
	}
	entityID := Stringify(rev["entity_id"])
	if entityID == "" {
		return nil, apperr.Validation("revision missing entity_id")
	}

	// 2. Extract the target state (previous_data)
	targetData, ok := rev["previous_data"].(map[string]any)
	if !ok {
		// Try to unmarshal if it's stored as a string, []byte, or raw message.
		var raw []byte
		switch v := rev["previous_data"].(type) {
		case []byte:
			raw = v
		case string:
			raw = []byte(v)
		case json.RawMessage:
			raw = v
		}
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &targetData); err != nil {
				logging.InfraEvent(
					ctx, slog.LevelWarn, "crud.revision.unmarshal_previous_data_failed",
					slog.String(logging.FieldFailureLocation, "crud.rollback"),
					slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
					slog.String(logging.FieldModule, "crud"),
					slog.String(logging.FieldOperation, "rollback"),
					slog.String("entity", s.cfg.EntityName),
					slog.String("revision_id", revisionID),
					logging.ErrorAttr(err),
				)
			}
		}
	}
	if len(targetData) == 0 {
		return nil, apperr.Validation("revision missing previous_data")
	}

	// 3. Sanitize the payload (remove fields that shouldn't be updated)
	payload := make(map[string]any)
	for k, v := range targetData {
		switch k {
		case "id", "tenant_id", "company_id", "created_at", "updated_at", "deleted_at", "version":
			continue
		default:
			payload[k] = v
		}
	}

	// A snapshot is the whole row: restoring it must not write what a generic
	// update may not (archive and void state, record owner, an employee's
	// account link, the entity's own restricted fields).
	entitypolicy.StripRestrictedPayloadFields(s.cfg.EntityName, payload)
	if values, ok := payload[customfields.Column].(map[string]any); ok {
		payload[customfields.Column] = customfields.Snapshot(values)
	}

	// 4. Apply the update, recorded as a restore of this revision.
	return s.Update(withRollbackSource(ctx, revisionID), entityID, payload)
}

type rollbackSourceKey struct{}

// withRollbackSource marks the update made under ctx as the restore of revisionID.
func withRollbackSource(ctx context.Context, revisionID string) context.Context {
	return context.WithValue(ctx, rollbackSourceKey{}, revisionID)
}

// rollbackSource returns the revision the update under ctx restores, if any.
func rollbackSource(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(rollbackSourceKey{}).(string)
	return id, ok && id != ""
}

// captureRevision records before/after of an update. rollbackFromID names the
// revision the update restored; empty for an ordinary edit.
func (s *CRUDService) captureRevision(ctx context.Context, id string, before, after map[string]any, rollbackFromID string) error {
	if !s.cfg.EnableRevision || before == nil || after == nil {
		return nil
	}

	changed := maps.ChangedFields(before, after)
	if len(changed) == 0 {
		return nil
	}

	// Filter out noisy fields from changed_fields
	filteredChanged := make([]string, 0, len(changed))
	for _, f := range changed {
		if f == "updated_at" || f == "is_rollback" || f == "rollback_from_id" || entitypolicy.IsSecretField(f) {
			continue
		}
		filteredChanged = append(filteredChanged, f)
	}

	if len(filteredChanged) == 0 {
		return nil
	}

	scope := tenant.FromContext(ctx)

	// Extract reason and actor from context or after data
	reason := Stringify(after["edit_reason"])
	if reason == "" {
		reason = Stringify(ctx.Value("edit_reason"))
	}
	editedBy := Stringify(after["edited_by"])
	if editedBy == "" {
		editedBy = scope.UserID
	}

	var meta map[string]any
	if s.cfg.GetRevisionMetadata != nil {
		meta = s.cfg.GetRevisionMetadata(after)
	}
	if meta == nil {
		meta = map[string]any{}
	}

	// An ordinary edit stores NULL: the self-referential foreign key
	// (entity_revisions_rollback_from_id_fkey) has no row with id "".
	var rollbackFromIDVal any
	if rollbackFromID != "" {
		rollbackFromIDVal = rollbackFromID
	}

	// Snapshots never hold secrets: revisions are listed to clients and a
	// rollback must not restore a credential.
	prevBytes, _ := json.Marshal(entitypolicy.WithoutSecretFields(before))
	newBytes, _ := json.Marshal(entitypolicy.WithoutSecretFields(after))
	changedBytes, _ := json.Marshal(filteredChanged)
	metaBytes, _ := json.Marshal(meta)

	payload := map[string]any{
		"id":               uuid.New().String(),
		"tenant_id":        conv.NullIfEmpty(scope.TenantID),
		"company_id":       conv.NullIfEmpty(scope.CompanyID),
		"entity_name":      s.cfg.EntityName,
		"entity_id":        id,
		"previous_data":    string(prevBytes),
		"new_data":         string(newBytes),
		"changed_fields":   string(changedBytes),
		"edit_reason":      reason,
		"edited_by":        editedBy,
		"is_rollback":      rollbackFromID != "",
		"rollback_from_id": rollbackFromIDVal,
		"metadata":         string(metaBytes),
		"created_at":       time.Now(),
	}

	_, err := s.repo.Create(ctx, "entity_revisions", payload)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "crud.revision.capture.failed",
			slog.String("entity", s.cfg.EntityName),
			slog.String("id", id),
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "crud.service.captureRevision"),
			slog.String(logging.FieldFailureStep, "repo_create"),
		)
		return fmt.Errorf("capture revision: %w", err)
	}
	return nil
}
