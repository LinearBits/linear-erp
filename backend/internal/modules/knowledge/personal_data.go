package knowledge

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// personalData is what documents keep about the people who wrote and reviewed them.
var personalData = []pluginkit.PersonalTable{
	{
		Table: "documents", Of: pluginkit.PersonEmployee, Label: "Documents",
		OnlyNamed: true,
		Where:     "t.author_id::text = ANY ($3)",
		Names:     []string{"author_name"},
	},
	{
		Table: "documents", Of: pluginkit.PersonEmployee, Label: "Documents the employee reviewed",
		OnlyNamed: true,
		Where:     "t.reviewed_by = ANY ($3)",
		Names:     []string{"reviewed_by_name"},
	},
	{
		Table: "document_versions", Of: pluginkit.PersonEmployee, Label: "Versions of documents",
		OnlyNamed: true,
		Where:     "t.created_by_id = ANY ($3)",
		Names:     []string{"created_by_name"},
	},
}
