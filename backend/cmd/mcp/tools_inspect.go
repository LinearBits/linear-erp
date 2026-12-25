package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

func executeSearchSchema(ctx context.Context, dbPool *pgxpool.Pool, arguments json.RawMessage) (any, error) {
	var args struct {
		Query string `json:"query"`
	}
	if err := json.Unmarshal(arguments, &args); err != nil {
		return nil, fmt.Errorf("invalid arguments: %w", err)
	}
	if err := validateSearchQuery(args.Query); err != nil {
		return nil, err
	}

	queryCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	sqlQuery := `
		SELECT 
			c.table_name,
			c.column_name,
			c.data_type,
			c.is_nullable
		FROM 
			information_schema.columns c
		JOIN 
			information_schema.tables t ON t.table_name = c.table_name AND t.table_schema = c.table_schema
		WHERE 
			c.table_schema = ANY (current_schemas(false))
			AND t.table_type = 'BASE TABLE'
			AND (
				c.table_name ILIKE $1 
				OR c.column_name ILIKE $1
			)
		ORDER BY 
			c.table_name, c.ordinal_position;
	`
	keyword := "%" + args.Query + "%"
	rows, err := dbPool.Query(queryCtx, sqlQuery, keyword)
	if err != nil {
		return nil, fmt.Errorf("failed to query schema search: %w", err)
	}
	defer rows.Close()

	type Match struct {
		TableName  string
		ColumnName string
		DataType   string
		Nullable   string
	}

	var matches []Match
	truncated := false
	for rows.Next() {
		if len(matches) >= maxRowLimit {
			truncated = true
			break
		}
		var m Match
		if err := rows.Scan(&m.TableName, &m.ColumnName, &m.DataType, &m.Nullable); err != nil {
			return nil, err
		}
		matches = append(matches, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate schema search results: %w", err)
	}

	if len(matches) == 0 {
		return map[string]any{
			"content": []map[string]any{
				{
					"type": "text",
					"text": fmt.Sprintf("No columns or tables matched keyphrase '%s'.", args.Query),
				},
			},
		}, nil
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Matches for keyphrase '%s' in schema columns:\n\n", args.Query))
	sb.WriteString(fmt.Sprintf("%-28s | %-25s | %-15s | %-8s\n", "Table Name", "Column Name", "Data Type", "Nullable"))
	sb.WriteString(strings.Repeat("-", 80) + "\n")

	for _, m := range matches {
		sb.WriteString(fmt.Sprintf("%-28s | %-25s | %-15s | %-8s\n", m.TableName, m.ColumnName, m.DataType, m.Nullable))
	}
	if truncated {
		sb.WriteString(
			fmt.Sprintf("\n[Warning: Results truncated at %d matches. Narrow your search query.]\n", maxRowLimit),
		)
	}

	return map[string]any{
		"content": []map[string]any{
			{
				"type": "text",
				"text": sb.String(),
			},
		},
	}, nil
}

func executeGetSchemaSummary(ctx context.Context, dbPool *pgxpool.Pool) (any, error) {
	queryCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	countsQuery := `
		SELECT 
			(SELECT count(*) FROM information_schema.tables WHERE table_schema = ANY (current_schemas(false)) AND table_type = 'BASE TABLE') as table_count,
			(SELECT count(*) FROM information_schema.tables WHERE table_schema = ANY (current_schemas(false)) AND table_type = 'VIEW') as view_count,
			(SELECT count(*) FROM information_schema.columns WHERE table_schema = ANY (current_schemas(false))) as column_count;
	`
	var tableCount, viewCount, columnCount int
	err := dbPool.QueryRow(queryCtx, countsQuery).Scan(&tableCount, &viewCount, &columnCount)
	if err != nil {
		return nil, fmt.Errorf("failed to scan schema metrics: %w", err)
	}

	tablesQuery := `
		SELECT table_name 
		FROM information_schema.tables 
		WHERE table_schema = ANY (current_schemas(false)) AND table_type = 'BASE TABLE'
		ORDER BY table_name;
	`
	tRows, err := dbPool.Query(queryCtx, tablesQuery)
	if err != nil {
		return nil, fmt.Errorf("failed to list tables for summary: %w", err)
	}
	defer tRows.Close()

	var tables []string
	for tRows.Next() {
		var name string
		if err := tRows.Scan(&name); err != nil {
			return nil, fmt.Errorf("failed to scan table name for summary: %w", err)
		}
		tables = append(tables, name)
	}
	if err := tRows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read tables for summary: %w", err)
	}

	// Categorize tables for the model
	modules := map[string][]string{
		"POS & Cashiers (Retail)":       {},
		"Products & Inventory":          {},
		"Sales, Invoices & Customers":   {},
		"HR & Employee Management":      {},
		"Finance & Ledger (ERP)":        {},
		"System Core, Auth & Pipelines": {},
		"Miscellaneous":                 {},
	}

	for _, t := range tables {
		prefix := strings.ToLower(t)
		switch {
		case strings.HasPrefix(prefix, "pos_") || strings.Contains(prefix, "cashier") || prefix == "registers" || prefix == "receipts" || prefix == "receipt_templates" || prefix == "parked_orders" || prefix == "layaways":
			modules["POS & Cashiers (Retail)"] = append(modules["POS & Cashiers (Retail)"], t)
		case strings.HasPrefix(prefix, "product") || prefix == "categories" || prefix == "brands" || strings.HasPrefix(prefix, "stock_") || prefix == "warehouses" || strings.HasPrefix(prefix, "supplier") || prefix == "serial_numbers" || prefix == "landed_costs" || prefix == "batches" || prefix == "goods_receipts":
			modules["Products & Inventory"] = append(modules["Products & Inventory"], t)
		case strings.HasPrefix(prefix, "sales") || prefix == "customers" || prefix == "customer_groups" || strings.HasPrefix(prefix, "customer_") || prefix == "invoices" || prefix == "payments" || prefix == "quotations" || prefix == "quotation_items" || prefix == "returns" || prefix == "return_items" || prefix == "discounts" || prefix == "coupons" || prefix == "promotions" || prefix == "loyalty_programs" || prefix == "gift_cards" || prefix == "gift_card_transactions":
			modules["Sales, Invoices & Customers"] = append(modules["Sales, Invoices & Customers"], t)
		case prefix == "employees" || prefix == "departments" || prefix == "attendance" || strings.HasPrefix(prefix, "leave_") || strings.HasPrefix(prefix, "training_") || prefix == "onboarding_documents" || prefix == "time_logs":
			modules["HR & Employee Management"] = append(modules["HR & Employee Management"], t)
		case prefix == "budgets" || prefix == "expenses" || prefix == "financial_reports" || prefix == "fiscal_periods" || prefix == "fixed_assets" || prefix == "journals" || prefix == "cost_centers" || prefix == "chart_of_accounts" || prefix == "currencies" || prefix == "tax_rules" || prefix == "tax_reports" || prefix == "transaction_ledgers":
			modules["Finance & Ledger (ERP)"] = append(modules["Finance & Ledger (ERP)"], t)
		case prefix == "users" || prefix == "workspace_members" || prefix == "roles" || prefix == "permissions" || strings.HasPrefix(prefix, "role_") || strings.HasPrefix(prefix, "user_") || prefix == "auth_tokens" || prefix == "companies" || prefix == "company_settings" || strings.HasPrefix(prefix, "automation") || prefix == "audit_logs" || strings.HasPrefix(prefix, "webhook") || strings.HasPrefix(prefix, "template") || prefix == "document_versions" || prefix == "documents" || prefix == "event_outbox" || prefix == "idempotency_records" || prefix == "seed_metadata" || prefix == "schema_migrations" || prefix == "tenants" || prefix == "tenant_modules" || prefix == "modules" || prefix == "notifications":
			modules["System Core, Auth & Pipelines"] = append(modules["System Core, Auth & Pipelines"], t)
		default:
			modules["Miscellaneous"] = append(modules["Miscellaneous"], t)
		}
	}

	var sb strings.Builder
	sb.WriteString("========================================================================\n")
	sb.WriteString("                   DATABASE SCHEMA BIRD'S-EYE SUMMARY                   \n")
	sb.WriteString("========================================================================\n\n")
	sb.WriteString(fmt.Sprintf("  - Total Base Tables: %d\n", tableCount))
	sb.WriteString(fmt.Sprintf("  - Total Views:       %d\n", viewCount))
	sb.WriteString(fmt.Sprintf("  - Total Columns:     %d\n\n", columnCount))

	sb.WriteString("ERP Architectural Domain Modules:\n")
	for _, mName := range []string{
		"POS & Cashiers (Retail)",
		"Products & Inventory",
		"Sales, Invoices & Customers",
		"HR & Employee Management",
		"Finance & Ledger (ERP)",
		"System Core, Auth & Pipelines",
		"Miscellaneous",
	} {
		tList := modules[mName]
		if len(tList) == 0 {
			continue
		}
		sb.WriteString(fmt.Sprintf("\n[%s] (%d tables):\n", mName, len(tList)))
		sb.WriteString(fmt.Sprintf("  - %s\n", strings.Join(tList, ", ")))
	}

	return map[string]any{
		"content": []map[string]any{
			{
				"type": "text",
				"text": sb.String(),
			},
		},
	}, nil
}

func executeGetDBStats(ctx context.Context, dbPool *pgxpool.Pool) (any, error) {
	queryCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	// 1. Total size
	var dbSize string
	err := dbPool.QueryRow(queryCtx, "SELECT pg_size_pretty(pg_database_size(current_database()))").Scan(&dbSize)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch database size: %w", err)
	}

	// 2. Connections
	var activeConns int
	err = dbPool.QueryRow(queryCtx, "SELECT count(*) FROM pg_stat_activity").Scan(&activeConns)
	if err != nil {
		activeConns = 1
	}

	// 3. Top 10 tables size
	largestTablesQuery := `
		SELECT
			relname AS table_name,
			pg_size_pretty(pg_total_relation_size(C.oid)) AS total_size,
			pg_size_pretty(pg_relation_size(C.oid)) AS table_size,
			pg_size_pretty(pg_total_relation_size(C.oid) - pg_relation_size(C.oid)) AS index_size
		FROM
			pg_class C
			LEFT JOIN pg_namespace N ON (N.oid = C.relnamespace)
		WHERE
			nspname = ANY (current_schemas(false))
			AND relkind = 'r'
		ORDER BY
			pg_total_relation_size(C.oid) DESC
		LIMIT 10;
	`
	rows, err := dbPool.Query(queryCtx, largestTablesQuery)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch largest tables: %w", err)
	}
	defer rows.Close()

	type TableSize struct {
		Name      string
		TotalSize string
		TableSize string
		IndexSize string
	}

	var tSizes []TableSize
	for rows.Next() {
		var ts TableSize
		if err := rows.Scan(&ts.Name, &ts.TotalSize, &ts.TableSize, &ts.IndexSize); err != nil {
			return nil, fmt.Errorf("failed to scan table size: %w", err)
		}
		tSizes = append(tSizes, ts)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate table sizes: %w", err)
	}

	// Pool statistics
	stat := dbPool.Stat()

	var sb strings.Builder
	sb.WriteString("========================================================================\n")
	sb.WriteString("                      REAL-TIME DATABASE STATISTICS                     \n")
	sb.WriteString("========================================================================\n\n")
	sb.WriteString(fmt.Sprintf("  - Database Name:       %s\n", dbPool.Config().ConnConfig.Database))
	sb.WriteString(fmt.Sprintf("  - Database Total Size: %s\n", dbSize))
	sb.WriteString(fmt.Sprintf("  - Active Connections:  %d\n\n", activeConns))

	sb.WriteString("PGX Connection Pool stats:\n")
	sb.WriteString(fmt.Sprintf("  - Total Connections:   %d\n", stat.TotalConns()))
	sb.WriteString(fmt.Sprintf("  - Idle Connections:    %d\n", stat.IdleConns()))
	sb.WriteString(fmt.Sprintf("  - Max Connections:     %d\n", stat.MaxConns()))
	sb.WriteString(fmt.Sprintf("  - Acquired Conns Count: %d\n\n", stat.AcquireCount()))

	sb.WriteString("Top 10 Largest Tables:\n\n")
	sb.WriteString(
		fmt.Sprintf("%-28s | %-12s | %-12s | %-12s\n", "Table Name", "Total Size", "Table Size", "Index Size"),
	)
	sb.WriteString(strings.Repeat("-", 72) + "\n")

	for _, ts := range tSizes {
		sb.WriteString(
			fmt.Sprintf("%-28s | %-12s | %-12s | %-12s\n", ts.Name, ts.TotalSize, ts.TableSize, ts.IndexSize),
		)
	}

	return map[string]any{
		"content": []map[string]any{
			{
				"type": "text",
				"text": sb.String(),
			},
		},
	}, nil
}
