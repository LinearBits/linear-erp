package crud

import (
	"context"
	"log/slog"
	"strings"
	"time"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/extensions"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/validation"
)

// Delete removes an entity record (hard or soft, based on SoftDeleteField config).
func (s *CRUDService) Delete(ctx context.Context, id string) error {
	ctx = logging.WithOperation(ctx, s.cfg.Module, "Delete"+s.cfg.EntityName)
	ctx, finish := s.instrument(ctx, "delete")
	var err error
	defer func() { finish(err) }()

	if isAppendOnlyEntity(s.cfg.EntityName) {
		err = apperr.Forbidden("audit records are append-only and cannot be deleted")
		return err
	}

	fn := func(txCtx context.Context, _ db.Tx) error {
		if s.cfg.BeforeDelete != nil {
			if err := s.cfg.BeforeDelete(txCtx, id); err != nil {
				logging.InfraEvent(
					txCtx, slog.LevelWarn, "crud.hook.before_delete.failed",
					logging.ErrorAttr(err),
					slog.String(logging.FieldFailureLocation, "crud.service.Delete"),
					slog.String(logging.FieldFailureStep, "before_delete"),
					slog.String("entity", s.cfg.EntityName),
					slog.String("id", id),
				)
				return err
			}
		}

		if _, err := s.askLifecycle(txCtx, id, lifecycleDelete); err != nil {
			return err
		}
		extension := extensions.Write{Entity: s.cfg.EntityName, Operation: extensions.Delete, ID: id}
		if err := s.extensions.Before(txCtx, extension); err != nil {
			return err
		}

		var before map[string]any
		if existing, getErr := s.repo.Get(txCtx, s.cfg.EntityName, id); getErr == nil {
			before = existing
		}

		if s.cfg.SoftDeleteField != "" {
			updatePayload := map[string]any{
				s.cfg.SoftDeleteField: time.Now(),
				"updated_at":          time.Now(),
			}
			_, err := s.repo.Update(txCtx, s.cfg.EntityName, id, updatePayload)
			if err != nil {
				logMutationFailure(txCtx, "crud.delete.soft_update_failed", "crud.service.Delete", "soft_delete_update", s.cfg.EntityName, id, err)
				return err
			}
		} else {
			deleted, err := s.repo.Delete(txCtx, s.cfg.EntityName, id)
			if err != nil {
				logMutationFailure(txCtx, "crud.delete.repo_failed", "crud.service.Delete", "repo_delete", s.cfg.EntityName, id, err)
				return err
			}
			if !deleted {
				return apperr.NotFound(s.cfg.EntityName, id)
			}
		}

		tenantID, companyID := s.recordScope(txCtx, before)
		if err := s.publishRecordDeleted(rulehooks.Settled(txCtx), id, before); err != nil {
			logMutationFailure(txCtx, "crud.delete.publish_failed", "crud.service.Delete", "publish_event", s.cfg.EntityName, id, err)
			return err
		}
		s.writeAuditDetailed(txCtx, "delete", id, tenantID, companyID, before, nil)
		auditUserRoleRevokedIfNeeded(txCtx, s.cfg.EntityName, id, before)
		if strings.EqualFold(s.cfg.EntityName, "Role") {
			publishRBACInvalidationAfterCommit(txCtx, id)
		}
		s.invalidateListsAfterCommit(txCtx)
		s.extendAfterCommit(txCtx, extension)

		return nil
	}

	err = s.withTx(ctx, fn)

	if err != nil {
		// A database refusal (a row still referencing this one) keeps its own
		// message; LogAndReturn would prefix it with the log event name.
		if dbErr := apperr.NormalizeDBError(err); dbErr != nil {
			err = dbErr
		}
		return logging.LogAndReturn(ctx, "crud.delete.failed", err)
	}

	logging.InfraEvent(
		ctx, slog.LevelInfo, "crud.entity.deleted",
		slog.String("entity", s.cfg.EntityName),
		slog.String("entity_id", id),
	)

	return nil
}

// Validate runs all configured validators against the provided data.
func (s *CRUDService) Validate(ctx context.Context, data map[string]any) error {
	var ve validation.Errors

	for _, v := range s.cfg.Validators {
		if err := v.Validate(ctx, data); err != nil {
			ve.Add(err)
		}
	}

	return ve.ToError()
}

func auditUserRoleRevokedIfNeeded(ctx context.Context, entityName, id string, before map[string]any) {
	if !strings.EqualFold(entityName, "UserRole") || before == nil {
		return
	}
	platformauth.AuditUserRoleAssignment(ctx, id, "user_role.revoked", map[string]any{
		"member_id":  Stringify(before["member_id"]),
		"user_id":    Stringify(before["user_id"]),
		"role_type":  Stringify(before["role_type"]),
		"tenant_id":  Stringify(before["tenant_id"]),
		"company_id": Stringify(before["company_id"]),
	})
	publishRBACInvalidationAfterCommit(ctx, "")
}

// publishRBACPolicyIfRoleEntity drops the RBAC caches after a role is
// written, or after a role assignment is granted or changed (a revocation is
// published by auditUserRoleRevokedIfNeeded).
func publishRBACPolicyIfRoleEntity(ctx context.Context, entityName, id string) {
	switch {
	case strings.EqualFold(entityName, "Role"):
		publishRBACInvalidationAfterCommit(ctx, id)
	case strings.EqualFold(entityName, "UserRole"):
		publishRBACInvalidationAfterCommit(ctx, "")
	}
}

// validateForUpdate runs validators on an update. Required-field validators only
// enforce fields present in the incoming patch when the prior row was loaded,
// so partial PATCH updates (e.g. barcode-only) do not fail on absent create keys.
func (s *CRUDService) validateForUpdate(
	ctx context.Context,
	data map[string]any,
	patchKeys map[string]struct{},
	hasOldData bool,
) error {
	var ve validation.Errors

	for _, v := range s.cfg.Validators {
		if rv, ok := v.(RequiredFieldsValidator); ok && hasOldData {
			for _, field := range rv.Fields {
				if _, inPatch := patchKeys[field]; !inPatch {
					continue
				}
				// A number or a flag is a value: only a missing or blank one is refused.
				if !hasRequiredValue(data[field]) {
					ve.Add(validation.Required(field, ""))
				}
			}
			continue
		}
		if err := v.Validate(ctx, data); err != nil {
			ve.Add(err)
		}
	}

	return ve.ToError()
}
