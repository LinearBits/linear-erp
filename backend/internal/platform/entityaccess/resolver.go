// Package entityaccess is the one implementation of the generic entity
// policy: which CRUD service serves an entity, who may call it, which rows and
// fields the caller reaches, and how a write is locked. The entity HTTP API
// and the workflow ERP nodes both go through it, so a record is exactly as
// reachable from an automation as it is from the API.
package entityaccess

import (
	"sync"

	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/recordfields"
)

// Resolver resolves the CRUD service of an entity: the service a module
// registered, or else a generic service so platform-wide hooks (validation,
// audit, events) still run. It is safe for concurrent use.
type Resolver struct {
	registry *crud.ServiceRegistry
	repo     plugincaps.CRUDPort
	eventBus *events.Bus
	rdb      *redis.Client
	outbox   events.OutboxWriter
	txMgr    db.TxManager

	mu      sync.Mutex
	generic map[string]crud.Service
}

// NewResolver returns a resolver over registry. repo, outbox and txMgr back
// the generic fallback services; eventBus and rdb are optional.
func NewResolver(
	registry *crud.ServiceRegistry,
	repo plugincaps.CRUDPort,
	eventBus *events.Bus,
	rdb *redis.Client,
	outbox events.OutboxWriter,
	txMgr db.TxManager,
) *Resolver {
	return &Resolver{
		registry: registry,
		repo:     repo,
		eventBus: eventBus,
		rdb:      rdb,
		outbox:   outbox,
		txMgr:    txMgr,
		generic:  make(map[string]crud.Service),
	}
}

// Service returns the CRUD service for entity.
func (r *Resolver) Service(entity string) crud.Service {
	if svc := r.registry.Get(entity); svc != nil {
		return svc
	}
	key := entitypolicy.NormalizeEntity(entity)
	r.mu.Lock()
	defer r.mu.Unlock()
	if svc := r.registry.Get(entity); svc != nil {
		return svc
	}
	if svc := r.generic[key]; svc != nil {
		return svc
	}
	// A generic service publishes the generic record events (entity.created,
	// entity.updated, entity.status_changed): an entity's own events are
	// configured on the service its module registers. It is kept, so it goes by
	// the record type's own name: events and the audit trail carry that one
	// whichever way the first caller spelled it.
	config := crud.EntityConfigFor(recordfields.Spelled(entity), "generic")
	svc := crud.NewCRUDService(config, r.repo, r.eventBus, r.rdb, r.outbox, r.txMgr).
		WithAudit(r.registry.Audit()).
		WithExtensions(r.registry.Extensions()).
		WithRules(r.registry.Rules())
	r.generic[key] = svc
	return svc
}
