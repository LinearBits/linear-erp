// Package plugin defines the contract that turns a feature module into a
// self-describing, dependency-aware, tenant-gated
//
// A plugin builds on the existing Module wiring: it still registers
// routes, functions, subscribers and metadata exactly the same way, but it
// ALSO publishes a [Manifest] declaring its identity, dependencies, the
// capabilities it provides and requires, the permissions and entities it owns,
// and whether it is enabled by default.
//
// The platform uses manifests to:
//   - order startup so dependencies wire before dependents,
//   - validate that every required capability is provided by some plugin,
//   - auto-register declared permissions (RBAC) and entities (entity registry),
//   - gate plugins per tenant against the tenant_modules table,
//   - expose an installed-plugin catalogue to the frontend.
//
// This is a compile-time plugin model: plugins are linked into the binary and
// self-register via init(), but they are otherwise decoupled from one another —
// a plugin depends on capability ports (interfaces resolved at runtime through
// the service registry), never on a sibling plugin's concrete package.
package pluginkit

import (
	"fmt"
	"log/slog"
	"regexp"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/extensions"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func logManifestValidation(event string, err error, pluginID string) {
	logging.InfraEvent(
		logging.RootContext("platform", "plugin"),
		slog.LevelWarn,
		event,
		logging.ErrorAttr(err),
		slog.String(logging.FieldFailureLocation, "Manifest.Validate"),
		slog.String(logging.FieldFailureStep, "validate"),
		slog.String("plugin", pluginID),
	)
}

// Capability is a named contract a plugin can Provide or Require. A required
// capability must be provided by exactly one enabled plugin at bootstrap, or
// the host fails fast. Capability names are dot-namespaced, e.g.
// "inventory.stock", "sales.policy", "sales.lookup".
type Capability string

// Permission declares an RBAC resource and the actions a plugin owns. The host
// registers these so role definitions can grant them without core edits.
type Permission struct {
	Resource string   `json:"resource"`
	Actions  []string `json:"actions"`
}

// StatusTransition declares an allowed status change for lifecycle-driven entities.
type StatusTransition struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Entity declares a business entity (and its backing table) owned by a
// The host registers these with the global entity registry so generic CRUD,
// schema introspection and audit work for plugin-owned data.
type Entity struct {
	Name             string   `json:"name"`
	Schema           string   `json:"schema,omitempty"`
	Table            string   `json:"table"`
	ReadOnly         bool     `json:"readOnly,omitempty"`
	PolicyFlags      uint32   `json:"policyFlags,omitempty"`
	RestrictedFields []string `json:"restrictedFields,omitempty"`
	// AllowedFilterFields lists entity-specific indexed filter keys merged onto
	// platform defaults at bootstrap (see entitypolicy.MergeDefaultFilterFields).
	AllowedFilterFields []string `json:"allowedFilterFields,omitempty"`
	// AllowedSortFields lists entity-specific ORDER BY columns merged onto
	// platform defaults at bootstrap (see entitypolicy.MergeDefaultSortFields).
	AllowedSortFields []string `json:"allowedSortFields,omitempty"`
	// AllowedStatuses lists valid status values for Spec-driven validation/UI.
	AllowedStatuses []string `json:"allowedStatuses,omitempty"`
	// DefaultStatus is applied on create when status is omitted.
	DefaultStatus string `json:"defaultStatus,omitempty"`
	// RequiredFields lists field keys required on create (and when present on update).
	RequiredFields []string `json:"requiredFields,omitempty"`
	// Transitions optionally documents allowed status changes for workbench/UI.
	Transitions []StatusTransition `json:"transitions,omitempty"`
}

const (
	FlagTenantScoped uint32 = 1 << iota
	FlagCompanyScoped
	FlagGlobal
	FlagArchivable
	FlagSoftDeletable
	FlagVoidable
	FlagDefaultActive
	FlagStandardIsolation = FlagTenantScoped | FlagCompanyScoped
)

// Events declares the domain event types a plugin publishes and subscribes to.
// Declared for documentation, dependency reasoning and the catalogue; the
// actual subscription still happens in Module.RegisterSubscribers.
type Events struct {
	Publishes  []string `json:"publishes,omitempty"`
	Subscribes []string `json:"subscribes,omitempty"`
}

// CommandSpec describes a command this plugin contributes to the command bus.
// It enables auto-registration, OpenAPI generation, and audit schema validation
// without requiring the caller to import the plugin's command package directly.
type CommandSpec struct {
	// Name is the command identifier (matches Command.Name()).
	Name string `json:"name"`
	// Description is a human-readable summary shown in admin UIs and OpenAPI docs.
	Description string `json:"description,omitempty"`
	// RequiredPermission is the resource+action that the authorization middleware
	// enforces. Format: "Resource:action", e.g. "Sale:create".
	RequiredPermission string `json:"requiredPermission,omitempty"`
	// Idempotent declares whether the command is safe to replay without side effects.
	// Used by the command bus to decide whether to enforce idempotency-key checking.
	Idempotent bool `json:"idempotent,omitempty"`
}

// ConfigSchemaField declares a single typed configuration value a plugin reads
// at startup. Used to generate UI forms and validate plugin config at boot.
type ConfigSchemaField struct {
	Key         string `json:"key"`
	Type        string `json:"type"` // "string" | "int" | "bool" | "url" | "secret"
	Description string `json:"description,omitempty"`
	Default     string `json:"default,omitempty"`
	Required    bool   `json:"required,omitempty"`
}

// CatalogStatusValues enumerates the allowed CatalogStatus values.
var CatalogStatusValues = map[string]bool{
	"production": true,
	"promoted":   true,
	"scaffold":   true,
	"planned":    true,
	"beta":       true,
	"deprecated": true,
}

// Manifest is the static, declarative description of a  It contains no
// runtime state and is safe to register at init() time before services wire.
type Manifest struct {
	// ID is the stable, unique plugin identifier (matches the module Name() and
	// the modules.code column used for per-tenant enablement). Lower-snake/kebab.
	ID string `json:"id"`
	// Version is the plugin's semantic version.
	Version string `json:"version"`
	// Title and Description are human-facing catalogue copy.
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`

	// DependsOn lists plugin IDs that must wire before this one.
	DependsOn []string `json:"dependsOn,omitempty"`
	// DependsOnVersion declares minimum version requirements for DependsOn entries.
	// Key: plugin ID, Value: minimum semver (e.g. "1.2.0"). Validated at boot.
	DependsOnVersion map[string]string `json:"dependsOnVersion,omitempty"`
	// Conflicts lists plugin IDs that are mutually exclusive with this one.
	// The host refuses to boot if both this plugin and any listed plugin are present.
	Conflicts []string `json:"conflicts,omitempty"`
	// Provides lists capabilities this plugin registers for others to consume.
	Provides []Capability `json:"provides,omitempty"`
	// Requires lists capabilities this plugin cannot work without. Enabling the
	// plugin for a tenant requires their providers to be enabled too, and their
	// providers are always constructed alongside it.
	Requires []Capability `json:"requires,omitempty"`
	// Uses lists capabilities this plugin consumes only while their provider is
	// enabled for the tenant; otherwise a resolve fails with
	// plugincaps.ErrCapabilityUnavailable and the plugin skips the dependent
	// step. Uses imposes no enablement or construction constraint.
	Uses []Capability `json:"uses,omitempty"`

	// Permissions, Entities and Events declare the plugin's owned surface area.
	Permissions []Permission `json:"permissions,omitempty"`
	Entities    []Entity     `json:"entities,omitempty"`
	Events      Events       `json:"events,omitempty"`
	// Extends lists the records of other modules this plugin acts on, and when.
	// The module implements RecordExtender with one hook for each entry.
	Extends []extensions.Declaration `json:"extends,omitempty"`

	// PersonalData declares what the plugin's tables keep about customers and
	// employees, for privacy requests.
	PersonalData []PersonalTable `json:"-"`

	// CustomerRecords declares the columns that name a customer, for joining
	// two customer cards.
	CustomerRecords []CustomerRecords `json:"-"`

	// MadeAlong are rows the plugin makes by itself for a new record. Undoing
	// an import does not take them for a sign that somebody uses the record.
	MadeAlong []MadeAlong `json:"-"`

	// Commands declares the command-bus operations this plugin contributes.
	// Used for OpenAPI generation, auto-registration, and audit schema validation.
	Commands []CommandSpec `json:"commands,omitempty"`

	// ConfigSchema declares the configuration fields this plugin reads at startup.
	// Used to generate admin UI forms and validate values at boot.
	ConfigSchema []ConfigSchemaField `json:"configSchema,omitempty"`

	// Functions and Routes are the function names and route prefixes the plugin
	// contributes. Declared for the catalogue and conflict detection; the actual
	// mounting still happens in Module.RegisterFunctions / RegisterRoutes.
	Functions    []string `json:"functions,omitempty"`
	Routes       []string `json:"routes,omitempty"`
	PublicRoutes []string `json:"publicRoutes,omitempty"`

	// EnabledByDefault controls whether the plugin is active for a tenant that
	// has no explicit tenant_modules row. Core plugins are true.
	EnabledByDefault bool `json:"enabledByDefault"`

	// Core marks platform plugins that cannot be disabled per tenant.
	Core bool `json:"core,omitempty"`

	// MountAtRoot indicates the plugin routes should be mounted at /api/plugin-id
	// instead of /api/v1/plugins/plugin-id or similar subpaths.
	MountAtRoot bool `json:"mountAtRoot,omitempty"`

	// CatalogStatus communicates dev-review readiness in the plugin catalogue.
	// Values: "production" | "promoted" | "scaffold" | "planned" | "beta" | "deprecated".
	// Empty defaults to "production" for Core plugins and "scaffold" for
	// entityplugin-generated modules.
	CatalogStatus string `json:"catalogStatus,omitempty"`

	// ValidationError stores any error encountered during manifest assembly
	// so the registry can gracefully degrade instead of panicking.
	ValidationError error `json:"-"`
}

var (
	idPattern     = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	semverPattern = regexp.MustCompile(`^v?[0-9]+\.[0-9]+\.[0-9]+(-[a-zA-Z0-9.]+)?$`)
)

// Validate checks the manifest is internally well-formed. It does not check
// cross-plugin concerns (dependency resolution, capability satisfaction) —
// that is the Host's job.
func (m Manifest) Validate() error {
	if m.ID == "" {
		err := fmt.Errorf("plugin manifest: ID is required")
		logManifestValidation("manifest.identity_invalid", err, m.ID)
		return err
	}
	if !idPattern.MatchString(m.ID) {
		err := fmt.Errorf("plugin %q: ID must match %s", m.ID, idPattern.String())
		logManifestValidation("manifest.identity_invalid", err, m.ID)
		return err
	}
	if m.Version == "" {
		err := fmt.Errorf("plugin %q: Version is required", m.ID)
		logManifestValidation("manifest.identity_invalid", err, m.ID)
		return err
	}
	if !semverPattern.MatchString(m.Version) {
		err := fmt.Errorf("plugin %q: Version %q is not a valid semantic version", m.ID, m.Version)
		logManifestValidation("manifest.identity_invalid", err, m.ID)
		return err
	}
	if m.Title == "" {
		err := fmt.Errorf("plugin %q: Title is required", m.ID)
		logManifestValidation("manifest.identity_invalid", err, m.ID)
		return err
	}
	if strings.TrimSpace(m.Title) == "" {
		err := fmt.Errorf("plugin %q: Title must not be blank", m.ID)
		logManifestValidation("manifest.identity_invalid", err, m.ID)
		return err
	}
	if strings.TrimSpace(m.Title) != m.Title {
		err := fmt.Errorf("plugin %q: Title %q must not have surrounding whitespace", m.ID, m.Title)
		logManifestValidation("manifest.identity_invalid", err, m.ID)
		return err
	}
	if strings.TrimSpace(m.Description) != m.Description {
		err := fmt.Errorf("plugin %q: Description must not have surrounding whitespace", m.ID)
		logManifestValidation("manifest.identity_invalid", err, m.ID)
		return err
	}
	if strings.TrimSpace(m.CatalogStatus) != m.CatalogStatus {
		err := fmt.Errorf("plugin %q: CatalogStatus %q must not have surrounding whitespace", m.ID, m.CatalogStatus)
		logManifestValidation("manifest.identity_invalid", err, m.ID)
		return err
	}
	// Validate CatalogStatus when set.
	if m.CatalogStatus != "" && !CatalogStatusValues[m.CatalogStatus] {
		err := fmt.Errorf("plugin %q: CatalogStatus %q is invalid; allowed: %v", m.ID, m.CatalogStatus, allowedCatalogStatuses())
		logManifestValidation("manifest.identity_invalid", err, m.ID)
		return err
	}
	seenDep, err := validateManifestDependencyRefs(m)
	if err != nil {
		logManifestValidation("manifest.dependency_invalid", err, m.ID)
		return err
	}
	if err := validateDependsOnVersions(m, seenDep); err != nil {
		logManifestValidation("manifest.dependency_invalid", err, m.ID)
		return err
	}
	if err := validateManifestPermissions(m); err != nil {
		logManifestValidation("manifest.capability_invalid", err, m.ID)
		return err
	}
	if err := validateManifestEntities(m); err != nil {
		logManifestValidation("manifest.entity_invalid", err, m.ID)
		return err
	}
	if err := validateManifestPersonalData(m); err != nil {
		logManifestValidation("manifest.entity_invalid", err, m.ID)
		return err
	}
	if err := validateManifestEvents(m); err != nil {
		logManifestValidation("manifest.capability_invalid", err, m.ID)
		return err
	}
	if err := validateManifestExtends(m); err != nil {
		logManifestValidation("manifest.capability_invalid", err, m.ID)
		return err
	}
	if err := validateCapabilityList(m.ID, "Requires", m.Requires); err != nil {
		logManifestValidation("manifest.capability_invalid", err, m.ID)
		return err
	}
	if err := validateCapabilityList(m.ID, "Provides", m.Provides); err != nil {
		logManifestValidation("manifest.capability_invalid", err, m.ID)
		return err
	}
	if err := validateManifestFunctions(m); err != nil {
		logManifestValidation("manifest.capability_invalid", err, m.ID)
		return err
	}
	if err := validateManifestRoutes(m); err != nil {
		logManifestValidation("manifest.route_invalid", err, m.ID)
		return err
	}
	if err := validateManifestCommands(m); err != nil {
		logManifestValidation("manifest.capability_invalid", err, m.ID)
		return err
	}
	if err := validateConfigSchema(m); err != nil {
		logManifestValidation("manifest.capability_invalid", err, m.ID)
		return err
	}
	return nil
}
