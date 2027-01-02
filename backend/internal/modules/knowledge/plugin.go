package knowledge

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// knowledgeManifest owns the knowledge base (documents, their versions and
// reading-list bookmarks), moved out of the kernel's system module into the
// CRM & Service Operations suite. Module code knowledge_management.
var knowledgeManifest = pluginkit.New("knowledge").
	Title("Knowledge Base").
	Description("Knowledge base articles with review, version history and reading-list bookmarks.").
	MountAtRoot().
	EnabledByDefault().
	CatalogStatus("production").
	Requires(
		pluginkit.Capability(plugincaps.CapAuthorization),
	).
	// A save keeps the title, the content, and whether it is public. A document
	// starts as a draft. Review publishes it. A save cannot publish or approve it.
	EntityWithListPolicy("document", "documents", pluginkit.FlagStandardIsolation|pluginkit.FlagSoftDeletable, []string{
		"entity_type", "entity_id", "employee_id", "is_public", "approval_status",
	}, nil).
	// A bookmark names a document that exists and the list it belongs to.
	EntityWithListPolicy("kbbookmark", "kb_bookmarks", pluginkit.FlagStandardIsolation, []string{
		"document_id", "list_id",
	}, nil).
	WithEntityLifecycle(nil, "", []string{"document_id", "list_id"}).
	Perm("kbbookmark", "create", "read", "update", "delete", "list").
	// A document save appends a version. A later save cannot rewrite or delete it.
	EntityWithListPolicy("documentversion", "document_versions", pluginkit.FlagStandardIsolation, []string{"document_id"}, nil).
	// Editing an article also takes its edit lock (documentLocking).
	Perm("document", "edit").
	PersonalData(personalData...).
	CustomerRecords(customerRecords...).
	Build()

func (m *Module) Manifest() pluginkit.Manifest { return knowledgeManifest }

var _ pluginkit.Plugin = (*Module)(nil)
