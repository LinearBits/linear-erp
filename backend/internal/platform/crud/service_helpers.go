package crud

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel/attribute"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/maps"
	"github.com/LinearBits/linear-erp/internal/platform/cache"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func logMutationFailure(ctx context.Context, event, location, step, entity, id string, err error) {
	logging.InfraEvent(
		ctx, slog.LevelError, event,
		logging.ErrorAttr(err),
		slog.String(logging.FieldFailureLocation, location),
		slog.String(logging.FieldFailureStep, step),
		slog.String("entity", entity),
		slog.String("id", id),
	)
}

// instrument starts a child span (nested under the HTTP entity.* span) and
// returns a finish func that records the span outcome and per-entity operation
// latency via the existing observability metric. Reuses the platform
// observability package rather than introducing a new metrics dependency.
func (s *CRUDService) instrument(ctx context.Context, op string) (context.Context, func(err error)) {
	start := time.Now()
	spanCtx, span := observability.StartSpan(ctx, "crud."+op)
	span.SetAttributes(
		attribute.String("crud.entity", s.cfg.EntityName),
		attribute.String("crud.op", op),
	)
	return spanCtx, func(err error) {
		outcome := "ok"
		if err != nil {
			span.RecordError(err)
			outcome = "error"
		}
		span.End()
		observability.RecordEntityQueryDuration(s.cfg.EntityName, op, time.Since(start))
		observability.RecordCRUDOp(s.cfg.EntityName, op, outcome)
	}
}

// --- internal helpers ---

func (s *CRUDService) publishEvent(
	ctx context.Context,
	eventType events.Type,
	tenantID, companyID, entityID string,
	payload map[string]any,
) error {
	if eventType == "" {
		return nil
	}
	if payload == nil {
		payload = make(map[string]any)
	}
	if s.cfg.EventPayload != nil {
		s.cfg.EventPayload(ctx, payload)
	}
	// The outbox keeps an event long after the change, and nobody who hears of
	// it needs a PIN hash or a token.
	entitypolicy.StripSecretFields(payload)
	events.NameRecord(payload, s.cfg.EntityName)
	payload["entity_name"] = s.cfg.EntityName
	events.StampWorkflowOrigin(ctx, payload)
	scope := tenant.FromContext(ctx)
	event := events.Event{
		Type:             eventType,
		TenantID:         tenantID,
		CompanyID:        companyID,
		ActorID:          scope.UserID,
		ImpersonatorID:   scope.ImpersonatorID,
		ImpersonatorRole: scope.ImpersonatorRole,
		EntityID:         entityID,
		Payload:          payload,
		DedupKey:         entityID + "." + string(eventType) + "." + uuid.NewString(),
	}
	if err := s.outbox.Enqueue(ctx, event); err != nil {
		if apperr.IsClientStatus(err) {
			return err
		}
		logging.InfraEvent(
			ctx, slog.LevelError, "crud.publish.outbox_enqueue_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "crud.service.publishEvent"),
			slog.String(logging.FieldFailureStep, "outbox_enqueue"),
			slog.String("entity", s.cfg.EntityName),
			slog.String("entity_id", entityID),
			slog.String("event_type", string(eventType)),
		)
		return fmt.Errorf("outbox enqueue: %w", err)
	}
	return nil
}

func (s *CRUDService) writeAudit(
	ctx context.Context,
	action, entityID, tenantID, companyID string,
	payload map[string]any,
) {
	s.writeAuditDetailed(ctx, action, entityID, tenantID, companyID, payload, nil)
}

func (s *CRUDService) writeAuditDetailed(
	ctx context.Context,
	action, entityID, tenantID, companyID string,
	payload map[string]any,
	oldData map[string]any,
) {
	if s.audit == nil {
		return
	}

	var diff map[string]maps.DiffResult
	if action == "update" && oldData != nil {
		diff = maps.Diff(oldData, payload)
	}

	logging.LogAuditTrail(
		ctx, "crud.entity."+action, s.cfg.EntityName, entityID, action,
		slog.String("module", s.cfg.Module),
		slog.Any("payload_sample", logging.RedactMap(payload)),
		slog.Int("diff_count", len(diff)),
	)

	if action == "update" && oldData != nil {
		s.audit.WriteUpdate(ctx, s.cfg.EntityName, entityID, oldData, payload)
	} else if action == "delete" {
		s.audit.WriteDelete(ctx, s.cfg.EntityName, entityID, oldData)
	} else if action == "create" {
		s.audit.WriteCreate(ctx, s.cfg.EntityName, entityID, payload)
	} else {
		s.audit.Write(ctx, s.cfg.EntityName, entityID, action, payload)
	}
}

// EntityName returns the configured entity name.
func (s *CRUDService) EntityName() string {
	return s.cfg.EntityName
}

// Module returns the configured module name.
func (s *CRUDService) Module() string {
	return s.cfg.Module
}

func (s *CRUDService) invalidateListCache(ctx context.Context, entity string) {
	if s.rdb == nil {
		return
	}
	scope := tenant.FromContext(ctx)
	// Use the shared key builder so non-company-scoped entities bump the same
	// (company-normalized) version key that reads/sets use.
	vKey := cache.EntityListVersionKey(scope.TenantID, scope.CompanyID, entity)
	if err := s.rdb.Incr(ctx, vKey).Err(); err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "crud.cache.list_invalidation_failed",
			slog.String("entity", entity),
			logging.ErrorAttr(err),
		)
	}
}

// CompositeService is a base service for domain modules that need generic CRUD
// plus domain-specific logic. It embeds CRUDService for all standard helpers.
type CompositeService struct {
	*CRUDService
}

// NewCompositeService creates a new CompositeService.
func NewCompositeService(
	cfg EntityConfig,
	repo plugincaps.CRUDPort,
	eventBus *events.Bus,
	rdb *redis.Client,
	outbox events.OutboxWriter,
	txMgr db.TxManager,
) *CompositeService {
	return &CompositeService{
		CRUDService: NewCRUDService(cfg, repo, eventBus, rdb, outbox, txMgr),
	}
}

// NewCompositeServiceFromDeps creates a new CompositeService using standard service dependencies.
func NewCompositeServiceFromDeps(cfg EntityConfig, deps pluginkit.ServiceDeps) *CompositeService {
	return &CompositeService{
		CRUDService: NewCRUDServiceFromDeps(cfg, deps),
	}
}

// Repo exposes the underlying repository for custom methods that need direct access.
func (cs *CompositeService) Repo() plugincaps.CRUDPort {
	return cs.repo
}

// EventBus exposes the event bus for custom event publishing.
func (cs *CompositeService) EventBus() *events.Bus {
	return cs.eventBus
}

// Config returns the entity config.
func (cs *CompositeService) Config() EntityConfig {
	return cs.cfg
}

// RDB returns the service's Redis client.
func (cs *CompositeService) RDB() *redis.Client {
	return cs.CRUDService.RDB()
}

// Outbox returns the service's outbox writer.
func (cs *CompositeService) Outbox() events.OutboxWriter {
	return cs.CRUDService.Outbox()
}

// Cache returns a cache store backed by the service's Redis client.
func (cs *CompositeService) Cache() *cache.Store {
	return cs.CRUDService.Cache()
}

// ContextWithOp is a convenience to set the operation context in custom methods.
func (cs *CompositeService) ContextWithOp(ctx context.Context, operation string) context.Context {
	return logging.WithOperation(ctx, cs.cfg.Module, operation)
}

// WriteAudit records a custom audit action using the service's audit writer.
func (cs *CompositeService) WriteAudit(ctx context.Context, action, entityID string, payload map[string]any) {
	tenantID := tenant.FromContext(ctx).TenantID
	if tenantID == "" {
		tenantID = Stringify(payload["tenant_id"])
	}
	companyID := tenant.FromContext(ctx).CompanyID
	if companyID == "" {
		companyID = Stringify(payload["company_id"])
	}
	cs.writeAudit(ctx, action, entityID, tenantID, companyID, payload)
}

// ResolveScopeIDs merges request-provided tenant/company IDs with the context scope.
func (cs *CompositeService) ResolveScopeIDs(
	ctx context.Context,
	tenantID, companyID string,
) (tenant.ResolvedScope, error) {
	return tenant.ResolveScope(ctx, tenantID, companyID)
}

// ResolveScope merges request-provided tenant/company IDs from a payload map with the context scope.
func (cs *CompositeService) ResolveScope(ctx context.Context, payload map[string]any) (tenant.ResolvedScope, error) {
	return cs.ResolveScopeIDs(ctx, Stringify(payload["tenant_id"]), Stringify(payload["company_id"]))
}

// LogInfraError logs an infrastructure-level error and returns a generic internal error.
func (cs *CompositeService) LogInfraError(ctx context.Context, op string, err error) error {
	return logging.LogInfraErrorAndReturn(ctx, cs.cfg.Module+"."+op+".failed", cs.cfg.Module+".service", op, err)
}

// LogDomainError logs a domain-level error and returns the error as-is (or wrapped).
func (cs *CompositeService) LogDomainError(ctx context.Context, op string, err error) error {
	return logging.LogDomainErrorAndReturn(ctx, cs.cfg.Module+"."+op+".failed", cs.cfg.Module+".service", op, err)
}

// BadRequest returns a structured BadRequest error.
func (cs *CompositeService) BadRequest(msg string) error {
	return apperr.BadRequest(msg)
}

// Forbidden returns a structured Forbidden error.
func (cs *CompositeService) Forbidden(msg string) error {
	return apperr.Forbidden(msg)
}

// InvalidateList manually bumps the list cache version for the given entity.
func (cs *CompositeService) InvalidateList(ctx context.Context, entity string) {
	cs.invalidateListCache(ctx, entity)
}

// PublishEventTx enqueues an event in the transactional outbox (or publishes
// it on the bus when no outbox is wired, as in unit tests).
func (cs *CompositeService) PublishEventTx(
	ctx context.Context,
	eventType events.Type,
	tenantID, companyID, entityID string,
	payload map[string]any,
) error {
	return cs.publishEvent(ctx, eventType, tenantID, companyID, entityID, payload)
}
