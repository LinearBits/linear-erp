package entitypolicy

// shellEntityDefaults registers platform/shell entities whose tables omit
// tenant_id and/or company_id. Manifest wiring merges onto these at boot;
// init registrations prevent GetBehavior's unknown-entity fallback from
// injecting company_id into companies list queries and similar paths.
func init() {
	tenantOnly := []struct {
		name string
		b    Behavior
	}{
		{"user", Behavior{TenantScoped: true, Global: true, DefaultActive: true}},
		{"userrole", Behavior{TenantScoped: true, Global: true}},
		{"company", Behavior{TenantScoped: true, Archivable: true, DefaultActive: true}},
		{"tenantmodule", Behavior{TenantScoped: true}},
		{"serverlessfunction", Behavior{TenantScoped: true, DefaultActive: true}},
	}
	for _, e := range tenantOnly {
		RegisterInitDefault(e.name, e.b)
	}

	// Tables without tenant_id / company_id scope columns.
	RegisterInitDefault("tenant", Behavior{
		Archivable:    true,
		DefaultActive: true,
	})
	RegisterInitDefault("usersession", Behavior{
		DefaultActive: true,
	})
	RegisterInitDefault("module", Behavior{
		Global: true,
	})
	// The platform's templates are one set of rows for every tenant, in tables
	// with no tenant column and no row-level security: only a platform operator
	// reaches them through the generic entity API. Tenants read them through the
	// workflow module's own catalog.
	RegisterInitDefault("platformlogictemplate", Behavior{
		Global:        true,
		SoftDeletable: true,
		PlatformOnly:  true,
	})
	RegisterInitDefault("platformworkflowtemplate", Behavior{
		Global:        true,
		SoftDeletable: true,
		PlatformOnly:  true,
	})
	// A workflow and its runs are served by the workflow module, which hides a
	// private workflow from users it is not shared with, masks the secrets in a
	// run's parameters and validates a graph before storing it. The generic
	// entity API does none of that, so tenants do not reach these two through it.
	for _, name := range []string{"workflow", "workflowexecution"} {
		RegisterInitDefault(name, Behavior{TenantScoped: true, CompanyScoped: true, SoftDeletable: true, PlatformOnly: true})
	}
	// A tenant's logic template is what every company that has not published
	// its own rule evaluates in production (workflow templates resolver). The
	// workflow module only ever fills it from a platform template; a generic
	// write would put an unvalidated rule live with no revision and no approval.
	RegisterInitDefault("tenantlogictemplate", Behavior{TenantScoped: true, SoftDeletable: true, PlatformOnly: true})
}
