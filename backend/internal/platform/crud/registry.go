package crud

import (
	"errors"
	"log/slog"
	"strings"
	"sync"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/extensions"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

var (
	// ErrNilService is returned when a nil service is registered.
	ErrNilService = errors.New("crud registry: nil service")
	// ErrDuplicateEntity is returned when an entity is already registered.
	ErrDuplicateEntity = errors.New("crud registry: duplicate entity name")
)

// ServiceRegistry maintains a mapping from entity names (e.g., "Sale", "Customer")
// to their respective CRUD service implementations. This allows generic handlers
// to find and use module-specific business logic.
type ServiceRegistry struct {
	services   map[string]Service
	extensions *extensions.Registry
	rules      *rulehooks.Judge
	outbox     events.OutboxWriter
	audit      audit.Writer
	mu         sync.RWMutex
}

// NewServiceRegistry creates a new, empty ServiceRegistry.
func NewServiceRegistry() *ServiceRegistry {
	return &ServiceRegistry{
		services: make(map[string]Service),
	}
}

// SetExtensions gives the registry the hooks for entities that have no service
// of their own and are written through a generic one.
func (r *ServiceRegistry) SetExtensions(registry *extensions.Registry) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.extensions = registry
}

// Extensions returns the hooks set by SetExtensions.
func (r *ServiceRegistry) Extensions() *extensions.Registry {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.extensions
}

// SetRules gives the registry the judge that puts the company's own rules to
// the writes of entities without a service of their own.
func (r *ServiceRegistry) SetRules(judge *rulehooks.Judge) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rules = judge
}

// Rules returns the judge set by SetRules.
func (r *ServiceRegistry) Rules() *rulehooks.Judge {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.rules
}

// SetOutbox gives the registry where the changes of records without a service
// of their own are announced.
func (r *ServiceRegistry) SetOutbox(outbox events.OutboxWriter) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.outbox = outbox
}

// Outbox returns the outbox set by SetOutbox.
func (r *ServiceRegistry) Outbox() events.OutboxWriter {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.outbox
}

// SetAudit gives the registry the audit trail for entities without a service
// of their own.
func (r *ServiceRegistry) SetAudit(writer audit.Writer) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.audit = writer
}

// Audit returns the audit trail set by SetAudit.
func (r *ServiceRegistry) Audit() audit.Writer {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.audit
}

var defaultRegistry = NewServiceRegistry()

// DefaultRegistry returns the process-wide CRUD registry used by the
// compatibility facade.
func DefaultRegistry() *ServiceRegistry {
	return defaultRegistry
}

// SetDefaultRegistryForTest replaces the process-wide CRUD registry.
// Intended for tests and alternate composition roots only.
func SetDefaultRegistryForTest(reg *ServiceRegistry) {
	if reg == nil {
		reg = NewServiceRegistry()
	}
	defaultRegistry = reg
}

// Register adds a service to the process-wide CRUD registry.
func Register(entityName string, service Service) {
	DefaultRegistry().Register(entityName, service)
}

// Get retrieves the registered service for the given entity name from the
// process-wide CRUD registry.
func Get(entityName string) Service {
	return DefaultRegistry().Get(entityName)
}

// Register adds a service to the registry for the given entity name.
// Nil services are rejected with an error log. Duplicate entity names are
// ignored (first registration wins).
func (r *ServiceRegistry) Register(entityName string, service Service) {
	if err := r.register(entityName, service); err != nil {
		if errors.Is(err, ErrNilService) {
			logging.InfraEvent(
				logging.RootContext("platform", "crud"),
				slog.LevelError,
				"crud.registry.nil_service_rejected",
				slog.String(logging.FieldFailureLocation, "crud.ServiceRegistry.Register"),
				slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
				slog.String("entity", entityName),
			)
			return
		}
		if errors.Is(err, ErrDuplicateEntity) {
			existing := r.Get(entityName)
			existingModule := serviceModuleName(existing)
			newModule := serviceModuleName(service)
			if existingModule != "" && newModule != "" && existingModule != newModule {
				logging.InfraEvent(
					logging.RootContext("platform", "crud"),
					slog.LevelWarn,
					"crud.registry.duplicate_entity_ignored",
					slog.String(logging.FieldFailureLocation, "crud.ServiceRegistry.Register"),
					slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
					slog.String("entity", entityName),
					slog.String("existing_module", existingModule),
					slog.String("new_module", newModule),
				)
			}
		}
	}
}

func (r *ServiceRegistry) register(entityName string, service Service) error {
	if service == nil {
		return ErrNilService
	}
	key := registryEntityKey(entityName)
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.services[key]; exists {
		return ErrDuplicateEntity
	}
	r.services[key] = service
	return nil
}

// Get retrieves the registered service for the given entity name.
// Returns nil if no service is registered.
func (r *ServiceRegistry) Get(entityName string) Service {
	key := registryEntityKey(entityName)
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.services[key]
}

func serviceModuleName(service Service) string {
	if service == nil {
		return ""
	}
	if cs, ok := service.(interface{ Config() EntityConfig }); ok {
		if mod := strings.TrimSpace(cs.Config().Module); mod != "" {
			return mod
		}
	}
	if mo, ok := service.(interface{ Module() string }); ok {
		if mod := strings.TrimSpace(mo.Module()); mod != "" {
			return mod
		}
	}
	return ""
}

// ModuleOwner returns the owning plugin/module ID for entityName when known.
func (r *ServiceRegistry) ModuleOwner(entityName string) (string, bool) {
	svc := r.Get(entityName)
	if mod := serviceModuleName(svc); mod != "" {
		return mod, true
	}
	return "", false
}

func registryEntityKey(entityName string) string {
	return entitypolicy.NormalizeEntity(entityName)
}
