package expressions

// FunctionDescriptor documents a workflow expression helper for the canvas catalog.
type FunctionDescriptor struct {
	Name        string `json:"name"`
	Category    string `json:"category"`
	Signature   string `json:"signature"`
	Description string `json:"description"`
	Example     string `json:"example,omitempty"`
}

// ContextVariable describes a top-level expression binding (json, workflow, …).
type ContextVariable struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Example     string `json:"example,omitempty"`
}

// FunctionCatalog returns the helpers exposed to the expression editor.
func FunctionCatalog() []FunctionDescriptor {
	return []FunctionDescriptor{
		{
			Name:        "?",
			Category:    "logic",
			Signature:   "record.?field",
			Description: "Optional field: empty when the record has no such field, without the warning a plain read of a missing field leaves on the step. Add .orValue(x) for a default.",
			Example:     `entity.?phone.orValue("n/a")`,
		},
		{
			Name:        "has",
			Category:    "logic",
			Signature:   "has(record.field)",
			Description: "True when the field exists on the record.",
			Example:     `has(entity.phone) ? entity.phone : "n/a"`,
		},
		{
			Name:        "dateAdd",
			Category:    "date",
			Signature:   "dateAdd(iso, amount, unit)",
			Description: "Add days, hours, minutes, or seconds to an ISO timestamp.",
			Example:     `dateAdd(now, 7, "days")`,
		},
		{
			Name:        "dateDiff",
			Category:    "date",
			Signature:   "dateDiff(isoA, isoB, unit)",
			Description: "Difference between two ISO timestamps in the requested unit.",
			Example:     `dateDiff(now, json.dueAt, "days")`,
		},
		{
			Name:        "formatDate",
			Category:    "date",
			Signature:   "formatDate(iso, layout[, zone])",
			Description: "Format an ISO timestamp with a Go time layout (2006-01-02, 15:04, …), in UTC or in the IANA zone given as the third argument.",
			Example:     `formatDate(now, "2006-01-02", "Africa/Cairo")`,
		},
		{
			Name:        "toDateTime",
			Category:    "date",
			Signature:   "toDateTime(value)",
			Description: "Coerce a Unix seconds value or ISO string to RFC3339 UTC.",
			Example:     `toDateTime(json.createdAt)`,
		},
	}
}

// ContextVariables lists runtime bindings available in workflow expressions.
func ContextVariables() []ContextVariable {
	return []ContextVariable{
		{Name: "entity", Description: "The record the run is about: what the event that started it told of it, or the record somebody started the run for. entity.id falls back to the entity id and is empty when the run has no record; an expression that reads any other field the record lacks is blank and leaves a warning on the step, unless the field is read with ?.", Example: "entity.status"},
		{Name: "user", Description: "The person who caused the event (id, email, name).", Example: "user.id"},
		{Name: "tenant", Description: "The tenant the run belongs to (id, name).", Example: "tenant.id"},
		{Name: "timestamp", Description: "When the trigger fired (RFC3339 string).", Example: "timestamp"},
		{Name: "date", Description: "Calendar date of the trigger time in the company's timezone (YYYY-MM-DD).", Example: "date"},
		{Name: "time", Description: "Clock time of the trigger time in the company's timezone (HH:MM:SS).", Example: "time"},
		{Name: "json", Description: "Outputs of the upstream steps, flattened; on a name clash the nearest upstream step wins.", Example: "json.amount"},
		{Name: "node", Description: "Outputs of one upstream step, by step id.", Example: `node["n1"].outputs.qty`},
		{Name: "item", Description: "Current item in item-array execution.", Example: "item.sku"},
		{Name: "itemIndex", Description: "Zero-based index of the current item.", Example: "itemIndex == 0"},
		{Name: "env", Description: "Parameters the run was started with.", Example: "env.region"},
		{Name: "now", Description: "Current UTC timestamp (RFC3339 string).", Example: "now"},
		{Name: "workflow", Description: "The running workflow (id, name, active).", Example: "workflow.name"},
		{Name: "execution", Description: "The current run (id, mode).", Example: "execution.id"},
	}
}
