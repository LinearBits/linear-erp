// gen-entity-schemas emits backend/docs/entity-schemas.json OpenAPI component schemas per entity.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/platform/app"
	"github.com/LinearBits/linear-erp/internal/platform/dbsafety"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
)

var coreEntities = []string{"product", "customer", "sale", "invoice"}

type columnMeta struct {
	Name       string `json:"name"`
	DataType   string `json:"data_type"`
	Nullable   bool   `json:"nullable"`
	HasDefault bool   `json:"has_default"`
	RefTable   string `json:"ref_table,omitempty"`
	RefEntity  string `json:"ref_entity,omitempty"`
}

func main() {
	if _, _, err := app.BootstrapPluginsForOpenAPI(); err != nil {
		fmt.Fprintf(os.Stderr, "bootstrap: %v\n", err)
		os.Exit(1)
	}

	schemas := make(map[string]any)
	definitions := entityregistry.GetAPIEntities()
	sort.Slice(definitions, func(i, j int) bool {
		return definitions[i].Name < definitions[j].Name
	})
	entityByTable := make(map[string]string, len(definitions))
	for _, def := range definitions {
		if _, exists := entityByTable[def.TableName]; !exists {
			entityByTable[def.TableName] = def.Name
		}
	}

	columnsByTable, err := loadColumnsFromDB()
	if err != nil {
		fmt.Fprintf(os.Stderr, "load database schema: %v\n", err)
		os.Exit(1)
	}

	var generationErrors []error
	for _, def := range definitions {
		if def.Name == "" || def.TableName == "" {
			continue
		}
		cols, err := registeredTableColumns(def.Name, def.TableName, columnsByTable)
		if err != nil {
			generationErrors = append(generationErrors, err)
			continue
		}
		cols = attachReferenceEntities(cols, entityByTable)
		schemaName := "Entity_" + titleCase(def.Name)
		schema, err := definitionToJSONSchema(def, cols)
		if err != nil {
			generationErrors = append(generationErrors, err)
			continue
		}
		schemas[schemaName] = schema
	}
	if len(generationErrors) > 0 {
		for _, err := range generationErrors {
			fmt.Fprintf(os.Stderr, "generate schema: %v\n", err)
		}
		os.Exit(1)
	}

	// Ensure core entities always have an entry even if registry/bootstrap missed them.
	for _, name := range coreEntities {
		schemaName := "Entity_" + titleCase(name)
		if _, ok := schemas[schemaName]; ok {
			continue
		}
		schemas[schemaName] = columnsToJSONSchema(name, defaultColumns(name))
	}

	out := filepath.Join("docs", "entity-schemas.json")
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "mkdir: %v\n", err)
		os.Exit(1)
	}
	payload, err := json.MarshalIndent(map[string]any{"schemas": schemas}, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "encode: %v\n", err)
		os.Exit(1)
	}
	if err := os.WriteFile(out, append(payload, '\n'), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "write: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Wrote %d entity schemas to %s\n", len(schemas), out)
}

func attachReferenceEntities(cols []columnMeta, entityByTable map[string]string) []columnMeta {
	out := append([]columnMeta(nil), cols...)
	for i := range out {
		out[i].RefEntity = entityByTable[out[i].RefTable]
	}
	return out
}

func definitionToJSONSchema(def entityregistry.EntityDefinition, cols []columnMeta) (map[string]any, error) {
	schema := columnsToJSONSchema(def.Name, cols)
	properties := schema["properties"].(map[string]any)
	required, _ := schema["required"].([]string)
	requiredSet := make(map[string]bool, len(required)+len(def.RequiredFields))
	for _, field := range required {
		requiredSet[field] = true
	}
	for _, field := range def.RequiredFields {
		if _, ok := properties[field]; !ok {
			return nil, fmt.Errorf("registered entity %s requires missing column %s on table %s", def.Name, field, def.TableName)
		}
		if !requiredSet[field] {
			required = append(required, field)
			requiredSet[field] = true
		}
	}
	if len(required) > 0 {
		schema["required"] = required
	}
	if status, ok := properties["status"].(map[string]any); ok {
		if len(def.AllowedStatuses) > 0 {
			status["enum"] = append([]string(nil), def.AllowedStatuses...)
		}
		if def.DefaultStatus != "" {
			status["default"] = def.DefaultStatus
		}
	}
	return schema, nil
}

func registeredTableColumns(entity, table string, columnsByTable map[string][]columnMeta) ([]columnMeta, error) {
	cols := columnsByTable[table]
	if len(cols) == 0 {
		return nil, fmt.Errorf("registered entity %s references missing table %s", entity, table)
	}
	return cols, nil
}

const loadColumnsSQL = `
		SELECT c.table_name, c.column_name, c.data_type, c.is_nullable = 'YES',
			c.column_default IS NOT NULL OR c.is_identity = 'YES' OR c.is_generated <> 'NEVER',
			COALESCE(fk.foreign_table_name, '')
		FROM information_schema.columns c
		LEFT JOIN (
			SELECT source.relname AS table_name, source_column.attname AS column_name,
				target.relname AS foreign_table_name
			FROM pg_constraint constraint_row
			JOIN pg_class source ON source.oid = constraint_row.conrelid
			JOIN pg_namespace source_namespace ON source_namespace.oid = source.relnamespace
			JOIN pg_class target ON target.oid = constraint_row.confrelid
			JOIN pg_namespace target_namespace ON target_namespace.oid = target.relnamespace
			JOIN LATERAL unnest(constraint_row.conkey) WITH ORDINALITY source_key(attnum, position) ON true
			JOIN LATERAL unnest(constraint_row.confkey) WITH ORDINALITY target_key(attnum, position)
				ON target_key.position = source_key.position
			JOIN pg_attribute source_column
				ON source_column.attrelid = source.oid AND source_column.attnum = source_key.attnum
			JOIN pg_attribute target_column
				ON target_column.attrelid = target.oid AND target_column.attnum = target_key.attnum
			WHERE constraint_row.contype = 'f'
				AND source_namespace.nspname = ANY (current_schemas(false))
				AND target_namespace.nspname = ANY (current_schemas(false))
				AND target_column.attname = 'id'
		) fk ON fk.table_name = c.table_name AND fk.column_name = c.column_name
		WHERE c.table_schema = ANY (current_schemas(false))
		ORDER BY c.table_name, c.ordinal_position, fk.foreign_table_name`

func loadColumnsFromDB() (map[string][]columnMeta, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	dsn := dbsafety.IntegrationDatabaseURL()
	if dsn == "" {
		return nil, fmt.Errorf("set INTEGRATION_DATABASE_URL to a fully migrated disposable database")
	}
	if err := dbsafety.ValidateIntegrationDSN(dsn); err != nil {
		return nil, fmt.Errorf("unsafe INTEGRATION_DATABASE_URL: %w", err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	defer pool.Close()

	// Relationships come from foreign keys: a database with cross-suite keys
	// decoupled (the default; ERP_DECOUPLE_SUITE_FKS=0 keeps them) would drop them from the schemas.
	var decoupled int
	if err := pool.QueryRow(ctx, `SELECT CASE WHEN to_regclass('public.suite_fk_archive') IS NULL THEN 0
		ELSE (SELECT count(*) FROM public.suite_fk_archive) END`).Scan(&decoupled); err != nil {
		return nil, fmt.Errorf("check decoupled foreign keys: %w", err)
	}
	if decoupled > 0 {
		return nil, fmt.Errorf("%d cross-suite foreign keys are decoupled in this database; generate against one migrated with ERP_DECOUPLE_SUITE_FKS=0", decoupled)
	}

	rows, err := pool.Query(ctx, loadColumnsSQL)
	if err != nil {
		return nil, fmt.Errorf("query columns: %w", err)
	}
	defer rows.Close()

	out := make(map[string][]columnMeta)
	for rows.Next() {
		var table, name, dataType, refTable string
		var nullable, hasDefault bool
		if err := rows.Scan(&table, &name, &dataType, &nullable, &hasDefault, &refTable); err != nil {
			return nil, fmt.Errorf("scan column: %w", err)
		}
		if err := appendColumnMeta(out, table, columnMeta{
			Name: name, DataType: dataType, Nullable: nullable, HasDefault: hasDefault,
			RefTable: refTable,
		}); err != nil {
			return nil, err
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read columns: %w", err)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("database returned no public table columns")
	}
	return out, nil
}

func appendColumnMeta(columnsByTable map[string][]columnMeta, table string, column columnMeta) error {
	columns := columnsByTable[table]
	for i := range columns {
		if columns[i].Name != column.Name {
			continue
		}
		if columns[i].RefTable != "" && column.RefTable != "" && columns[i].RefTable != column.RefTable {
			return fmt.Errorf(
				"ambiguous entity reference for %s.%s: both %s.id and %s.id",
				table, column.Name, columns[i].RefTable, column.RefTable,
			)
		}
		if columns[i].RefTable == "" && column.RefTable != "" {
			columns[i].RefTable = column.RefTable
		}
		columnsByTable[table] = columns
		return nil
	}
	columnsByTable[table] = append(columns, column)
	return nil
}

func defaultColumns(entity string) []columnMeta {
	_ = entity
	return []columnMeta{
		{Name: "id", DataType: "uuid", Nullable: false},
		{Name: "tenant_id", DataType: "uuid", Nullable: true},
		{Name: "company_id", DataType: "uuid", Nullable: true},
		{Name: "created_at", DataType: "timestamp with time zone", Nullable: true},
		{Name: "updated_at", DataType: "timestamp with time zone", Nullable: true},
	}
}

func columnsToJSONSchema(entity string, cols []columnMeta) map[string]any {
	properties := make(map[string]any, len(cols))
	required := make([]string, 0)
	for _, col := range cols {
		property := map[string]any{}
		if !strings.Contains(col.DataType, "json") {
			property["type"] = pgTypeToOpenAPI(col.DataType)
			if format := pgTypeFormat(col.DataType); format != "" {
				property["format"] = format
			}
		}
		if col.RefEntity != "" {
			property["x-ref-entity"] = col.RefEntity
		}
		properties[col.Name] = property
		if col.Name == "id" || (!col.Nullable && !col.HasDefault && !platformManagedColumn(col.Name)) {
			required = append(required, col.Name)
		}
	}
	schema := map[string]any{
		"type":        "object",
		"description": fmt.Sprintf("Entity record for %s", entity),
		"properties":  properties,
	}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

func pgTypeFormat(pgType string) string {
	switch {
	case pgType == "uuid":
		return "uuid"
	case pgType == "date":
		return "date"
	case strings.Contains(pgType, "timestamp"):
		return "date-time"
	default:
		return ""
	}
}

func platformManagedColumn(name string) bool {
	switch name {
	case "tenant_id", "company_id", "created_at", "updated_at", "created_by", "created_by_id", "updated_by", "updated_by_id":
		return true
	default:
		return false
	}
}

func pgTypeToOpenAPI(pgType string) string {
	switch {
	case strings.Contains(pgType, "int"):
		return "integer"
	case strings.Contains(pgType, "numeric"), strings.Contains(pgType, "decimal"), strings.Contains(pgType, "double"), strings.Contains(pgType, "real"):
		return "number"
	case strings.Contains(pgType, "bool"):
		return "boolean"
	case strings.Contains(pgType, "json"):
		return "object"
	default:
		return "string"
	}
}

func titleCase(name string) string {
	if name == "" {
		return name
	}
	return strings.ToUpper(name[:1]) + name[1:]
}
