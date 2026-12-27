package crud

import (
	"context"

	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/extensions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

// Hook is a function invoked at a specific lifecycle point (BeforeCreate,
// AfterCreate, etc.). These are intentionally kept in this package rather than
// extracted into a lifecycle/ subpackage because they are simple function types
// tightly coupled to EntityConfig — splitting would add indirection for ~4
// lines of type definitions with no testability or reuse benefit.
type Hook func(ctx context.Context, data map[string]any) error

// UpdateHook receives the entity id alongside the payload.
type UpdateHook func(ctx context.Context, id string, data map[string]any) error

// EntityConfig declares everything unique about an entity. The generic CRUD
// service handles the rest (ID generation, timestamps, validation, events,
// audit, logging).
type EntityConfig struct {
	EntityName    string      // table/entity key, e.g. "Product"
	Module        string      // logging module name, e.g. "catalog"
	EventCreated  events.Type // optional: publish after create
	EventUpdated  events.Type // optional: publish after update
	EventDeleted  events.Type // optional: publish after delete
	DefaultStatus string      // set on create when status is empty

	// StatusEvents maps a status value to a domain event published (in-tx, via
	// the same outbox as EventUpdated) when an update transitions the configured
	// status field to that value — e.g. {"awarded": events.RFQAwarded}. This lets
	// generic/CRUD-only entities emit lifecycle-transition events (so workflow
	// triggers like "On RFQ Awarded" fire) without a dedicated service method.
	// No-op when nil. StatusField defaults to "status" when empty.
	StatusEvents map[string]events.Type
	StatusField  string
	// EventPayload adds to the payload of every event the entity publishes
	// (created, updated, status), in the write's transaction: names a
	// workflow template shows that the row only holds as ids.
	EventPayload func(ctx context.Context, payload map[string]any)
	// Validators handle entity data validation on create/update
	Validators      []Validator
	SearchFields    []string
	NormalizeCreate Hook       // canonicalize create input before validation
	NormalizeUpdate UpdateHook // canonicalize the incoming patch before merge/validation
	BeforeCreate    Hook
	AfterCreate     Hook       // side effects after insert
	BeforeUpdate    UpdateHook // mutate data before update
	AfterUpdate     UpdateHook // side effects after update
	BeforeDelete    func(ctx context.Context, id string) error
	// AfterLifecycle runs after Archive, Restore or Void wrote the row (action is
	// one of the Lifecycle* constants; row is the row as written), inside the
	// same transaction: an error rolls the transition back, so a hook can also
	// refuse it.
	AfterLifecycle func(ctx context.Context, id, action string, row map[string]any) error

	EnableRevision bool // automatically capture state snapshots on update
	// GetRevisionMetadata extracts extra context (e.g. parent_id) for the revision.
	GetRevisionMetadata func(data map[string]any) map[string]any

	// Invalidates lists other entities that should be invalidated when this entity changes.
	Invalidates []string

	// SoftDeleteField if set, the service will perform a logical deletion by setting
	// this field to the current timestamp instead of hard deleting.
	SoftDeleteField string

	// Voidable marks entities that support the void lifecycle transition (status→voided).
	// When false (default), requests to void an entity of this type are rejected with 409.
	Voidable bool
	// Archivable marks entities that support soft-archival (archived=true). When false
	// (default), archive/restore requests are rejected with 409.
	Archivable bool
	// NoArchivable opts out of entitypolicy Archivable inheritance (explicit disable).
	NoArchivable bool
	// NoVoidable opts out of entitypolicy Voidable inheritance (explicit disable).
	NoVoidable bool
}

// Service is the generic CRUD interface every entity can expose.
type Service interface {
	List(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
	Get(ctx context.Context, id string) (map[string]any, error)
	Create(ctx context.Context, data map[string]any) (map[string]any, error)
	Update(ctx context.Context, id string, data map[string]any) (map[string]any, error)
	// Rollback restores an entity to its state before the specified revision.
	Rollback(ctx context.Context, revisionID string) (map[string]any, error)
	// ListRevisions returns a paginated list of revisions for the entity.
	ListRevisions(
		ctx context.Context,
		filters map[string]any,
		limit, offset int32,
	) ([]EntityRevision, int64, error)
	Delete(ctx context.Context, id string) error
	Archive(ctx context.Context, id string) (map[string]any, error)
	Restore(ctx context.Context, id string) (map[string]any, error)
	Void(ctx context.Context, id string) (map[string]any, error)
	Search(ctx context.Context, query string, limit int) ([]map[string]any, error)
	SearchPage(ctx context.Context, query string, limit, offset int) ([]map[string]any, int64, error)
	Count(ctx context.Context, filters map[string]any) (int64, error)
	// ListData lists rows without counting them.
	ListData(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, error)
	Validate(ctx context.Context, data map[string]any) error

	// Repo returns the underlying entity repository.
	Repo() plugincaps.CRUDPort

	// Advanced query methods
	ListWithCursor(
		ctx context.Context,
		filters map[string]any,
		limit int32,
		cursor string,
	) ([]map[string]any, int64, int64, error)
	QueryPage(ctx context.Context, params plugincaps.QueryPageParams) (plugincaps.QueryPageResult, error)
	CountAdvanced(ctx context.Context, params plugincaps.QueryPageParams) (int64, error)

	// Batch operations
	BatchCreate(ctx context.Context, items []map[string]any) ([]map[string]any, error)
	BatchDelete(ctx context.Context, ids []string) error
}

// CRUDService is the generic implementation of Service.
type CRUDService struct {
	cfg      EntityConfig
	repo     plugincaps.CRUDPort
	eventBus *events.Bus
	audit    audit.Writer
	rdb      *redis.Client
	outbox   events.OutboxWriter
	txMgr    db.TxManager
	// extensions runs the hooks other modules declared on this entity.
	extensions *extensions.Registry
	// rules puts the company's own rules to this entity's writes.
	rules *rulehooks.Judge
}

// Config returns the EntityConfig for this service. Callers can use
// a duck-type assertion to access it without the interface coupling:
//
//	type Configurable interface{ Config() EntityConfig }
//	if c, ok := svc.(Configurable); ok { cfg := c.Config() }
func (s *CRUDService) Config() EntityConfig { return s.cfg }

// Compile-time check.
var _ Service = (*CRUDService)(nil)
