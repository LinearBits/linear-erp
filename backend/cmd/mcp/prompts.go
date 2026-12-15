package main

import (
	"fmt"
)

// getPromptsList returns the MCP schema definitions for our exposed prompts.
func getPromptsList() []map[string]any {
	return []map[string]any{
		{
			"name":        "database_health_check",
			"description": "Analyze connection pools, disk sizes, index statistics, and connection capacity.",
			"arguments":   []map[string]any{},
		},
		{
			"name":        "schema_expert",
			"description": "Act as a PostgreSQL lead architect to audit, analyze, and explain relationships between tables in the ERP.",
			"arguments": []map[string]any{
				{
					"name":        "module",
					"description": "Optional focus domain (e.g. POS, HR, Products, Inventory, Finance)",
					"required":    false,
				},
			},
		},
		{
			"name":        "query_optimizer",
			"description": "Optimize a specific PostgreSQL query for speed, index usage, and trace details using EXPLAIN plan analyzes.",
			"arguments": []map[string]any{
				{
					"name":        "sql",
					"description": "The exact SQL query to analyze and optimize.",
					"required":    true,
				},
			},
		},
	}
}

// handleGetPrompt returns prompt messages based on prompt name and arguments.
func handleGetPrompt(name string, arguments map[string]string) (any, error) {
	switch name {
	case "database_health_check":
		return map[string]any{
			"description": "Comprehensive PostgreSQL diagnostic agent prompt.",
			"messages": []map[string]any{
				{
					"role": "user",
					"content": map[string]any{
						"type": "text",
						"text": "You are a senior PostgreSQL database administrator. Please follow these steps to analyze our system health:\n" +
							"1. Call the 'get_db_stats' tool to inspect total size, top table rankings, active connections, and pool statistics.\n" +
							"2. If there are tables that stand out in index size or total size, inspect their columns using 'describe_table'.\n" +
							"3. Provide a summary report detailing:\n" +
							"   - Disk utilization health.\n" +
							"   - Top 3 potential bottleneck tables.\n" +
							"   - Recommendations on index optimization.",
					},
				},
			},
		}, nil

	case "schema_expert":
		module := arguments["module"]
		if module == "" {
			module = "all"
		}
		return map[string]any{
			"description": "Database architecture and foreign keys exploration prompt.",
			"messages": []map[string]any{
				{
					"role": "user",
					"content": map[string]any{
						"type": "text",
						"text": fmt.Sprintf("You are the chief PostgreSQL architect for the LinearBits ERP platform.\n"+
							"1. Use 'get_schema_summary' to scan table counts and categorize table prefixes.\n"+
							"2. Focus particularly on the module: '%s'.\n"+
							"3. Formulate a clean architectural chart showing foreign key relations, primary structures, and suggest how transactional integrity is enforced between the core domains.", module),
					},
				},
			},
		}, nil

	case "query_optimizer":
		sql := arguments["sql"]
		if sql == "" {
			return nil, fmt.Errorf("sql argument is required")
		}
		if err := validateSQL(sql); err != nil {
			return nil, fmt.Errorf("invalid sql argument: %w", err)
		}
		return map[string]any{
			"description": "PostgreSQL query optimizer prompt.",
			"messages": []map[string]any{
				{
					"role": "user",
					"content": map[string]any{
						"type": "text",
						"text": fmt.Sprintf(
							"You are a database performance tuner. Help me analyze and optimize the following query:\n\n"+
								"```sql\n%s\n```\n\n"+
								"Please follow these instructions:\n"+
								"1. Analyze the tables involved in the query using 'describe_table' to verify primary keys, foreign keys, and column data types.\n"+
								"2. Run the query with `EXPLAIN (ANALYZE, BUFFERS)` using the 'execute_query' tool to get the actual execution plan.\n"+
								"3. Detail the node execution bottlenecks (e.g. Seq Scan vs Index Scan, nested loops, disk spills).\n"+
								"4. Provide a rewritten, fully optimized SQL statement and recommend (do not execute) any CREATE INDEX commands needed to speed it up.",
							sql,
						),
					},
				},
			},
		}, nil

	default:
		return nil, fmt.Errorf("unknown prompt: %s", name)
	}
}
