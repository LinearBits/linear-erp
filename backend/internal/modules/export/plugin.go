package export

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var exportManifest = pluginkit.New("export").
	Title("Data Import and Export").
	Description("Export of entity data to CSV or JSON, and imports from a file that the server runs and can undo.").
	MountAtRoot().
	EnabledByDefault().
	CatalogStatus("production").
	Requires(
		pluginkit.Capability(plugincaps.CapAuthorization),
	).
	EntityWithListPolicy("importhistory", "import_histories", pluginkit.FlagStandardIsolation, nil, []string{"import_date", "completed_at"}).
	WithEntityLifecycle([]string{"draft", "pending", "in_progress", "completed", "partial", "failed", "cancelled", "rolling_back", "rolled_back"}, "pending", nil).
	Functions("addImportRows", "cancelImport", "checkImport", "createImport", "getImport", "startImport", "undoImport").
	PersonalData(personalData...).
	Routes("/export").
	Build()

func (m *Module) Manifest() pluginkit.Manifest { return exportManifest }

var _ pluginkit.Plugin = (*Module)(nil)
