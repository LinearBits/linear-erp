package http

import (
	"context"
	"regexp"

	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	platformaudit "github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/cache"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const (
	maxEntityNameLen = 100
	maxOffsetDepth   = 100000
	maxPage          = 2000
	countModeExact   = "exact"
	countModePending = "pending"
)

var safeIdentifier = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

type EntityHandler struct {
	repo       plugincaps.CRUDPort
	cache      *cache.Store
	txMgr      db.TxManager
	audit      platformaudit.Writer
	registry   *crud.ServiceRegistry
	eventBus   *events.Bus
	rdb        *redis.Client
	outbox     events.OutboxWriter
	pluginHost *pluginkit.Host
	enabled    pluginkit.EnablementReader
	auth       plugincaps.AuthorizationPort

	// services resolves an entity's CRUD service; it is rebuilt whenever one
	// of its dependencies is replaced by a With* option.
	services *entityaccess.Resolver
}

// NewEntityHandler returns the generic entity handler; auth gates every
// entity route. repo, txMgr, outbox and auth are required; cache is optional.
func NewEntityHandler(repo plugincaps.CRUDPort, txMgr db.TxManager, cache *cache.Store, outbox events.OutboxWriter, auth plugincaps.AuthorizationPort) *EntityHandler {
	if repo == nil || txMgr == nil || outbox == nil || auth == nil {
		panic("http: NewEntityHandler requires a CRUD port, transaction manager, outbox and authorizer")
	}
	h := &EntityHandler{
		repo:     repo,
		cache:    cache,
		txMgr:    txMgr,
		outbox:   outbox,
		registry: crud.DefaultRegistry(),
		auth:     auth,
	}
	return h.resetServices()
}

func (h *EntityHandler) WithEventBus(eb *events.Bus) *EntityHandler {
	h.eventBus = eb
	return h.resetServices()
}

func (h *EntityHandler) WithRedis(r *redis.Client) *EntityHandler {
	h.rdb = r
	return h.resetServices()
}

// WithRegistry overrides the default GlobalRegistry (useful for testing).
func (h *EntityHandler) WithRegistry(r *crud.ServiceRegistry) *EntityHandler {
	h.registry = r
	return h.resetServices()
}

func (h *EntityHandler) resetServices() *EntityHandler {
	h.services = entityaccess.NewResolver(h.registry, h.repo, h.eventBus, h.rdb, h.outbox, h.txMgr)
	return h
}

// access is the shared entity policy (rows, fields, write lock) applied for
// the caller of the current request.
func (h *EntityHandler) access() *entityaccess.Service {
	return entityaccess.New(h.repo, h.txMgr, h.auth, h.services)
}

// WithAudit attaches an audit.Writer.
func (h *EntityHandler) WithAudit(audit platformaudit.Writer) *EntityHandler {
	h.audit = audit
	return h
}

// WithPluginGating enables per-tenant plugin-enablement gating of the generic
// entities API. The entities endpoint is mounted once (not per-plugin), so
// without this a plugin-owned entity stays fully CRUD-able even after the
// owning plugin is disabled for a tenant — mirroring the gap the /functions
// gate already closes. A nil host leaves the handler ungated (e.g. tests).
func (h *EntityHandler) WithPluginGating(host *pluginkit.Host, enabled pluginkit.EnablementReader) *EntityHandler {
	h.pluginHost = host
	h.enabled = enabled
	return h
}

func (h *EntityHandler) getService(entityName string) crud.Service {
	return h.services.Service(entityName)
}

// writeAudit emits an audit entry for mutating operations. It is a no-op when no
// audit writer is configured so existing test setups are unaffected.
func (h *EntityHandler) writeAudit(ctx context.Context, entity, entityID, action string) {
	if h.audit != nil {
		h.audit.WriteEntry(ctx, platformaudit.Entry{
			EntityType: entity,
			EntityID:   entityID,
			Action:     action,
		})
	}
}
