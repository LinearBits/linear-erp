package main

// getToolsList returns the MCP schema definitions for our exposed tools.
func getToolsList() []map[string]any {
	readOnly := map[string]any{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false}
	queryHints := readOnly
	if writesAllowed() {
		queryHints = map[string]any{"readOnlyHint": false, "destructiveHint": true, "idempotentHint": false, "openWorldHint": false}
	}
	return []map[string]any{
		{
			"name":        "list_tables",
			"description": "List all user tables on the PostgreSQL search path.",
			"annotations": readOnly,
			"inputSchema": map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			"name":        "describe_table",
			"description": "Get schema details (columns, data types, nullability, default values) for a specific table.",
			"annotations": readOnly,
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"table_name": map[string]any{
						"type":        "string",
						"description": "The exact name of the table to describe.",
					},
				},
				"required": []string{"table_name"},
			},
		},
		{
			"name":        "execute_query",
			"description": "Execute a read-only SQL query against the Postgres database (SELECT/EXPLAIN/SHOW/WITH/VALUES/TABLE). Write operations require MCP_ALLOW_WRITES=1. Results are capped at 1000 rows.",
			"annotations": queryHints,
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"sql": map[string]any{
						"type":        "string",
						"description": "The SQL statement to execute.",
					},
					"limit": map[string]any{
						"type":        "integer",
						"description": "Maximum number of rows to return (default 100, max 1000).",
					},
				},
				"required": []string{"sql"},
			},
		},
		{
			"name":        "search_schema",
			"description": "Search for tables and columns matching a keyword. Helps locate relevant fields in large database schemas.",
			"annotations": readOnly,
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{
						"type":        "string",
						"description": "Search query substring (case-insensitive). Searches table names and column names.",
					},
				},
				"required": []string{"query"},
			},
		},
		{
			"name":        "get_schema_summary",
			"description": "Get a high-level bird's-eye view of the database schema structure, base counts, and domain modules.",
			"annotations": readOnly,
			"inputSchema": map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			"name":        "get_db_stats",
			"description": "Get real-time database stats, size metrics, index performance, locks, and active connection statistics.",
			"annotations": readOnly,
			"inputSchema": map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
	}
}
