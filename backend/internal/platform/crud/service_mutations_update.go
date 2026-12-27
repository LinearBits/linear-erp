package crud

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/extensions"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

// Update modifies an existing entity, running validation, hooks, revision capture, events and audit.
func (s *CRUDService) Update(ctx context.Context, id string, input map[string]any) (map[string]any, error) {
	ctx = logging.WithOperation(ctx, s.cfg.Module, "Update"+s.cfg.EntityName)
	ctx, finish := s.instrument(ctx, "update")
	var result map[string]any
	var err error
	defer func() { finish(err) }()

	if isAppendOnlyEntity(s.cfg.EntityName) {
		err = apperr.Forbidden("audit records are append-only and cannot be modified")
		return nil, err
	}

	// Whether this write restores a revision is decided by Rollback (through the
	// context), never by the payload: a caller-sent is_rollback would record a
	// forged rollback, and its rollback_from_id is a foreign key into revisions.
	rollbackFromID, isRollback := rollbackSource(ctx)

	fn := func(txCtx context.Context, _ db.Tx) error {
		data, oldData, err := s.updateUnderRules(txCtx, id, input, isRollback)
		if err != nil {
			return err
		}

		extension := extensions.Write{
			Entity: s.cfg.EntityName, Operation: extensions.Update, ID: id, Values: data,
		}
		if err := s.extensions.Before(txCtx, extension); err != nil {
			return err
		}

		result, err = s.repo.Update(txCtx, s.cfg.EntityName, id, data)
		if err != nil {
			logMutationFailure(txCtx, "crud.update.repo_failed", "crud.service.Update", "repo_update", s.cfg.EntityName, id, err)
			return err
		}
		// The patch names only the custom values it sets. The audit row compares
		// the whole column, so it needs all of them.
		if _, ok := data[customfields.Column]; ok && result != nil {
			data[customfields.Column] = result[customfields.Column]
		}

		if s.cfg.EnableRevision && oldData != nil {
			if err := s.captureRevision(txCtx, id, oldData, result, rollbackFromID); err != nil {
				logMutationFailure(txCtx, "crud.update.revision_failed", "crud.service.Update", "capture_revision", s.cfg.EntityName, id, err)
				return err
			}
		}

		tenantID, companyID := s.recordScope(txCtx, data)

		if s.cfg.AfterUpdate != nil {
			if err := s.cfg.AfterUpdate(txCtx, id, data); err != nil {
				logging.InfraEvent(
					txCtx, slog.LevelWarn, "crud.hook.after_update.failed",
					slog.String("entity", s.cfg.EntityName),
					slog.String("id", id),
					logging.ErrorAttr(err),
				)
				return fmt.Errorf("after-update hook: %w", err)
			}
			if result, err = s.asSaved(txCtx, id, result); err != nil {
				return err
			}
		}

		// The record events see the row as written; a status move is told by
		// the stored row, read above whenever the patch names the status.
		written := result
		if written == nil {
			written = data
		}
		if err := s.publishRecordUpdated(rulehooks.Settled(txCtx), id, oldData, written); err != nil {
			logMutationFailure(txCtx, "crud.update.publish_failed", "crud.service.Update", "publish_event", s.cfg.EntityName, id, err)
			return err
		}

		s.writeAuditDetailed(txCtx, "update", id, tenantID, companyID, data, oldData)
		if strings.EqualFold(s.cfg.EntityName, "UserRole") {
			if raw, ok := data["is_active"].(bool); ok && !raw {
				auditUserRoleRevokedIfNeeded(txCtx, s.cfg.EntityName, id, oldData)
			}
		}
		publishRBACPolicyIfRoleEntity(txCtx, s.cfg.EntityName, id)
		s.extendAfterCommit(txCtx, extension)

		return nil
	}

	err = s.withTx(ctx, fn)

	if err != nil {
		return nil, logging.LogAndReturn(ctx, "crud.update.failed", err)
	}

	logging.InfraEvent(
		ctx, slog.LevelInfo, "crud.entity.updated",
		slog.String("entity", s.cfg.EntityName),
		slog.String("entity_id", id),
	)

	return entitypolicy.WithoutSecretFields(result), nil
}

// prepareUpdate is a patch as it will be saved with the row it changes:
// normalized, validated against the whole record and through the module's own
// hook. The row is nil when nothing here needs it, unless stored asks for it.
func (s *CRUDService) prepareUpdate(
	ctx context.Context,
	id string,
	input map[string]any,
	isRollback, stored bool,
) (data, oldData map[string]any, err error) {
	data = maps.Clone(input)
	delete(data, "is_rollback")
	delete(data, "rollback_from_id")
	if isRollback {
		data["is_rollback"] = true
	}
	if s.cfg.NormalizeUpdate != nil {
		if err := s.cfg.NormalizeUpdate(ctx, id, data); err != nil {
			return nil, nil, err
		}
	}

	// Keys present in the incoming PATCH (before injected timestamps). Used to
	// write back only client-supplied fields after BeforeUpdate runs on the
	// merged document.
	patchKeys := make(map[string]struct{}, len(data))
	for k := range data {
		patchKeys[k] = struct{}{}
	}

	// Fetch the prior row for revision capture, StatusEvents transition
	// detection, merged-document validation, and BeforeUpdate hooks.
	needsOldData := stored ||
		s.cfg.EnableRevision ||
		s.writesStatus(data) ||
		len(s.cfg.Validators) > 0 ||
		s.cfg.BeforeUpdate != nil
	if needsOldData {
		var fetchErr error
		oldData, fetchErr = s.repo.Get(ctx, s.cfg.EntityName, id)
		if fetchErr != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "crud.update.pre_fetch_failed",
				slog.String("entity", s.cfg.EntityName), slog.String("id", id),
				logging.ErrorAttr(fetchErr),
				slog.String("note", "update cannot validate the stored row"),
			)
			return nil, nil, fetchErr
		}
		if oldData == nil {
			return nil, nil, apperr.NotFound(s.cfg.EntityName, id)
		}
	}

	// Validate against the merged (existing + normalized patch) document so
	// required fields already present on the row satisfy update validation.
	validationDoc := data
	if oldData != nil {
		validationDoc = maps.Clone(oldData)
		for k, v := range data {
			validationDoc[k] = v
		}
	}
	if err := s.validateForUpdate(ctx, validationDoc, patchKeys, oldData != nil); err != nil {
		return nil, nil, err
	}
	// Validators normalise what they check (a status is lower-cased). They
	// ran on the merged copy: the patch takes the normalised values, or
	// "APPROVED" would be stored beside rows that say "approved".
	if oldData != nil {
		for k := range patchKeys {
			if v, ok := validationDoc[k]; ok {
				data[k] = v
			}
		}
	}

	data["updated_at"] = time.Now()
	patchKeys["updated_at"] = struct{}{}

	if s.cfg.BeforeUpdate != nil {
		// BeforeUpdate receives the merged existing+patch document when the prior row
		// is available. Only keys present in the original patch (+ updated_at) are
		// persisted afterward, so create-shaped hooks cannot inject absent defaults.
		hookDoc := data
		if oldData != nil {
			hookDoc = maps.Clone(oldData)
			for k, v := range data {
				hookDoc[k] = v
			}
		}
		if err := s.cfg.BeforeUpdate(ctx, id, hookDoc); err != nil {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "crud.hook.before_update.failed",
				logging.ErrorAttr(err),
				slog.String(logging.FieldFailureLocation, "crud.service.Update"),
				slog.String(logging.FieldFailureStep, "before_update"),
				slog.String("entity", s.cfg.EntityName),
				slog.String("id", id),
			)
			return nil, nil, err
		}
		// A key the hook removed is not written: a hook strips what the
		// service manages itself (a customer's balances), and the
		// client's value used to be saved all the same.
		for k := range patchKeys {
			if v, ok := hookDoc[k]; ok {
				data[k] = v
			} else if k != "updated_at" {
				delete(data, k)
			}
		}
		for k := range data {
			if _, inPatch := patchKeys[k]; !inPatch {
				delete(data, k)
			}
		}
	}

	// The rollback marker is for hooks and the revision, not a column.
	delete(data, "is_rollback")

	return data, oldData, nil
}
