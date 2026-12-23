package export

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// An import keeps what it wrote or replaced in a record until the time to undo
// it is over. Once the person is erased there is nothing left to take back.
func importedValues(of pluginkit.PersonKind) pluginkit.PersonalTable {
	return pluginkit.PersonalTable{
		Table: "import_rows", Of: of, Label: "Values from an imported file",
		Where: "t.record_id = $2",
		Clear: []string{"before", "after"},
		Set:   map[string]string{"data": "'{}'::jsonb", "status": "'skipped'", "message": "'This person was erased.'"},
	}
}

var personalData = []pluginkit.PersonalTable{
	importedValues(pluginkit.PersonCustomer),
	importedValues(pluginkit.PersonEmployee),
}
