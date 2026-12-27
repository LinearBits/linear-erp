package crud

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/extensions"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// appendOnlyEntities must never be modified or removed through the generic CRUD
// path: the audit trail has to be tamper-proof, so even a tenant_admin holding a
// "*":"*" grant cannot UPDATE or DELETE audit_logs rows. Internal audit writers
// append rows via the repository's Create path, which is unaffected by this
// guard, so the trail stays writable but immutable once written.
var appendOnlyEntities = map[string]bool{
	"auditlog": true,
}

func isAppendOnlyEntity(name string) bool {
	return appendOnlyEntities[strings.ToLower(strings.TrimSpace(name))]
}

// Create inserts a new entity record, running validation, hooks, events and audit.
func (s *CRUDService) Create(ctx context.Context, input map[string]any) (map[string]any, error) {
	ctx = logging.WithOperation(ctx, s.cfg.Module, "Create"+s.cfg.EntityName)
	ctx, finish := s.instrument(ctx, "create")
	var result map[string]any
	var entityID string
	var err error
	defer func() { finish(err) }()

	fn := func(txCtx context.Context, _ db.Tx) error {
		data, ephemeral, err := s.createUnderRules(txCtx, input)
		if err != nil {
			return err
		}

		extension := extensions.Write{
			Entity: s.cfg.EntityName, Operation: extensions.Create, ID: Stringify(data["id"]), Values: data,
		}
		if err := s.extensions.Before(txCtx, extension); err != nil {
			return err
		}

		result, err = s.repo.Create(txCtx, s.cfg.EntityName, data)
		if err != nil {
			level := slog.LevelError
			if apperr.IsClientStatus(err) {
				level = slog.LevelWarn
			}
			logging.InfraEvent(
				txCtx, level, "crud.create.repo_failed",
				logging.ErrorAttr(err),
				slog.String(logging.FieldFailureLocation, "crud.service.Create"),
				slog.String(logging.FieldFailureStep, "repo_create"),
				slog.String("entity", s.cfg.EntityName),
			)
			return err
		}

		entityID = Stringify(data["id"])
		tenantID, companyID := s.recordScope(txCtx, data)

		// After-create hook
		if s.cfg.AfterCreate != nil {
			if err := s.cfg.AfterCreate(txCtx, data); err != nil {
				logging.InfraEvent(
					txCtx, slog.LevelWarn, "crud.hook.after_create.failed",
					slog.String("entity", s.cfg.EntityName),
					logging.ErrorAttr(err),
				)
				return fmt.Errorf("after-create hook: %w", err)
			}
			if result, err = s.asSaved(txCtx, entityID, result); err != nil {
				return err
			}
		}
		stored := result
		result = mergeEphemeralResponseFields(result, ephemeral)

		if err := s.publishRecordCreated(rulehooks.Settled(txCtx), entityID, createdRow(data, stored)); err != nil {
			logging.InfraEvent(
				txCtx, slog.LevelError, "crud.create.publish_failed",
				logging.ErrorAttr(err),
				slog.String(logging.FieldFailureLocation, "crud.service.Create"),
				slog.String(logging.FieldFailureStep, "publish_event"),
				slog.String("entity", s.cfg.EntityName),
				slog.String("entity_id", entityID),
			)
			return err
		}

		// Audit trail
		s.writeAuditDetailed(txCtx, "create", entityID, tenantID, companyID, data, nil)
		publishRBACPolicyIfRoleEntity(txCtx, s.cfg.EntityName, entityID)
		s.extendAfterCommit(txCtx, extension)

		return nil
	}

	err = s.withTx(ctx, fn)

	if err != nil {
		return nil, logging.LogAndReturn(ctx, "crud.create.failed", err)
	}

	logging.InfraEvent(
		ctx, slog.LevelInfo, "crud.entity.created",
		slog.String("entity_id", entityID),
	)

	result = entitypolicy.WithoutSecretFields(result)
	return result, nil
}

// prepareCreate is a new record as it will be saved, with the fields that are
// only answered to the caller apart: scoped, normalized, validated and through
// the module's own hook.
func (s *CRUDService) prepareCreate(ctx context.Context, input map[string]any) (data, ephemeral map[string]any, err error) {
	data = tenant.FromContext(ctx).InjectScopedData(s.cfg.EntityName, maps.Clone(input))

	if s.cfg.NormalizeCreate != nil {
		if err := s.cfg.NormalizeCreate(ctx, data); err != nil {
			return nil, nil, err
		}
	}

	// Validate required fields after canonical normalization.
	if err := s.Validate(ctx, data); err != nil {
		return nil, nil, err
	}

	// Auto-generate ID
	if Stringify(data["id"]) == "" {
		data["id"] = uuid.New().String()
	}

	// Set timestamps
	now := time.Now()
	data["created_at"] = now
	data["updated_at"] = now

	if s.cfg.DefaultStatus != "" && Stringify(data["status"]) == "" {
		data["status"] = s.cfg.DefaultStatus
	}

	dropClientEphemeralFields(data)
	// Before-create hook
	if s.cfg.BeforeCreate != nil {
		if err := s.cfg.BeforeCreate(ctx, data); err != nil {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "crud.hook.before_create.failed",
				logging.ErrorAttr(err),
				slog.String(logging.FieldFailureLocation, "crud.service.Create"),
				slog.String(logging.FieldFailureStep, "before_create"),
				slog.String("entity", s.cfg.EntityName),
			)
			return nil, nil, err
		}
	}

	return data, stripEphemeralResponseFields(data), nil
}
