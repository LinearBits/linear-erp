package crud

import (
	"context"
	"maps"
	"strings"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/extensions"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Actions passed to EntityConfig.AfterLifecycle.
const (
	LifecycleArchive = "archive"
	LifecycleRestore = "restore"
	LifecycleVoid    = "void"
)

// Archive marks an entity as archived via the repository lifecycle API.
func (s *CRUDService) Archive(ctx context.Context, id string) (map[string]any, error) {
	if !s.cfg.Archivable {
		return nil, apperr.Conflict("this entity type does not support archival")
	}
	return s.applyLifecycle(ctx, id, LifecycleArchive, events.EntityArchived, func(txCtx context.Context) (map[string]any, error) {
		return s.repo.Archive(txCtx, s.cfg.EntityName, id, "")
	})
}

// Restore clears archival flags on an entity via the repository lifecycle API.
func (s *CRUDService) Restore(ctx context.Context, id string) (map[string]any, error) {
	if !s.cfg.Archivable {
		return nil, apperr.Conflict("this entity type does not support archival or restore")
	}
	return s.applyLifecycle(ctx, id, LifecycleRestore, events.EntityRestored, func(txCtx context.Context) (map[string]any, error) {
		return s.repo.Restore(txCtx, s.cfg.EntityName, id)
	})
}

// Void voids a transactional entity via the repository lifecycle API.
func (s *CRUDService) Void(ctx context.Context, id string) (map[string]any, error) {
	if !s.cfg.Voidable {
		return nil, apperr.Conflict("this entity type does not support voiding")
	}
	eventType := events.EntityVoided
	switch strings.ToLower(s.cfg.EntityName) {
	case "sale", "invoice", "payment":
		eventType = events.TransactionVoided
	}
	return s.applyLifecycle(ctx, id, LifecycleVoid, eventType, func(txCtx context.Context) (map[string]any, error) {
		return s.repo.Void(txCtx, s.cfg.EntityName, id, "")
	})
}

var lifecycleOperations = map[string]extensions.Operation{
	LifecycleArchive: extensions.Archive,
	LifecycleRestore: extensions.Restore,
	LifecycleVoid:    extensions.Void,
}

// applyLifecycle runs one archive, restore or void in a transaction: the
// company's rules, the repository write, the entity's AfterLifecycle hook, then
// the event. A void is announced as the move of the status it is.
func (s *CRUDService) applyLifecycle(
	ctx context.Context,
	id, action string,
	eventType events.Type,
	write func(txCtx context.Context) (map[string]any, error),
) (map[string]any, error) {
	ctx = logging.WithOperation(ctx, s.cfg.Module, strings.ToUpper(action[:1])+action[1:]+s.cfg.EntityName)
	var result map[string]any
	extension := extensions.Write{Entity: s.cfg.EntityName, Operation: lifecycleOperations[action], ID: id}
	err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		before, err := s.askLifecycle(txCtx, id, action)
		if err != nil {
			return err
		}
		if err = s.extensions.Before(txCtx, extension); err != nil {
			return err
		}
		result, err = write(txCtx)
		if err != nil {
			return err
		}
		if s.cfg.AfterLifecycle != nil {
			if err := s.cfg.AfterLifecycle(txCtx, id, action, result); err != nil {
				return err
			}
		}
		s.extendAfterCommit(txCtx, extension)
		payload := maps.Clone(result)
		if action == LifecycleVoid {
			payload = events.MarkRecordChange(payload, events.RecordUpdated, s.recordStatus(before), s.recordStatus(result))
		}
		scope := tenant.FromContext(txCtx)
		return s.publishEvent(rulehooks.Settled(txCtx), eventType, scope.TenantID, scope.CompanyID, id, payload)
	})
	if err != nil {
		return nil, logging.LogAndReturn(ctx, "crud."+action+".failed", err)
	}
	return entitypolicy.WithoutSecretFields(result), nil
}
