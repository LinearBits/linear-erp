package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

func handleToolCall(ctx context.Context, dbPool *pgxpool.Pool, name string, arguments json.RawMessage) (any, error) {
	switch name {
	case "list_tables":
		return executeListTables(ctx, dbPool)
	case "describe_table":
		return executeDescribeTable(ctx, dbPool, arguments)
	case "execute_query":
		return executeRawSQL(ctx, dbPool, arguments)
	case "search_schema":
		return executeSearchSchema(ctx, dbPool, arguments)
	case "get_schema_summary":
		return executeGetSchemaSummary(ctx, dbPool)
	case "get_db_stats":
		return executeGetDBStats(ctx, dbPool)
	default:
		return nil, fmt.Errorf("unknown tool: %s", name)
	}
}

func executeListTables(ctx context.Context, dbPool *pgxpool.Pool) (any, error) {
	queryCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	query := `
		SELECT table_name 
		FROM information_schema.tables 
		WHERE table_schema = ANY (current_schemas(false)) 
		ORDER BY table_name;
	`
	rows, err := dbPool.Query(queryCtx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query tables: %w", err)
	}
	defer rows.Close()

	var tables []string
	for rows.Next() {
		var tableName string
		if err := rows.Scan(&tableName); err != nil {
			return nil, err
		}
		tables = append(tables, tableName)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate tables: %w", err)
	}

	if len(tables) == 0 {
		return map[string]any{
			"content": []map[string]any{
				{
					"type": "text",
					"text": "No tables found on the search path.",
				},
			},
		}, nil
	}

	formatted := fmt.Sprintf("Tables on the search path:\n- %s", strings.Join(tables, "\n- "))
	return map[string]any{
		"content": []map[string]any{
			{
				"type": "text",
				"text": formatted,
			},
		},
	}, nil
}

func executeDescribeTable(ctx context.Context, dbPool *pgxpool.Pool, arguments json.RawMessage) (any, error) {
	var args struct {
		TableName string `json:"table_name"`
	}
	if err := json.Unmarshal(arguments, &args); err != nil {
		return nil, fmt.Errorf("invalid arguments: %w", err)
	}
	if err := validateTableName(args.TableName); err != nil {
		return nil, err
	}

	queryCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	// Fetch columns schema
	colQuery := `
		SELECT column_name, data_type, is_nullable, column_default
		FROM information_schema.columns
		WHERE table_schema = ANY (current_schemas(false)) AND table_name = $1
		ORDER BY ordinal_position;
	`
	colRows, err := dbPool.Query(queryCtx, colQuery, args.TableName)
	if err != nil {
		return nil, fmt.Errorf("failed to query columns for table %s: %w", args.TableName, err)
	}
	defer colRows.Close()

	var columnsInfo []string
	columnsInfo = append(columnsInfo, fmt.Sprintf("Schema description for table '%s':", args.TableName))
	columnsInfo = append(
		columnsInfo,
		fmt.Sprintf("%-25s | %-20s | %-10s | %-20s", "Column Name", "Data Type", "Nullable", "Default"),
	)
	columnsInfo = append(columnsInfo, strings.Repeat("-", 85))

	found := false
	for colRows.Next() {
		var colName, dataType, isNullable string
		var colDefault *string
		if err := colRows.Scan(&colName, &dataType, &isNullable, &colDefault); err != nil {
			return nil, err
		}
		found = true
		defVal := "NULL"
		if colDefault != nil {
			defVal = *colDefault
		}
		columnsInfo = append(
			columnsInfo,
			fmt.Sprintf("%-25s | %-20s | %-10s | %-20s", colName, dataType, isNullable, defVal),
		)
	}

	if err := colRows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read columns for table %s: %w", args.TableName, err)
	}

	if !found {
		return nil, fmt.Errorf("table '%s' not found or has no columns", args.TableName)
	}

	// Fetch primary/foreign key constraints
	constQuery := `
		SELECT
			kcu.column_name,
			tc.constraint_type
		FROM
			information_schema.table_constraints tc
			JOIN information_schema.key_column_usage kcu
			  ON tc.constraint_name = kcu.constraint_name
			  AND tc.table_schema = kcu.table_schema
			  AND tc.table_name = kcu.table_name
		WHERE
			tc.table_schema = ANY (current_schemas(false)) 
			AND tc.table_name = $1 
			AND tc.constraint_type IN ('PRIMARY KEY', 'FOREIGN KEY');
	`
	constRows, err := dbPool.Query(queryCtx, constQuery, args.TableName)
	if err != nil {
		return nil, fmt.Errorf("failed to query constraints for table %s: %w", args.TableName, err)
	}
	defer constRows.Close()
	var keyInfo []string
	for constRows.Next() {
		var colName, constType string
		if err := constRows.Scan(&colName, &constType); err != nil {
			return nil, fmt.Errorf("failed to scan constraint for table %s: %w", args.TableName, err)
		}
		keyInfo = append(keyInfo, fmt.Sprintf("- %s: %s", colName, constType))
	}
	if err := constRows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read constraints for table %s: %w", args.TableName, err)
	}
	if len(keyInfo) > 0 {
		columnsInfo = append(columnsInfo, "\nConstraints/Keys:")
		columnsInfo = append(columnsInfo, keyInfo...)
	}

	return map[string]any{
		"content": []map[string]any{
			{
				"type": "text",
				"text": strings.Join(columnsInfo, "\n"),
			},
		},
	}, nil
}
