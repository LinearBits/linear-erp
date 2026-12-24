package collaboration

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// collaborationManifest owns tasks, task templates and record comments, moved
// out of the kernel's system module into the CRM & Service Operations suite.
var collaborationManifest = pluginkit.New("collaboration").
	Title("Collaboration").
	Description("Tasks, task templates and comments on any record, with mentions and pins.").
	MountAtRoot().
	EnabledByDefault().
	CatalogStatus("production").
	Requires(
		pluginkit.Capability(plugincaps.CapAuthorization),
	).
	// The member lookups follow these rights (service/functions.go).
	PermSet("task", "view", "create", "edit", "delete", "assign").
	PermSet("comment").
	// A task is todo, in progress, review, or completed. A help-desk ticket on
	// the same row is open, in progress, resolved, or closed. The assignee is
	// part of the task save. The Task Manager archives, restores and deletes
	// tasks, so a task is archivable and stays deletable (soft).
	EntityWithListPolicy("task", "tasks", pluginkit.FlagStandardIsolation|pluginkit.FlagSoftDeletable|pluginkit.FlagArchivable, []string{
		"linked_entity_type", "linked_entity_id", "parent_task_id", "assigned_to",
	}, []string{"due_at"}).
	// A template is active through is_active. default_status is the task it
	// creates. A save cannot set status.
	EntityWithListPolicy("tasktemplate", "task_templates", pluginkit.FlagStandardIsolation|pluginkit.FlagGlobal, []string{"is_active"}, nil).
	// A comment belongs to a record. The author can edit or delete it.
	// An editor can pin it. A save cannot rewrite someone else's wording.
	EntityWithListPolicy("comment", "comments", pluginkit.FlagStandardIsolation, []string{
		"entity_type", "entity_id",
	}, nil).
	// The company's members, for the @ list and the task assignee picker.
	Functions("listMentionableMembers", "listAssignableMembers").
	PersonalData(personalData...).
	CustomerRecords(customerRecords...).
	Build()

func (m *Module) Manifest() pluginkit.Manifest { return collaborationManifest }

var _ pluginkit.Plugin = (*Module)(nil)
