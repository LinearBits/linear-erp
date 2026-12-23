package attachments

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

var personalData = []pluginkit.PersonalTable{
	filesOf(pluginkit.PersonCustomer),
	filesOf(pluginkit.PersonEmployee),
}

// filesOf are the files kept with the person's records.
func filesOf(kind pluginkit.PersonKind) pluginkit.PersonalTable {
	return pluginkit.PersonalTable{
		Table: "record_attachments", Of: kind, Label: "Files kept with their records",
		OfRecords:     true,
		RecordHistory: []string{"file_name", "sha256", "removal_reason"},
		Clear:         []string{"file_name", "sha256", "upload_key"},
		StorageKeys:   []string{"storage_key"},
		Set: map[string]string{
			"storage_key":    "'erased/' || t.id",
			"removed_at":     "COALESCE(t.removed_at, now())",
			"purged_at":      "COALESCE(t.purged_at, now())",
			"removal_reason": "'Erased at the person''s request'",
		},
		Internal: []string{"sha256", "upload_key", "uploaded_by_id", "removed_by_id", "removal_reason", "purged_at"},
	}
}
