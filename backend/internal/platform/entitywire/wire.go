package entitywire

import (
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// ManifestEntities registers table mappings, behavior, and support state for
// every entity declared in the supplied plugin manifests.
func ManifestEntities(manifests []pluginkit.Manifest) {
	ManifestEntitiesInto(manifests, entityregistry.DefaultRegistry())
}

// ManifestEntitiesInto registers manifest-owned entities into the supplied
// entity registry while preserving the existing entity-policy wiring.
func ManifestEntitiesInto(manifests []pluginkit.Manifest, registry *entityregistry.Registry) {
	if registry == nil {
		registry = entityregistry.DefaultRegistry()
	}
	wireGlobally := registry == entityregistry.DefaultRegistry()
	for _, m := range manifests {
		for _, e := range m.Entities {
			transitions := make([]entityregistry.StatusTransition, 0, len(e.Transitions))
			for _, tr := range e.Transitions {
				transitions = append(transitions, entityregistry.StatusTransition{From: tr.From, To: tr.To})
			}
			registry.Register(entityregistry.EntityDefinition{
				Name:            e.Name,
				CanonicalName:   e.Name,
				Schema:          e.Schema,
				TableName:       e.Table,
				ReadOnly:        e.ReadOnly,
				AllowedStatuses: e.AllowedStatuses,
				DefaultStatus:   e.DefaultStatus,
				RequiredFields:  e.RequiredFields,
				Transitions:     transitions,
			})

			if !wireGlobally {
				continue
			}

			behavior := entitypolicy.Behavior{
				TenantScoped:     e.PolicyFlags&pluginkit.FlagTenantScoped != 0,
				CompanyScoped:    e.PolicyFlags&pluginkit.FlagCompanyScoped != 0,
				Global:           e.PolicyFlags&pluginkit.FlagGlobal != 0,
				Archivable:       e.PolicyFlags&pluginkit.FlagArchivable != 0,
				SoftDeletable:    e.PolicyFlags&pluginkit.FlagSoftDeletable != 0,
				Voidable:         e.PolicyFlags&pluginkit.FlagVoidable != 0,
				DefaultActive:    e.PolicyFlags&pluginkit.FlagDefaultActive != 0,
				RestrictedFields: e.RestrictedFields,
			}
			if len(e.AllowedFilterFields) > 0 {
				behavior.AllowedFilterFields = entitypolicy.MergeDefaultFilterFields(e.AllowedFilterFields...)
			}
			if len(e.AllowedSortFields) > 0 {
				behavior.AllowedSortFields = entitypolicy.MergeDefaultSortFields(e.AllowedSortFields...)
			}
			entitypolicy.Register(e.Name, behavior)
			entitypolicy.RegisterEntitySupport(e.Name, entitypolicy.SupportImplemented)
		}
	}
}
