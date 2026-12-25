//go:build integration

package workspacedata_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/workspacedata"
)

// The prediction service makes its tables itself, in a schema that a server
// without the service may not have.
func testPredictions(t *testing.T, ctx context.Context, db *filledDatabase) {
	mine, other := uuid.NewString(), uuid.NewString()
	for id, name := range map[string]string{mine: "predicted", other: "neighbour of predicted"} {
		_, err := db.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, id, name)
		require.NoError(t, err)
		_, err = db.Exec(ctx, `
			INSERT INTO ml_predictions (task, tenant_id, company_id, entity_type, entity_id, value, payload)
			SELECT 'demand', $1, 'c1', 'product_id', $2 || ' ' || n, n, '{}' FROM generate_series(1, 3) n`, id, name)
		require.NoError(t, err)
	}
	_, err := db.Exec(ctx, `
		CREATE TABLE ml_recommendations AS SELECT task, tenant_id, entity_id FROM ml_predictions WHERE tenant_id = '`+mine+`' LIMIT 1;
		CREATE TABLE ml_runs (id bigint)`)
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), `DROP TABLE IF EXISTS ml_recommendations, ml_runs`)
		_, _ = db.Exec(context.Background(), `DELETE FROM ml_predictions WHERE tenant_id = ANY($1::uuid[])`, []string{mine, other})
	})
	require.NoError(t, err)

	cfg := workspaceConfig(t)
	cfg.WorkspaceErasureEnabled = true
	service := workspacedata.New(cfg, db, postgres.NewTxManager(db))
	doc, entries := makeCopy(t, ctx, service, mine)
	require.Equal(t, map[string]int64{"erp.ml_predictions": 3, "erp.ml_recommendations": 1}, doc.predictions())
	require.Contains(t, string(entries["data/erp.ml_predictions.csv"]), "predicted 3")
	require.NotContains(t, string(entries["data/erp.ml_predictions.csv"]), "neighbour")

	_, _, err = service.Delete(ctx, mine, "predicted", "")
	require.NoError(t, err)
	_, err = db.Exec(ctx, `UPDATE workspace_deletions SET deleted_at = now() - interval '31 days', erase_after = now() - interval '1 day' WHERE tenant_id = $1`, mine)
	require.NoError(t, err)
	require.NoError(t, service.RunErasure(ctx))
	left := func(tenantID string) (n int) {
		t.Helper()
		require.NoError(t, db.QueryRow(ctx, `SELECT count(*) FROM ml_predictions WHERE tenant_id = $1`, tenantID).Scan(&n))
		return n
	}
	require.Zero(t, left(mine))
	require.Equal(t, 3, left(other), "predictions of another workspace went too")
	list, err := service.Deletions(ctx)
	require.NoError(t, err)
	for _, record := range list {
		if record.TenantID == mine {
			require.Equal(t, "erased", record.Status)
			require.EqualValues(t, 3, record.Removed["erp.ml_predictions"])
			require.EqualValues(t, 1, record.Removed["erp.ml_recommendations"])
		}
	}

	_, err = db.Exec(ctx, `DROP TABLE IF EXISTS ml_recommendations, ml_runs`)
	require.NoError(t, err)
	doc, _ = makeCopy(t, ctx, service, other)
	require.Equal(t, map[string]int64{"erp.ml_predictions": 3}, doc.predictions())
}

func (m copyManifest) predictions() map[string]int64 {
	out := map[string]int64{}
	for _, entry := range m.Tables {
		if strings.HasPrefix(entry.Table, "erp.ml_") {
			out[entry.Table] = entry.Rows
		}
	}
	return out
}

func makeCopy(t *testing.T, ctx context.Context, service *workspacedata.Service, tenantID string) (copyManifest, map[string][]byte) {
	t.Helper()
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, UserID: "owner", Role: "tenant_admin"})
	export, err := service.RequestExport(scoped, tenantID, "owner")
	require.NoError(t, err)
	require.NoError(t, service.RunExports(ctx))
	link, _, err := service.ExportLink(scoped, tenantID, export.ID)
	require.NoError(t, err)
	parsed, err := url.Parse(link)
	require.NoError(t, err)
	file, size, _, err := service.OpenExport(ctx, export.ID, parsed.Query().Get("expires"), parsed.Query().Get("sig"))
	require.NoError(t, err)
	defer func() { _ = file.Close() }()
	raw, err := io.ReadAll(file)
	require.NoError(t, err)
	archive, err := zip.NewReader(bytes.NewReader(raw), size)
	require.NoError(t, err)
	entries := map[string][]byte{}
	for _, entry := range archive.File {
		in, err := entry.Open()
		require.NoError(t, err)
		entries[entry.Name], err = io.ReadAll(in)
		require.NoError(t, err)
	}
	var doc copyManifest
	require.NoError(t, json.Unmarshal(entries["manifest.json"], &doc))
	return doc, entries
}
