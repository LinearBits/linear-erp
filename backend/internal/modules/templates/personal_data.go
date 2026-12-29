package templates

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// personalData declares the author display name stored on saved record templates.
var personalData = []pluginkit.PersonalTable{
	{
		Table:     "saved_templates",
		Of:        pluginkit.PersonEmployee,
		Label:     "Saved record templates",
		OnlyNamed: true,
		Where:     "t.created_by_id = ANY ($3)",
		Names:     []string{"created_by_name"},
	},
}
