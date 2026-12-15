package export

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var exportManifest = pluginkit.New("export").
	Title("Data Export").
	Description("On-demand export of entity data to CSV or JSON.").
	MountAtRoot().
	EnabledByDefault().
	CatalogStatus("production").
	Requires(
		pluginkit.Capability(plugincaps.CapAuthorization),
	).
	EntityWithListPolicy("importhistory", "import_histories", pluginkit.FlagStandardIsolation, nil, []string{"import_date", "completed_at"}).
	WithEntityLifecycle([]string{"pending", "in_progress", "completed", "partial", "failed", "cancelled", "rolled_back"}, "pending", nil).
	Routes("/export").
	Build()

func (m *Module) Manifest() pluginkit.Manifest { return exportManifest }

var _ pluginkit.Plugin = (*Module)(nil)
