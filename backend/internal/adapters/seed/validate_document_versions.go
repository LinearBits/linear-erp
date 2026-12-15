package seed

import (
	"errors"
	"fmt"
	"os"
)

func validateDocumentVersionScope(seedDataDir, profile string) error {
	versions, err := LoadMergedJSON(seedDataDir, profile, "ops/document_versions.json")
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("document_versions.json: %w", err)
	}
	documents, err := LoadMergedJSON(seedDataDir, profile, "ops/documents.json")
	if err != nil {
		return fmt.Errorf("documents.json: %w", err)
	}
	byID := make(map[string]map[string]any, len(documents))
	for _, document := range documents {
		byID[strVal(document["id"])] = document
	}
	for _, version := range versions {
		id := strVal(version["id"])
		documentID := strVal(version["document_id"])
		parent, found := byID[documentID]
		if !found {
			return fmt.Errorf("document_versions.json: version %q references missing document %q", id, documentID)
		}
		if strVal(version["tenant_id"]) != strVal(parent["tenant_id"]) ||
			strVal(version["company_id"]) != strVal(parent["company_id"]) {
			return fmt.Errorf("document_versions.json: version %q scope differs from document %q", id, documentID)
		}
	}
	return nil
}
