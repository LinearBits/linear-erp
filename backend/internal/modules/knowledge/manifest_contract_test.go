package knowledge

import (
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func TestKnowledgeManifestDeclaresKbBookmark(t *testing.T) {
	for _, entity := range knowledgeManifest.Entities {
		if entity.Name != "kbbookmark" {
			continue
		}
		if entity.Table != "kb_bookmarks" {
			t.Fatalf("KbBookmark table = %q, want kb_bookmarks", entity.Table)
		}
		if entity.PolicyFlags != pluginkit.FlagStandardIsolation {
			t.Fatalf("KbBookmark policy flags = %d, want standard isolation", entity.PolicyFlags)
		}
		for _, field := range []string{"document_id", "list_id"} {
			if !slices.Contains(entity.AllowedFilterFields, field) {
				t.Errorf("KbBookmark missing allowed filter %q", field)
			}
			if !slices.Contains(entity.RequiredFields, field) {
				t.Errorf("KbBookmark missing required field %q", field)
			}
		}
		return
	}
	t.Fatal("knowledge manifest does not declare KbBookmark")
}

func TestKnowledgeManifestDeclaresKbBookmarkPermissions(t *testing.T) {
	for _, permission := range knowledgeManifest.Permissions {
		if permission.Resource != "kbbookmark" {
			continue
		}
		for _, action := range []string{"create", "read", "update", "delete", "list"} {
			if !slices.Contains(permission.Actions, action) {
				t.Errorf("KbBookmark permission missing action %q", action)
			}
		}
		return
	}
	t.Fatal("knowledge manifest does not declare KbBookmark permissions")
}

func TestKnowledgeManifestDocumentVersionStaysAppendable(t *testing.T) {
	for _, entity := range knowledgeManifest.Entities {
		if entity.Name != "documentversion" {
			continue
		}
		if entity.ReadOnly {
			t.Fatal("documentversion create must stay open so a document save can append a version")
		}
		return
	}
	t.Fatal("documentversion entity missing from knowledge manifest")
}

func TestKnowledgeManifestDocumentIsSoftDeletable(t *testing.T) {
	for _, entity := range knowledgeManifest.Entities {
		if entity.Name != "document" {
			continue
		}
		if entity.PolicyFlags&pluginkit.FlagSoftDeletable == 0 {
			t.Fatalf("Document policy flags = %d, must include FlagSoftDeletable", entity.PolicyFlags)
		}
		return
	}
	t.Fatal("document entity missing from knowledge manifest")
}
