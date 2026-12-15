package collaboration

import (
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func TestCollaborationManifestTaskTemplatesIncludePlatformCatalog(t *testing.T) {
	for _, entity := range collaborationManifest.Entities {
		if entity.Name != "tasktemplate" {
			continue
		}
		if entity.PolicyFlags&pluginkit.FlagGlobal == 0 {
			t.Fatal("tasktemplate must expose platform-seeded templates")
		}
		return
	}
	t.Fatal("tasktemplate entity missing from collaboration manifest")
}

// The Task Manager archives, restores and deletes tasks and orders them by
// their due time: the manifest must allow all four, on a column tasks has.
func TestCollaborationManifestTaskIsArchivableDeletableAndSortsByDueAt(t *testing.T) {
	for _, entity := range collaborationManifest.Entities {
		if entity.Name != "task" {
			continue
		}
		if entity.PolicyFlags&pluginkit.FlagArchivable == 0 {
			t.Error("task is not archivable: Archive and Restore answer 409")
		}
		if entity.PolicyFlags&pluginkit.FlagSoftDeletable == 0 {
			t.Error("task must stay deletable: an archive-only entity refuses Delete")
		}
		if !slices.Contains(entity.AllowedSortFields, "due_at") || slices.Contains(entity.AllowedSortFields, "due_date") {
			t.Errorf("task sort fields = %v, want due_at (tasks has no due_date column)", entity.AllowedSortFields)
		}
		return
	}
	t.Fatal("task entity missing from collaboration manifest")
}
