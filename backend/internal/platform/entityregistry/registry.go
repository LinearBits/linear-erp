package entityregistry

import (
	"sync"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

// StatusTransition mirrors pluginkit.StatusTransition without importing pluginkit
// (entityregistry sits below pluginkit in the import graph).
type StatusTransition struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// EntityDefinition holds global platform metadata for a business entity.
type EntityDefinition struct {
	Name            string // Canonical normalized name (e.g. "tenant", "product")
	CanonicalName   string // Original manifest name when provided (e.g. "LeaveRequest")
	Schema          string // Optional Postgres schema (empty or "public" uses default search_path)
	TableName       string // Backing PostgreSQL table name (e.g. "tenants", "products")
	Internal        bool   // Repository-only mapping; excluded from the public entity API.
	ReadOnly        bool   // Generic API permits reads; writes must use the domain service.
	AllowedStatuses []string
	DefaultStatus   string
	RequiredFields  []string
	Transitions     []StatusTransition
}

func cloneDefinition(def EntityDefinition) EntityDefinition {
	def.AllowedStatuses = append([]string(nil), def.AllowedStatuses...)
	def.RequiredFields = append([]string(nil), def.RequiredFields...)
	def.Transitions = append([]StatusTransition(nil), def.Transitions...)
	return def
}

// Registry stores entity definitions and is safe for concurrent use.
type Registry struct {
	mu          sync.RWMutex
	definitions map[string]EntityDefinition
}

// NewRegistry creates an empty entity registry.
func NewRegistry() *Registry {
	return &Registry{
		definitions: make(map[string]EntityDefinition),
	}
}

var defaultRegistry = NewRegistry()

// DefaultRegistry returns the process-wide entity registry used by the
// package-level helpers.
func DefaultRegistry() *Registry {
	return defaultRegistry
}

// SetDefaultRegistryForTest replaces the process-wide registry.
// Intended for tests and alternate composition roots only.
func SetDefaultRegistryForTest(reg *Registry) {
	if reg == nil {
		reg = NewRegistry()
	}
	defaultRegistry = reg
}

// Register registers a new entity definition in the global registry.
// Keys are normalized (lowercase, no separators) so PascalCase manifest names
// and API entity names resolve to the same entry.
func Register(def EntityDefinition) {
	DefaultRegistry().Register(def)
}

// Register registers a new entity definition in the registry.
func (r *Registry) Register(def EntityDefinition) {
	key := entitypolicy.NormalizeEntity(def.Name)
	canonical := def.CanonicalName
	if canonical == "" {
		canonical = def.Name
	}
	stored := cloneDefinition(def)
	stored.Name = key
	stored.CanonicalName = canonical
	r.mu.Lock()
	defer r.mu.Unlock()
	r.definitions[key] = stored
}

// Get retrieves an entity definition by name.
func Get(name string) (EntityDefinition, bool) {
	return DefaultRegistry().Get(name)
}

// Get retrieves an entity definition by name.
func (r *Registry) Get(name string) (EntityDefinition, bool) {
	def, ok := r.lookup(name)
	return cloneDefinition(def), ok
}

func (r *Registry) lookup(name string) (EntityDefinition, bool) {
	key := entitypolicy.NormalizeEntity(name)
	r.mu.RLock()
	defer r.mu.RUnlock()
	def, ok := r.definitions[key]
	return def, ok
}

// GetTableName is a convenience method to get the table name for an entity.
func GetTableName(name string) (string, bool) {
	return DefaultRegistry().GetTableName(name)
}

// GetTableName is a convenience method to get the table name for an entity.
func (r *Registry) GetTableName(name string) (string, bool) {
	def, ok := r.lookup(name)
	return def.TableName, ok
}

// GetTableRef returns the optional Postgres schema and table name for an entity.
func GetTableRef(name string) (schema string, table string, ok bool) {
	return DefaultRegistry().GetTableRef(name)
}

// GetTableRef returns the optional Postgres schema and table name for an entity.
func (r *Registry) GetTableRef(name string) (schema string, table string, ok bool) {
	def, ok := r.lookup(name)
	return def.Schema, def.TableName, ok
}

// QualifiedTableName returns schema.table when Schema is set and non-public,
// or bare TableName otherwise.
func (def EntityDefinition) QualifiedTableName() string {
	if def.Schema != "" && def.Schema != "public" {
		return def.Schema + "." + def.TableName
	}
	return def.TableName
}

// GetAll returns all registered entity definitions.
func (r *Registry) GetAll() []EntityDefinition {
	r.mu.RLock()
	defer r.mu.RUnlock()
	all := make([]EntityDefinition, 0, len(r.definitions))
	for _, def := range r.definitions {
		all = append(all, cloneDefinition(def))
	}
	return all
}

// GetAPIEntities returns only entities intentionally exposed through generic CRUD.
func GetAPIEntities() []EntityDefinition {
	return DefaultRegistry().GetAPIEntities()
}

// GetAPIEntities returns only entities intentionally exposed through generic CRUD.
func (r *Registry) GetAPIEntities() []EntityDefinition {
	all := r.GetAll()
	out := make([]EntityDefinition, 0, len(all))
	for _, def := range all {
		if !def.Internal {
			out = append(out, def)
		}
	}
	return out
}

// SchemaPayload returns the stable JSON object merged into GET /entities/{name}/schema.
func SchemaPayload(def EntityDefinition) map[string]any {
	payload := map[string]any{
		"entity": def.CanonicalName,
		"table":  def.TableName,
		"fields": map[string]string{"id": "string", "name": "string"},
	}
	if def.Schema != "" {
		payload["schema"] = def.Schema
	}
	if len(def.AllowedStatuses) > 0 {
		payload["allowedStatuses"] = append([]string(nil), def.AllowedStatuses...)
	}
	if def.DefaultStatus != "" {
		payload["defaultStatus"] = def.DefaultStatus
	}
	if len(def.RequiredFields) > 0 {
		payload["requiredFields"] = append([]string(nil), def.RequiredFields...)
	}
	if len(def.Transitions) > 0 {
		payload["transitions"] = append([]StatusTransition(nil), def.Transitions...)
	}
	if def.ReadOnly {
		payload["readOnly"] = true
	}
	return payload
}
