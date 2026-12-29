package templates

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var templatesManifest = pluginkit.New("templates").
	Title("Document Templates").
	Description("Configurable document templates for invoices, receipts, purchase orders and other printable outputs.").
	MountAtRoot().
	EnabledByDefault().
	CatalogStatus("production").
	Requires(
		pluginkit.Capability(plugincaps.CapAuthorization),
	).
	PermSet("template").
	EntityWithListPolicy("template", "templates", pluginkit.FlagStandardIsolation, []string{"category"}, []string{"updated_at"}).
	EntityWithPolicy("templatepartial", "template_partials", pluginkit.FlagStandardIsolation).
	WithEntityReadOnly().
	PersonalData(personalData...).
	Routes("/templates").
	Build()

func (m *Module) Manifest() pluginkit.Manifest { return templatesManifest }

var _ pluginkit.Plugin = (*Module)(nil)
