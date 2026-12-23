package attachments

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// The kernel owns the files kept with records: any suite's record can have
// them, and a suite reads them only through CapAttachments.
var attachmentsManifest = pluginkit.New("attachments").
	Title("Attachments").
	Description("Private files kept with any business record, opened only by people who may open the record.").
	Core().
	Provides(
		pluginkit.Capability(plugincaps.CapAttachments),
	).
	Requires(
		pluginkit.Capability(plugincaps.CapAuthorization),
	).
	Functions("listAttachments", "removeAttachment").
	Routes("/attachments").
	PersonalData(personalData...).
	CustomerRecords(customerRecords...).
	Build()

func (m *Module) Manifest() pluginkit.Manifest { return attachmentsManifest }

var _ pluginkit.Plugin = (*Module)(nil)
