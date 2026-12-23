// Package entityplugin provides a data-driven factory for "entity-only" plugins:
// modules that own one or more business entities served entirely through the
// generic CRUD/entity layer and contribute no bespoke routes, functions, or
// business logic.
//
// Live registration is pluginkit.RegisterModule plus NewPromotedModule (CRUD +
// validation hooks + GET /status). BuildPromotedManifest / BuildManifest
// produce the matching plugin manifest.
package entityplugin

import (
	"strings"
	"unicode"

	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// EntitySpec declares one business entity owned by an entity-only plugin: the
// entity name (PascalCase, as used by the CRUD/metadata layer) and its backing
// table. Standard CRUD+list permissions on the snake_case resource derived from
// Name are generated automatically.
//
// PolicyFlags controls the lifecycle and isolation flags registered for the
// entity. When zero (the default), the factory applies the standard stub default:
// FlagStandardIsolation | FlagArchivable | FlagVoidable — matching the columns
// that every migration-162 bulk table defines (archived/archived_at, voided/voided_at).
// Set it explicitly to override for entities that have a different lifecycle
// model (e.g. soft-deletable via deleted_at instead of archivable/voidable).
//
// AllowedStatuses / DefaultStatus / RequiredFields / Transitions are optional
// Spec-driven lifecycle metadata. When set, they flow into the plugin manifest,
// entity registry, and GET /entities/{name}/schema so FE loaders and shared
// validators (NormalizeStatusFromSpec) can share one source of truth.
type EntitySpec struct {
	Name                string
	Schema              string
	Table               string
	ReadOnly            bool
	PolicyFlags         uint32
	AllowedFilterFields []string
	AllowedSortFields   []string
	// NoLifecycleColumns opts out of default archivable/voidable flags when the
	// backing table lacks archived/voided lifecycle columns.
	NoLifecycleColumns bool
	// AllowedStatuses lists valid status values for Spec-driven validation/UI.
	AllowedStatuses []string
	// DefaultStatus is applied on create when status is omitted.
	DefaultStatus string
	// RequiredFields lists field keys required on create (and when present on update).
	RequiredFields []string
	// Transitions optionally documents allowed status changes for workbench/UI.
	Transitions []pluginkit.StatusTransition
	// RestrictedFields are server-set columns stripped from generic creates and
	// updates (lifecycle functions still write them).
	RestrictedFields []string
}

// Spec is the declarative description of an entity-only pluginkit.
type Spec struct {
	ID               string
	Title            string
	Description      string
	EnabledByDefault bool
	Entities         []EntitySpec
	Permissions      []PermissionSpec
	// CatalogStatus overrides the default "scaffold" label on entity-only plugins.
	// Use "promoted" when the module adds validation hooks.
	// Use "planned" for partial modules with placeholder domain services.
	// Use "production" for modules that ship as ready-to-enable catalogue entries.
	CatalogStatus string
	// Core marks the plugin as a platform core plugin (cannot be disabled per
	// tenant) and implies EnabledByDefault.
	Core bool
	// MountAtRoot mounts plugin routes at /api/v1/* while keeping the plugin non-core.
	MountAtRoot bool
	// Routes lists HTTP route prefixes contributed by this plugin (beyond the
	// generic entity layer).
	Routes []string
	// PublicRoutes lists the unauthenticated route prefixes it mounts below
	// /api/v1/public (PromotedOptions.PublicRoutes).
	PublicRoutes []string
	// Provides lists capabilities this plugin registers for others to consume.
	Provides []pluginkit.Capability
	// Requires lists capabilities this plugin resolves from the registry.
	Requires []pluginkit.Capability
	// Uses lists optional capabilities consumed only when their provider is available.
	Uses []pluginkit.Capability
	// Subscribes lists the domain events the plugin's subscribers handle
	// (PromotedOptions.Subscribers subscribes them).
	Subscribes []string
	// Functions lists platform function names this plugin registers beyond the
	// generic CRUD layer (e.g. a module that adds a handful of RegisterTyped
	// functions via a thin wrapper). Declaring them keeps the manifest honest so
	// the per-function enablement gate (which resolves the owning plugin via the
	// host's FunctionOwner index) actually fires for a non-core pluginkit. Pure
	// entity-only plugins leave this empty.
	Functions []string
}

type PermissionSpec struct {
	Resource string
	Actions  []string
}

// CRUDActions are the standard actions declared on every entity resource, in
// the canonical RBAC vocabulary (authcore/rbac_catalog.generated.go). Exported so
// callers that build a manifest by hand (e.g. platformadmin) reuse the same set.
var CRUDActions = []string{"view", "create", "edit", "delete"}

// BuildManifest returns the plugin manifest for an entity-only spec (used by promoted modules).
func BuildManifest(spec Spec) pluginkit.Manifest {
	return buildManifest(spec)
}

// BuildPromotedManifest returns a manifest for promoted-entity modules (CRUD + validation hooks).
func BuildPromotedManifest(spec Spec) pluginkit.Manifest {
	s := spec
	if s.CatalogStatus == "" {
		s.CatalogStatus = "promoted"
	}
	return buildManifest(s)
}

// defaultStubFlags is the base policy applied to bulk-stub entities when the
// caller does not provide explicit PolicyFlags. Lifecycle flags are added unless
// EntitySpec.NoLifecycleColumns is set.
const defaultStubFlags = pluginkit.FlagStandardIsolation

const defaultStubLifecycleFlags = pluginkit.FlagArchivable | pluginkit.FlagVoidable

func buildManifest(spec Spec) pluginkit.Manifest {
	b := pluginkit.New(spec.ID).Title(spec.Title)
	if spec.Description != "" {
		b.Description(spec.Description)
	}
	if spec.Core {
		b.Core()
	} else {
		if spec.MountAtRoot {
			b.MountAtRoot()
		}
		if spec.EnabledByDefault {
			b.EnabledByDefault()
		}
	}
	for _, e := range spec.Entities {
		flags := e.PolicyFlags
		if flags == 0 {
			flags = defaultStubFlags
			if !e.NoLifecycleColumns {
				flags |= defaultStubLifecycleFlags
			}
		}
		if len(e.RestrictedFields) > 0 {
			b.EntityWithRestrictedFieldsAndListPolicy(e.Name, e.Table, flags, e.RestrictedFields, e.AllowedFilterFields, e.AllowedSortFields)
		} else if len(e.AllowedFilterFields) > 0 || len(e.AllowedSortFields) > 0 {
			b.EntityWithListPolicy(e.Name, e.Table, flags, e.AllowedFilterFields, e.AllowedSortFields)
		} else {
			b.EntityWithPolicy(e.Name, e.Table, flags)
		}
		if len(e.AllowedStatuses) > 0 || e.DefaultStatus != "" || len(e.RequiredFields) > 0 || len(e.Transitions) > 0 {
			b.WithEntityLifecycle(e.AllowedStatuses, e.DefaultStatus, e.RequiredFields, e.Transitions...)
		}
		if e.ReadOnly {
			b.WithEntityReadOnly()
			b.Perm(ResourceName(e.Name), "view")
		} else {
			b.Perm(ResourceName(e.Name), CRUDActions...)
		}
		if e.Schema != "" {
			b.WithEntitySchema(e.Schema)
		}
	}
	for _, p := range spec.Permissions {
		b.Perm(p.Resource, p.Actions...)
	}
	if len(spec.Provides) > 0 {
		b.Provides(spec.Provides...)
	}
	if len(spec.Requires) > 0 {
		b.Requires(spec.Requires...)
	}
	if len(spec.Uses) > 0 {
		b.Uses(spec.Uses...)
	}
	if len(spec.Routes) > 0 {
		b.Routes(spec.Routes...)
	}
	if len(spec.PublicRoutes) > 0 {
		b.PublicRoutes(spec.PublicRoutes...)
	}
	if len(spec.Functions) > 0 {
		b.Functions(spec.Functions...)
	}
	if len(spec.Subscribes) > 0 {
		b.Subscribes(spec.Subscribes...)
	}
	status := spec.CatalogStatus
	if status == "" {
		status = "scaffold"
	}
	b.CatalogStatus(status)
	return b.Build()
}

// ResourceName converts a PascalCase entity name to the snake_case RBAC resource
// the generated stubs used (e.g. "TipPool" -> "tip_pool", "B2bContract" ->
// "b2b_contract", "ApiSchema" -> "api_schema"). Exported so hand-built manifests
// (e.g. platformadmin) derive the same resource names without re-implementing it.
func ResourceName(entity string) string {
	runes := []rune(entity)
	var b strings.Builder
	for i, r := range runes {
		if unicode.IsUpper(r) && i > 0 {
			prev := runes[i-1]
			// Word boundary: lower/digit -> Upper (e.g. "TipPool"), OR the end of
			// an acronym, i.e. Upper -> Upper followed by a lower (e.g. the "K" in
			// "APIKey" so it becomes "api_key", not "apikey").
			nextLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
			if unicode.IsLower(prev) || unicode.IsDigit(prev) || (unicode.IsUpper(prev) && nextLower) {
				b.WriteByte('_')
			}
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}
