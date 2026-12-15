//go:build integration

package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/testutil"
)

// validateSQL only screens keywords; a write that carries none of them
// (COMMENT ON, SELECT setval(...)) must still be refused while writes are off.
func TestExecuteRawSQLIsReadOnlyWithoutWrites(t *testing.T) {
	t.Setenv("MCP_ALLOW_WRITES", "")
	ctx := context.Background()
	pool := testutil.OpenIntegrationPool(t, ctx)

	// Clearing a comment the table does not have is a write that changes nothing.
	args, _ := json.Marshal(map[string]any{"sql": `COMMENT ON TABLE tenants IS NULL`})
	if _, err := executeRawSQL(ctx, pool, args); err == nil || !strings.Contains(err.Error(), "read-only transaction") {
		t.Fatalf("COMMENT ON with writes disabled: err = %v", err)
	}

	args, _ = json.Marshal(map[string]any{"sql": `SELECT count(*) AS n FROM tenants`})
	result, err := executeRawSQL(ctx, pool, args)
	if err != nil {
		t.Fatal(err)
	}
	if text := result.(map[string]any)["content"].([]map[string]any)[0]["text"].(string); !strings.Contains(text, `"n"`) {
		t.Fatalf("read query returned %q", text)
	}
}

// Most tables carry a foreign key named company_tenant_scope_fkey, so the key
// listing has to match key columns on the table as well as the constraint name.
func TestDescribeTableListsOnlyItsOwnKeyColumns(t *testing.T) {
	ctx := context.Background()
	pool := testutil.OpenIntegrationPool(t, ctx)

	var want int
	if err := pool.QueryRow(ctx, `SELECT COALESCE(sum(cardinality(conkey)), 0)
		FROM pg_constraint WHERE conrelid = 'sales'::regclass AND contype IN ('p', 'f')`).Scan(&want); err != nil {
		t.Fatal(err)
	}
	if want == 0 {
		t.Fatal("sales has no key columns")
	}

	described, err := executeDescribeTable(ctx, pool, json.RawMessage(`{"table_name":"sales"}`))
	if err != nil {
		t.Fatal(err)
	}
	text := described.(map[string]any)["content"].([]map[string]any)[0]["text"].(string)
	if got := strings.Count(text, "\n- "); got != want {
		t.Fatalf("describe_table lists %d key columns for sales, want %d", got, want)
	}

	resource, err := handleReadResource(ctx, pool, "postgres://public/table/sales")
	if err != nil {
		t.Fatal(err)
	}
	text = resource.(map[string]any)["contents"].([]map[string]any)[0]["text"].(string)
	if got := strings.Count(text, "\n- "); got != want {
		t.Fatalf("the sales resource lists %d key columns, want %d", got, want)
	}
}
