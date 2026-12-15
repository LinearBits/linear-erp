package seed

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

func readJSONFile(path string, dst any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, dst)
}

func mustJSONObj(v any) []byte {
	if v == nil {
		return []byte("{}")
	}
	b, err := json.Marshal(v)
	if err != nil {
		return []byte("{}")
	}
	return b
}

func mustJSONArr(v any) []byte {
	if v == nil {
		return []byte("[]")
	}
	b, err := json.Marshal(v)
	if err != nil {
		return []byte("[]")
	}
	return b
}

func jsonOrNil(v any) []byte {
	if v == nil {
		return nil
	}
	return mustJSONObj(v)
}

func intVal(v any, def int) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	default:
		return def
	}
}

func strValDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

func parseTime(v any) time.Time {
	s := strVal(v)
	if s == "" {
		return time.Now()
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Now()
	}
	return t
}

// upsertTenantLogicTemplateRecords writes tenant logic template rows.
//
// The platform templates a row was copied from are written by the server at
// boot (workflow EnsurePlatformLogicTemplates), not by the seed. A seed run
// before the first boot therefore leaves the link empty instead of failing on
// the foreign key; a run after it fills the link in.
func (s *Seeder) upsertTenantLogicTemplateRecords(ctx context.Context, records []map[string]any, tenantName string) error {
	const q = `INSERT INTO tenant_logic_templates
		(id, tenant_id, logic_key, variant_key, name, description, tags, representation,
		 table_content, graph_data, input_schema, output_schema,
		 source_platform_template_id, source_platform_version, version, status, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,
			(SELECT p.id FROM platform_logic_templates p WHERE p.id::text = $13::text),
			$14,$15,$16,$17,$18)
		ON CONFLICT (id) DO UPDATE SET
			tenant_id = EXCLUDED.tenant_id, logic_key = EXCLUDED.logic_key, variant_key = EXCLUDED.variant_key,
			name = EXCLUDED.name, description = EXCLUDED.description, tags = EXCLUDED.tags,
			representation = EXCLUDED.representation, table_content = EXCLUDED.table_content,
			graph_data = EXCLUDED.graph_data, input_schema = EXCLUDED.input_schema,
			output_schema = EXCLUDED.output_schema,
			source_platform_template_id = COALESCE(EXCLUDED.source_platform_template_id, tenant_logic_templates.source_platform_template_id),
			source_platform_version = EXCLUDED.source_platform_version,
			version = EXCLUDED.version, status = EXCLUDED.status,
			updated_at = EXCLUDED.updated_at, deleted_at = NULL`
	insertOnlyQ := q[:strings.Index(q, "ON CONFLICT")] + "ON CONFLICT (id) DO NOTHING"
	for i, rec := range records {
		stmt := q
		if isInsertOnlyRecord(rec) {
			stmt = insertOnlyQ
		}
		tenantID := strVal(rec["tenant_id"])
		if tenantID == "" {
			return fmt.Errorf("tenant_logic_templates[%d]: missing tenant_id for %s", i, tenantName)
		}
		_, err := s.exec.Exec(ctx, stmt,
			strVal(rec["id"]), tenantID, strVal(rec["logic_key"]), nullableString(strVal(rec["variant_key"])),
			strVal(rec["name"]), nullableString(strVal(rec["description"])), mustJSONArr(rec["tags"]),
			strVal(rec["representation"]), mustJSONObj(rec["table_content"]), mustJSONObj(rec["graph_data"]),
			jsonOrNil(rec["input_schema"]), jsonOrNil(rec["output_schema"]),
			nullableString(strVal(rec["source_platform_template_id"])), intVal(rec["source_platform_version"], 0),
			intVal(rec["version"], 1), strValDefault(strVal(rec["status"]), "published"),
			parseTime(rec["created_at"]), parseTime(rec["updated_at"]),
		)
		if err != nil {
			return fmt.Errorf("tenant_logic_templates[%d]: %w", i, err)
		}
	}
	return nil
}

// seedMergedTenantTemplates upserts tenant template rows merged from tenant seed directories.
func (s *Seeder) seedMergedTenantTemplates(ctx context.Context, stepName, filename string) error {
	var records []map[string]any
	loaded, err := s.loadMergedJSON(filename, &records)
	if err != nil {
		return err
	}
	if !loaded || len(records) == 0 {
		return nil
	}
	switch stepName {
	case "tenant_logic_templates":
		return s.upsertTenantLogicTemplateRecords(ctx, records, "merged")
	default:
		return fmt.Errorf("unknown tenant template step %q", stepName)
	}
}
