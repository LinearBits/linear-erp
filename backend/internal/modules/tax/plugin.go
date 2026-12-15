package tax

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var pluginManifest = pluginkit.New("tax").
	Title("Tax Engine").
	Description("Tax rates and zones that price tax on sales, purchases and the till").
	MountAtRoot().
	EnabledByDefault().
	CatalogStatus("production").
	Provides(
		pluginkit.Capability(plugincaps.CapTaxCalculation),
		pluginkit.Capability(plugincaps.CapTaxProvisioning),
	).
	Perm("tax_zone", "create", "read", "update", "delete", "list").
	Perm("taxrule", "create", "read", "update", "delete", "list").
	Perm("tax_entry", "read", "list").
	// A zone is active or inactive. The rate lives on its tax rules.
	Entity("TaxZone", "tax_zones").
	WithEntityLifecycle([]string{"active", "inactive"}, "active", []string{"name"}).
	EntityWithListPolicy("TaxRule", "tax_rules", pluginkit.FlagStandardIsolation|pluginkit.FlagGlobal|pluginkit.FlagArchivable|pluginkit.FlagDefaultActive, []string{"is_active"}, nil).
	// A posted tax amount is written when a document is taxed or voided.
	// The entity is read-only. Status is applied or voided, and a generic
	// write cannot set either.
	Entity("TaxEntry", "tax_entries").
	WithEntityReadOnly().
	Subscribes("company.provisioned").
	Build()

func (m *Module) Manifest() pluginkit.Manifest { return pluginManifest }

var _ pluginkit.Plugin = (*Module)(nil)
