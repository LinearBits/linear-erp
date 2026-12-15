package entitypolicy

import (
	"strings"
	"sync"

	"github.com/LinearBits/linear-erp/internal/platform/constants"
)

// Behavior defines canonical traits for an entity that drive data isolation,
// lifecycle management, and UI defaults.
type Behavior struct {
	// TenantScoped indicates the table has a tenant_id column and must be filtered.
	TenantScoped bool
	// CompanyScoped indicates the table has a company_id column and should be filtered.
	CompanyScoped bool
	// Global indicates the entity allows records where tenant_id IS NULL (shared data).
	Global bool
	// GlobalWriteProtected requires tenant_id on create/update even when Global is true
	// (read-global / write-tenant-scoped pattern for seeded lookup tables).
	GlobalWriteProtected bool
	// Archivable indicates the entity supports archived/restored flags instead of hard delete.
	Archivable bool
	// Voidable indicates the entity is transactional and should be voided rather than deleted.
	Voidable bool
	// SoftDeletable indicates the entity has a deleted_at column for soft deletes.
	SoftDeletable bool
	// DefaultActive indicates the entity should default to 'active' status on creation.
	DefaultActive bool
	// PlatformOnly restricts every generic-API access to platform operators. Tenant
	// wildcard roles ("*") would otherwise satisfy the entity's RBAC resource.
	PlatformOnly bool
	// RestrictedFields are entity-specific fields that cannot be modified via generic CRUD.
	RestrictedFields []string
	// ListMaxPageSize caps list/page size for this entity (0 = platform default).
	ListMaxPageSize int
	// AllowedSortFields restricts ORDER BY columns (empty = DefaultSortFields).
	AllowedSortFields []string
	// AllowedFilterFields restricts filter keys (empty = DefaultIndexedFilterFields).
	AllowedFilterFields []string
}

// NormalizeEntity returns the canonical key for entity behavior lookup (lowercase, no separators).
func NormalizeEntity(entity string) string {
	k := strings.ToLower(strings.TrimSpace(entity))
	k = strings.ReplaceAll(k, "_", "")
	k = strings.ReplaceAll(k, "-", "")
	return k
}

// entityRegistry is the single source of truth for ERP-wide entity behaviors.
var (
	registryMu     sync.RWMutex
	entityRegistry = make(map[string]Behavior)
	initDefaults   = make(map[string]bool)
)

// Register dynamically adds an entity behavior policy to the registry.
// Re-registering merges non-zero list/sort/filter caps so manifest wiring
// does not clobber platform defaults (e.g. AuditLog page size).
func Register(entity string, b Behavior) {
	key := NormalizeEntity(entity)
	registryMu.Lock()
	defer registryMu.Unlock()
	if existing, ok := entityRegistry[key]; ok {
		b = mergeBehavior(existing, b)
	}
	entityRegistry[key] = b
}

// RegisterInitDefault registers a platform built-in default Behavior so
// selective suite builds (-tags erp_custom) can distinguish compiled-out suite
// defaults from explicit runtime drift.
func RegisterInitDefault(entity string, b Behavior) {
	key := NormalizeEntity(entity)
	registryMu.Lock()
	defer registryMu.Unlock()
	if existing, ok := entityRegistry[key]; ok {
		b = mergeBehavior(existing, b)
	}
	entityRegistry[key] = b
	initDefaults[key] = true
}

// IsInitDefault reports whether entity was registered as a built-in package default.
func IsInitDefault(entity string) bool {
	key := NormalizeEntity(entity)
	registryMu.RLock()
	defer registryMu.RUnlock()
	return initDefaults[key]
}

// Unregister removes an entity's behavior; tests use it to drop temporary
// entities so the process-wide registry stays consistent for later tests.
func Unregister(entity string) {
	key := NormalizeEntity(entity)
	registryMu.Lock()
	defer registryMu.Unlock()
	delete(entityRegistry, key)
}

func mergeBehavior(existing, incoming Behavior) Behavior {
	out := incoming
	if out.ListMaxPageSize == 0 {
		out.ListMaxPageSize = existing.ListMaxPageSize
	}
	if len(out.AllowedSortFields) == 0 {
		out.AllowedSortFields = existing.AllowedSortFields
	}
	if len(out.AllowedFilterFields) == 0 {
		out.AllowedFilterFields = existing.AllowedFilterFields
	}
	if len(out.RestrictedFields) == 0 {
		out.RestrictedFields = existing.RestrictedFields
	}
	// Additive booleans: false never overwrites true.
	out.TenantScoped = out.TenantScoped || existing.TenantScoped
	out.CompanyScoped = out.CompanyScoped || existing.CompanyScoped
	out.Global = out.Global || existing.Global
	out.GlobalWriteProtected = out.GlobalWriteProtected || existing.GlobalWriteProtected
	out.Archivable = out.Archivable || existing.Archivable
	out.Voidable = out.Voidable || existing.Voidable
	out.SoftDeletable = out.SoftDeletable || existing.SoftDeletable
	out.DefaultActive = out.DefaultActive || existing.DefaultActive
	out.PlatformOnly = out.PlatformOnly || existing.PlatformOnly
	return out
}

// GetBehavior returns the registered traits for an entity. If unknown, it
// defaults to standard tenant-and-company scoping for safety.
func GetBehavior(entity string) Behavior {
	key := NormalizeEntity(entity)
	registryMu.RLock()
	b, ok := entityRegistry[key]
	registryMu.RUnlock()
	if ok {
		return b
	}
	// Fallback: assume standard isolation for unknown entities.
	return Behavior{
		TenantScoped:  true,
		CompanyScoped: true,
	}
}

// IsTenantScoped reports whether the entity requires tenant_id filtering.
func IsTenantScoped(entity string) bool {
	return GetBehavior(entity).TenantScoped
}

// IsCompanyScoped reports whether the entity requires company_id filtering.
func IsCompanyScoped(entity string) bool {
	return GetBehavior(entity).CompanyScoped
}

// IsGlobal reports whether the entity allows null tenant_id (shared data).
func IsGlobal(entity string) bool {
	return GetBehavior(entity).Global
}

// identityEntities are tenant-owned principals/credentials. They may be marked
// Global so platform operators can list unscoped rows, but tenant-scoped
// callers must never match tenant_id IS NULL (platform operator directory leak).
func isIdentityEntity(entity string) bool {
	switch NormalizeEntity(entity) {
	case "user", "userrole":
		return true
	default:
		return false
	}
}

// IncludesNullTenantRows reports whether a Global entity's tenant-scoped reads
// should also match tenant_id IS NULL (shared catalog / templates). Identity
// entities stay tenant-exact even when Global is true.
func IncludesNullTenantRows(entity string) bool {
	return IsGlobal(entity) && !isIdentityEntity(entity)
}

// IsPlatformOnly reports whether only platform operators may access the entity.
func IsPlatformOnly(entity string) bool {
	return GetBehavior(entity).PlatformOnly
}

// IsGlobalWriteProtected reports whether global-readable entities require tenant_id on writes.
func IsGlobalWriteProtected(entity string) bool {
	return GetBehavior(entity).GlobalWriteProtected
}

// IsArchivable reports whether the entity supports archived/restored flags.
func IsArchivable(entity string) bool {
	return GetBehavior(entity).Archivable
}

// IsVoidable reports whether the entity uses voiding instead of hard delete.
func IsVoidable(entity string) bool {
	return GetBehavior(entity).Voidable
}

// IsSoftDeletable reports whether the entity supports soft deletes via deleted_at.
func IsSoftDeletable(entity string) bool {
	return GetBehavior(entity).SoftDeletable
}

// ShouldDefaultActive reports whether the entity should start with 'active' status.
func ShouldDefaultActive(entity string) bool {
	return GetBehavior(entity).DefaultActive
}

// MaxListPageSize returns the effective max page size for entity list queries.
func MaxListPageSize(entity string) int {
	if max := GetBehavior(entity).ListMaxPageSize; max > 0 {
		return max
	}
	return constants.MaxListSize
}

func init() {
	// Global read / tenant-scoped write (see backend/docs/reviews/global-entity-audit.md).
	RegisterInitDefault("cashtransactionreason", Behavior{
		Global:               true,
		GlobalWriteProtected: true,
		TenantScoped:         true,
		CompanyScoped:        true,
	})
	RegisterInitDefault("unitofmeasure", Behavior{
		Global:               true,
		GlobalWriteProtected: true,
		TenantScoped:         true,
		CompanyScoped:        true,
	})
	for _, entity := range []string{"roletemplate", "tasktemplate"} {
		RegisterInitDefault(entity, Behavior{
			Global:               true,
			GlobalWriteProtected: true,
			TenantScoped:         true,
			CompanyScoped:        true,
		})
	}
	RegisterInitDefault("taxrule", Behavior{
		TenantScoped:  true,
		CompanyScoped: true,
		Archivable:    true,
	})
	// High-volume audit entities: keep page sizes conservative for list scans.
	RegisterInitDefault("auditlog", Behavior{
		TenantScoped:    true,
		CompanyScoped:   true,
		ListMaxPageSize: 100,
	})
	RegisterInitDefault("sale", Behavior{
		TenantScoped:    true,
		CompanyScoped:   true,
		Voidable:        true,
		ListMaxPageSize: 100,
	})
	RegisterInitDefault("notification", Behavior{
		TenantScoped:    true,
		CompanyScoped:   true,
		ListMaxPageSize: 100,
	})
}
