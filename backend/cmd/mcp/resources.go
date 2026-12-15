package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// getResourcesList queries information_schema and returns all tables and views as resources.
func getResourcesList(ctx context.Context, dbPool *pgxpool.Pool) ([]map[string]any, error) {
	queryCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	query := `
		SELECT table_name, table_type
		FROM information_schema.tables 
		WHERE table_schema = ANY (current_schemas(false)) 
		ORDER BY table_name;
	`
	rows, err := dbPool.Query(queryCtx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch tables for resources: %w", err)
	}
	defer rows.Close()

	var resources []map[string]any
	for rows.Next() {
		var name, tableType string
		if err := rows.Scan(&name, &tableType); err != nil {
			return nil, fmt.Errorf("failed to scan resource table row: %w", err)
		}
		displayName := fmt.Sprintf("Table public.%s Schema Details", name)
		if tableType == "VIEW" {
			displayName = fmt.Sprintf("View public.%s Schema Details", name)
		}
		resources = append(resources, map[string]any{
			"uri":  fmt.Sprintf("postgres://public/table/%s", name),
			"name": displayName,
			"description": fmt.Sprintf(
				"Dynamic schema, columns, defaults, and constraint keys details for the public.%s table.",
				name,
			),
			"mimeType": "text/plain",
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate resource tables: %w", err)
	}
	return resources, nil
}

// handleReadResource parses the requested resource URI and returns the detailed schema description.
func handleReadResource(ctx context.Context, dbPool *pgxpool.Pool, uri string) (any, error) {
	const prefix = "postgres://public/table/"
	if !strings.HasPrefix(uri, prefix) {
		return nil, fmt.Errorf("invalid resource URI: %s. Must start with %s", uri, prefix)
	}

	tableName := strings.TrimPrefix(uri, prefix)
	if err := validateTableName(tableName); err != nil {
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
	colRows, err := dbPool.Query(queryCtx, colQuery, tableName)
	if err != nil {
		return nil, fmt.Errorf("failed to query columns for table %s: %w", tableName, err)
	}
	defer colRows.Close()

	var columnsInfo []string
	columnsInfo = append(columnsInfo, fmt.Sprintf("Resource Schema for public.%s:", tableName))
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
		return nil, fmt.Errorf("failed to read columns for table %s: %w", tableName, err)
	}

	if !found {
		return nil, fmt.Errorf("table '%s' not found or has no columns", tableName)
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
	constRows, err := dbPool.Query(queryCtx, constQuery, tableName)
	if err != nil {
		return nil, fmt.Errorf("failed to query constraints for table %s: %w", tableName, err)
	}
	defer constRows.Close()
	var keyInfo []string
	for constRows.Next() {
		var colName, constType string
		if err := constRows.Scan(&colName, &constType); err != nil {
			return nil, fmt.Errorf("failed to scan constraint for table %s: %w", tableName, err)
		}
		keyInfo = append(keyInfo, fmt.Sprintf("- %s: %s", colName, constType))
	}
	if err := constRows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read constraints for table %s: %w", tableName, err)
	}
	if len(keyInfo) > 0 {
		columnsInfo = append(columnsInfo, "\nConstraints/Keys:")
		columnsInfo = append(columnsInfo, keyInfo...)
	}

	textResult := strings.Join(columnsInfo, "\n")
	return map[string]any{
		"contents": []map[string]any{
			{
				"uri":      uri,
				"mimeType": "text/plain",
				"text":     textResult,
			},
		},
	}, nil
}
