package pluginkit

import "github.com/LinearBits/linear-erp/internal/platform/extensions"

// ManifestBuilder is a fluent builder for [Manifest]. Use [New] to create one.
// Build panics if the assembled manifest fails Validate — plugin declarations
// are programmer-time invariants, not runtime errors.
type ManifestBuilder struct {
	m Manifest
}

// New starts a new ManifestBuilder with the given plugin ID.
func New(id string) *ManifestBuilder {
	return &ManifestBuilder{m: Manifest{ID: id, Version: "1.0.0"}}
}

// Title sets the human-facing catalogue title.
func (b *ManifestBuilder) Title(t string) *ManifestBuilder {
	b.m.Title = t
	return b
}

// Description sets the optional catalogue description.
func (b *ManifestBuilder) Description(d string) *ManifestBuilder {
	b.m.Description = d
	return b
}

// Core marks the plugin as a platform core plugin (cannot be disabled per tenant)
// and implies EnabledByDefault.
func (b *ManifestBuilder) Core() *ManifestBuilder {
	b.m.Core = true
	b.m.EnabledByDefault = true
	return b
}

// MountAtRoot mounts the plugin's REST routes at the API root (/api/v1/*) while
// keeping the plugin non-core so it can be toggled per tenant and compiled
// selectively in domain suites.
func (b *ManifestBuilder) MountAtRoot() *ManifestBuilder {
	b.m.MountAtRoot = true
	return b
}

// EnabledByDefault marks the plugin as active for tenants without an explicit
// tenant_modules row.
func (b *ManifestBuilder) EnabledByDefault() *ManifestBuilder {
	b.m.EnabledByDefault = true
	return b
}

// DependsOn declares plugin IDs that must wire before this one.
func (b *ManifestBuilder) DependsOn(ids ...string) *ManifestBuilder {
	b.m.DependsOn = append(b.m.DependsOn, ids...)
	return b
}

// Provides declares capabilities this plugin registers for others to consume.
func (b *ManifestBuilder) Provides(caps ...Capability) *ManifestBuilder {
	b.m.Provides = append(b.m.Provides, caps...)
	return b
}

// Requires declares capabilities this plugin cannot work without.
func (b *ManifestBuilder) Requires(caps ...Capability) *ManifestBuilder {
	b.m.Requires = append(b.m.Requires, caps...)
	return b
}

// Uses declares capabilities this plugin consumes only while their provider is
// enabled for the tenant.
func (b *ManifestBuilder) Uses(caps ...Capability) *ManifestBuilder {
	b.m.Uses = append(b.m.Uses, caps...)
	return b
}

// Perm adds a single Permission with the given resource and explicit action list.
func (b *ManifestBuilder) Perm(resource string, actions ...string) *ManifestBuilder {
	b.m.Permissions = append(b.m.Permissions, Permission{Resource: resource, Actions: actions})
	return b
}

// PermSet is a convenience method that adds a Permission with the standard
// CRUD action set (view, create, edit, delete). Pass explicit actions to
// override, e.g. PermSet("sale", "view", "create", "edit", "void").
func (b *ManifestBuilder) PermSet(resource string, actions ...string) *ManifestBuilder {
	if len(actions) == 0 {
		actions = []string{"view", "create", "edit", "delete"}
	}
	return b.Perm(resource, actions...)
}

// Entity adds a single entity declaration (name + backing table) with standard isolation.
func (b *ManifestBuilder) Entity(name, table string) *ManifestBuilder {
	b.m.Entities = append(b.m.Entities, Entity{Name: name, Table: table, PolicyFlags: FlagStandardIsolation})
	return b
}

// EntityWithPolicy adds an entity declaration with specific policy flags.
func (b *ManifestBuilder) EntityWithPolicy(name, table string, flags uint32) *ManifestBuilder {
	b.m.Entities = append(b.m.Entities, Entity{Name: name, Table: table, PolicyFlags: flags})
	return b
}

// EntityWithRestrictedFields adds an entity declaration with specific policy flags and restricted fields.
func (b *ManifestBuilder) EntityWithRestrictedFields(name, table string, flags uint32, restricted []string) *ManifestBuilder {
	b.m.Entities = append(b.m.Entities, Entity{Name: name, Table: table, PolicyFlags: flags, RestrictedFields: restricted})
	return b
}

// EntityWithRestrictedFieldsAndListPolicy combines restricted write fields with list-query allowlists.
func (b *ManifestBuilder) EntityWithRestrictedFieldsAndListPolicy(name, table string, flags uint32, restricted, filterExtra, sortExtra []string) *ManifestBuilder {
	b.m.Entities = append(b.m.Entities, Entity{
		Name:                name,
		Table:               table,
		PolicyFlags:         flags,
		RestrictedFields:    restricted,
		AllowedFilterFields: filterExtra,
		AllowedSortFields:   sortExtra,
	})
	return b
}

// EntityWithListPolicy adds an entity with policy flags and optional list-query
// allowlists (merged onto platform defaults at bootstrap).
func (b *ManifestBuilder) EntityWithListPolicy(name, table string, flags uint32, filterExtra, sortExtra []string) *ManifestBuilder {
	b.m.Entities = append(b.m.Entities, Entity{
		Name:                name,
		Table:               table,
		PolicyFlags:         flags,
		AllowedFilterFields: filterExtra,
		AllowedSortFields:   sortExtra,
	})
	return b
}

// WithEntityLifecycle annotates the most recently added entity with optional
// status/required-field metadata consumed by the entity registry and /schema.
func (b *ManifestBuilder) WithEntityLifecycle(
	allowedStatuses []string,
	defaultStatus string,
	requiredFields []string,
	transitions ...StatusTransition,
) *ManifestBuilder {
	n := len(b.m.Entities)
	if n == 0 {
		return b
	}
	e := &b.m.Entities[n-1]
	e.AllowedStatuses = append([]string(nil), allowedStatuses...)
	e.DefaultStatus = defaultStatus
	e.RequiredFields = append([]string(nil), requiredFields...)
	if len(transitions) > 0 {
		e.Transitions = append([]StatusTransition(nil), transitions...)
	}
	return b
}

// WithEntityReadOnly marks the most recently added entity as queryable through
// generic CRUD while reserving writes for its domain service. The resource's
// declared permissions are unchanged: the domain functions check them.
func (b *ManifestBuilder) WithEntityReadOnly() *ManifestBuilder {
	if n := len(b.m.Entities); n > 0 {
		b.m.Entities[n-1].ReadOnly = true
	}
	return b
}

// WithEntitySchema attaches an optional PostgreSQL schema name to the last
// declared entity (empty defaults to public).
func (b *ManifestBuilder) WithEntitySchema(schema string) *ManifestBuilder {
	if n := len(b.m.Entities); n > 0 {
		b.m.Entities[n-1].Schema = schema
	}
	return b
}

// Routes appends route prefixes contributed by this
func (b *ManifestBuilder) Routes(paths ...string) *ManifestBuilder {
	b.m.Routes = append(b.m.Routes, paths...)
	return b
}

// PublicRoutes appends unauthenticated route prefixes contributed by this
func (b *ManifestBuilder) PublicRoutes(paths ...string) *ManifestBuilder {
	b.m.PublicRoutes = append(b.m.PublicRoutes, paths...)
	return b
}

// Functions appends function names contributed by this
func (b *ManifestBuilder) Functions(names ...string) *ManifestBuilder {
	b.m.Functions = append(b.m.Functions, names...)
	return b
}

// Publishes declares domain events this plugin emits.
func (b *ManifestBuilder) Publishes(events ...string) *ManifestBuilder {
	b.m.Events.Publishes = append(b.m.Events.Publishes, events...)
	return b
}

// Subscribes declares domain events this plugin handles.
func (b *ManifestBuilder) Subscribes(events ...string) *ManifestBuilder {
	b.m.Events.Subscribes = append(b.m.Events.Subscribes, events...)
	return b
}

// Extends declares that this plugin acts when another plugin's entity is
// written, at each given point. See [extensions].
func (b *ManifestBuilder) Extends(entity string, points ...extensions.Point) *ManifestBuilder {
	for _, point := range points {
		b.m.Extends = append(b.m.Extends, extensions.Declaration{Entity: entity, Point: point})
	}
	return b
}

// CatalogStatus sets the dev-review readiness label exposed in the plugin catalogue.
func (b *ManifestBuilder) CatalogStatus(status string) *ManifestBuilder {
	b.m.CatalogStatus = status
	return b
}

// Build validates and returns the assembled [Manifest].
// Validation errors are stored in Manifest.ValidationError to allow
// the registry to gracefully degrade instead of panicking at init.
func (b *ManifestBuilder) Build() Manifest {
	if b.m.CatalogStatus == "" && b.m.Core {
		b.m.CatalogStatus = "production"
	}
	if err := b.m.Validate(); err != nil {
		b.m.ValidationError = err
	}
	return b.m
}
