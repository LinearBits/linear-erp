package bundle

const (
	// LogicSourceTenant marks a tenant override bundle.
	LogicSourceTenant = "tenant_override"
	// LogicSourcePlatform marks inherited platform defaults.
	LogicSourcePlatform = "platform_default"

	// BundleExportVersion is the current logic bundle export JSON schema version.
	BundleExportVersion = 1

	TemplateSourcePlatform = "platform"
	TemplateSourceVariant  = "variant"
	TemplateSourceTenant   = "tenant"
)
