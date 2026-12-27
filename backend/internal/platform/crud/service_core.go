package crud

import (
	"context"
	"log/slog"
	"maps"

	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/cache"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/extensions"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *CRUDService) Repo() plugincaps.CRUDPort {
	return s.repo
}

// applyEntityPolicyDefaults fills in Voidable and Archivable from entitypolicy
// when the caller did not set them explicitly. This ensures manifest-declared
// FlagVoidable / FlagArchivable traits (wired at boot via entitywire) are
// automatically reflected in EntityConfig without requiring every CRUD service
// to duplicate the flag in its config struct.
func applyEntityPolicyDefaults(cfg *EntityConfig) {
	if cfg.EntityName == "" {
		return
	}
	if !cfg.NoVoidable && !cfg.Voidable {
		cfg.Voidable = entitypolicy.IsVoidable(cfg.EntityName)
	}
	if !cfg.NoArchivable && !cfg.Archivable {
		cfg.Archivable = entitypolicy.IsArchivable(cfg.EntityName)
	}
}

// NewCRUDService creates a generic CRUD service for the given entity config.
func NewCRUDService(
	cfg EntityConfig,
	repo plugincaps.CRUDPort,
	eventBus *events.Bus,
	rdb *redis.Client,
	outbox events.OutboxWriter,
	txMgr db.TxManager,
) *CRUDService {
	applyEntityPolicyDefaults(&cfg)
	if repo == nil || outbox == nil || txMgr == nil {
		panic("crud: CRUD port, outbox and TxManager are required for entity " + cfg.EntityName)
	}
	s := &CRUDService{
		cfg:      cfg,
		repo:     repo,
		eventBus: eventBus,
		rdb:      rdb,
		outbox:   outbox,
		txMgr:    txMgr,
	}
	if eventBus != nil && rdb != nil {
		s.subscribeToInvalidationEvents()
	}
	return s
}

// NewCRUDServiceFromDeps creates a generic CRUD service using standard service dependencies.
func NewCRUDServiceFromDeps(cfg EntityConfig, deps pluginkit.ServiceDeps) *CRUDService {
	return NewCRUDService(cfg, deps.CRUD, deps.EventBus, deps.Redis, deps.Outbox, deps.TxMgr).
		WithAudit(deps.Audit).
		WithExtensions(deps.Extensions).
		WithRules(deps.Rules)
}

func (s *CRUDService) subscribeToInvalidationEvents() {
	handler := func(ctx context.Context, event events.Event) error {
		s.invalidateListCache(ctx, s.cfg.EntityName)

		// Invalidate cross-entity lists if configured
		for _, entity := range s.cfg.Invalidates {
			s.invalidateListCache(ctx, entity)
		}
		return nil
	}
	name := "crud.cache." + s.cfg.EntityName
	for _, eventType := range []events.Type{
		s.cfg.EventCreated,
		s.cfg.EventUpdated,
		s.cfg.EventDeleted,
		events.EntityArchived,
		events.EntityRestored,
		events.EntityVoided,
		events.EntityDeleted,
	} {
		if eventType != "" {
			s.eventBus.Subscribe(eventType, name, handler)
		}
	}
}

// WithAudit attaches an AuditWriter to the service.
func (s *CRUDService) WithAudit(writer audit.Writer) *CRUDService {
	s.audit = writer
	return s
}

// WithExtensions sets the registry whose hooks run around this entity's writes.
func (s *CRUDService) WithExtensions(registry *extensions.Registry) *CRUDService {
	s.extensions = registry
	return s
}

// WithRules sets the judge that puts the company's own rules to this entity's
// writes.
func (s *CRUDService) WithRules(judge *rulehooks.Judge) *CRUDService {
	s.rules = judge
	return s
}

// RDB returns the service's Redis client.
func (s *CRUDService) RDB() *redis.Client {
	return s.rdb
}

// Outbox returns the service's outbox writer.
func (s *CRUDService) Outbox() events.OutboxWriter {
	return s.outbox
}

// Cache returns a cache store backed by the service's Redis client.
func (s *CRUDService) Cache() *cache.Store {
	return cache.New(s.rdb)
}

func (s *CRUDService) List(
	ctx context.Context,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	ctx = logging.WithOperation(ctx, s.cfg.Module, "List"+s.cfg.EntityName)
	ctx, finish := s.instrument(ctx, "list")
	var err error
	defer func() { finish(err) }()

	listFilters := maps.Clone(filters)
	if listFilters == nil {
		listFilters = make(map[string]any)
	}
	if s.cfg.SoftDeleteField != "" {
		if _, ok := listFilters[s.cfg.SoftDeleteField]; !ok {
			listFilters[s.cfg.SoftDeleteField] = nil
		}
	}
	if pagination.WantsTotal(listFilters) {
		listFilters = pagination.IncludeTotal(listFilters)
	} else {
		listFilters = pagination.SkipTotal(listFilters)
	}

	var items []map[string]any
	var total int64
	const maxCacheOffset = 10 * 200 // 10 pages × max page size
	if s.rdb != nil && int(offset) < maxCacheOffset && limit > 0 && cache.IsCacheableEntity(s.cfg.EntityName) {
		scope := tenant.FromContext(ctx)
		items, total, err = s.Cache().GetEntityListOrFetch(
			ctx,
			s.cfg.EntityName,
			scope.TenantID,
			scope.CompanyID,
			listFilters,
			int(limit),
			int(offset),
			func(ctx context.Context, _ int64) ([]map[string]any, int64, error) {
				return s.repo.List(ctx, s.cfg.EntityName, listFilters, limit, offset)
			},
		)
	} else {
		items, total, err = s.repo.List(ctx, s.cfg.EntityName, listFilters, limit, offset)
	}
	if err != nil {
		return nil, 0, logging.LogAndReturn(ctx, "crud.list.failed", err)
	}

	logging.InfraEvent(
		ctx, slog.LevelDebug, "crud.list.completed",
		slog.String("entity", s.cfg.EntityName),
		slog.Int64("total", total),
		slog.Int("returned", len(items)),
	)
	return entitypolicy.StripSecretFieldsList(items), total, nil
}

// Get reads the row from the repository. Single rows are never served from a
// cache: domain services write through the repository directly, so a cached
// row could be stale for any status or balance check made on it.
func (s *CRUDService) Get(ctx context.Context, id string) (_ map[string]any, err error) {
	ctx = logging.WithOperation(ctx, s.cfg.Module, "Get"+s.cfg.EntityName)
	ctx, finish := s.instrument(ctx, "get")
	defer func() { finish(err) }()

	result, err := s.getFresh(ctx, id)
	if err != nil {
		return nil, err
	}
	return entitypolicy.WithoutSecretFields(result), nil
}

func (s *CRUDService) getFresh(ctx context.Context, id string) (map[string]any, error) {
	result, err := s.repo.Get(ctx, s.cfg.EntityName, id)
	if err != nil {
		if apperr.IsNotFound(err) {
			return nil, err
		}
		return nil, logging.LogAndReturn(ctx, "crud.get.failed", err)
	}
	if s.cfg.SoftDeleteField != "" && result[s.cfg.SoftDeleteField] != nil {
		return nil, apperr.NotFound(s.cfg.EntityName, id)
	}
	return result, nil
}
