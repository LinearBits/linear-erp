//go:build integration

package workspacedata_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/storage"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/workspacedata"
)

type copyManifest struct {
	WorkspaceID string `json:"workspace_id"`
	RecordCount int64  `json:"record_count"`
	Tables      []struct {
		File    string   `json:"file"`
		Table   string   `json:"table"`
		Rows    int64    `json:"rows"`
		Columns []string `json:"columns"`
		LeftOut []string `json:"left_out_columns"`
	} `json:"tables"`
	LeftOutTables map[string]string `json:"left_out_tables"`
	Files         struct {
		Count   int      `json:"count"`
		Missing []string `json:"missing"`
	} `json:"files"`
}

// secretLooking is wider than the rule the copy uses. A column that matches it
// and is copied has to be named here, so a migration that adds a secret under
// an unexpected name stops this test instead of leaving in someone's copy.
var (
	secretLooking = regexp.MustCompile(`password|passwd|secret|token|(^|_)pin|otp|hash|fingerprint|credential|nonce|encrypt|(^|_)enc(_|$)|api_?key|private|signature|salt|verifier|recovery|cookie|cvv`)
	notSecrets    = map[string]bool{
		"ai_tenant_quotas.monthly_token_limit": true, "ai_usage_monthly.tokens": true,
		"pos_tenant_security.fingerprint_required": true, "system_settings.is_encrypted": true,
		"workspace_members.must_change_password": true, "workspace_members.password_last_changed": true, "workspace_members.pos_pin_set_at": true,
		"employee_certifications.credential_id": true, "logic_process_runs.pinned": true,
		"workflow_integrations.token_expires_at": true, "comments.is_pinned": true,
		"interview_canvas_sessions.guest_token_expires_at": true,
	}
)

func testCopy(t *testing.T, ctx context.Context, db *filledDatabase) {
	owner := db.addWorkspace(t, ctx, "copied")
	other := db.addWorkspace(t, ctx, "neighbour")
	cfg := workspaceConfig(t)
	service := workspacedata.New(cfg, db, postgres.NewTxManager(db))
	putFile(t, cfg.FileUploadDir, owner+"/c1/"+uuid.NewString()+".pdf")
	putFile(t, cfg.FileUploadDir, storage.PrivateFolder(owner)+"c1/"+uuid.NewString())
	putFile(t, cfg.FileUploadDir, storage.PrivateFolder(other)+"c1/"+uuid.NewString())
	putFile(t, cfg.FileUploadDir, other+"/c1/"+uuid.NewString()+".pdf")
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: owner, UserID: "owner", Role: "tenant_admin"})

	_, err := db.Exec(ctx, `DELETE FROM workspace_exports`)
	require.NoError(t, err)
	// The mail about a booking carries the link that manages it.
	manage := "manage-" + uuid.NewString()
	_, err = db.Exec(ctx, `UPDATE outbound_emails SET text_body = 'https://shop.test/erp/book/manage#' || $2, html_body = '<a href="https://shop.test/erp/book/manage#' || $2 || '">' WHERE tenant_id = $1`, owner, manage)
	require.NoError(t, err)
	export, err := service.RequestExport(scoped, owner, "owner")
	require.NoError(t, err)
	require.Equal(t, "queued", export.Status)
	again, err := service.RequestExport(scoped, owner, "owner")
	require.NoError(t, err)
	require.Equal(t, export.ID, again.ID, "a second click made a second copy")
	_, _, err = service.ExportLink(scoped, owner, export.ID)
	require.Error(t, err, "a copy that is not made yet has a link")

	require.NoError(t, service.RunExports(ctx))
	list, err := service.Exports(scoped, owner)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, "ready", list[0].Status)
	require.WithinDuration(t, time.Now().AddDate(0, 0, 7), *list[0].ExpiresAt, time.Minute)

	link, until, err := service.ExportLink(scoped, owner, export.ID)
	require.NoError(t, err)
	require.WithinDuration(t, time.Now().Add(15*time.Minute), until, time.Minute)
	_, _, err = service.ExportLink(scoped, other, export.ID)
	require.Error(t, err, "another workspace got a link to this copy")

	parsed, err := url.Parse(link)
	require.NoError(t, err)
	expires, sig := parsed.Query().Get("expires"), parsed.Query().Get("sig")
	_, _, _, err = service.OpenExport(ctx, export.ID, expires, sig[:len(sig)-1]+"x")
	require.Error(t, err)
	_, _, _, err = service.OpenExport(ctx, export.ID, "4102444800", sig)
	require.Error(t, err, "the end of the link can be moved")
	file, size, name, err := service.OpenExport(ctx, export.ID, expires, sig)
	require.NoError(t, err)
	raw, err := io.ReadAll(file)
	require.NoError(t, err)
	require.NoError(t, file.Close())
	require.Len(t, raw, int(size))
	require.Regexp(t, `^workspace-copy-\d{4}-\d\d-\d\d\.zip$`, name)

	entries := map[string][]byte{}
	archive, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	require.NoError(t, err)
	for _, entry := range archive.File {
		in, err := entry.Open()
		require.NoError(t, err)
		entries[entry.Name], err = io.ReadAll(in)
		require.NoError(t, err)
	}
	require.Contains(t, entries, "README.txt")
	var doc copyManifest
	require.NoError(t, json.Unmarshal(entries["manifest.json"], &doc))
	require.Equal(t, owner, doc.WorkspaceID)
	require.Equal(t, 2, doc.Files.Count, "one upload and one private file, both of this workspace")
	require.Empty(t, doc.Files.Missing)

	for name, content := range entries {
		require.NotContains(t, string(content), manage, "%s holds the link to a booking", name)
	}

	covered := map[string]bool{}
	var total int64
	for _, entry := range doc.Tables {
		covered[entry.Table] = true
		total += entry.Rows
		scope := "tenant_id"
		if entry.Table == "tenants" {
			scope = "id"
		}
		var stored int64
		require.NoError(t, db.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM %s WHERE %s = $1`, pgx.Identifier(strings.Split(entry.Table, ".")).Sanitize(), scope), owner).Scan(&stored))
		if entry.Table != "audit_logs" { // opening the link wrote another entry
			require.Equal(t, stored, entry.Rows, entry.Table)
		}
		sheet, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(entries[entry.File], []byte("\uFEFF")))).ReadAll()
		require.NoError(t, err, entry.File)
		require.Equal(t, entry.Columns, sheet[0], entry.File)
		require.Len(t, sheet, int(entry.Rows)+1, entry.File)
		for _, column := range entry.Columns {
			if secretLooking.MatchString(column) && !notSecrets[entry.Table+"."+column] {
				t.Errorf("%s.%s looks like a secret and is copied", entry.Table, column)
			}
		}
	}
	require.Equal(t, doc.RecordCount, total)
	for _, table := range db.tables {
		if _, out := doc.LeftOutTables[table]; !out && !covered[table] {
			t.Errorf("%s has rows and is neither in the copy nor named as left out", table)
		}
	}
	for _, table := range []string{"customers", "invoices", "transaction_ledgers", "payslips", "audit_logs", "tenants"} {
		require.True(t, covered[table], table)
	}

	everything := string(bytes.Join(func() [][]byte {
		var out [][]byte
		for _, content := range entries {
			out = append(out, content)
		}
		return out
	}(), nil))
	require.NotContains(t, everything, "hidden ", "a secret inside a settings value was copied")
	require.Contains(t, everything, "kept ")
	require.NotContains(t, everything, other, "the copy names another workspace")

	_, err = db.Exec(ctx, `UPDATE workspace_exports SET expires_at = now() - interval '1 minute' WHERE id = $1`, export.ID)
	require.NoError(t, err)
	_, _, _, err = service.OpenExport(ctx, export.ID, expires, sig)
	require.Error(t, err, "a copy can be downloaded after its time")
	require.NoError(t, service.RunExports(ctx))
	list, err = service.Exports(scoped, owner)
	require.NoError(t, err)
	require.Equal(t, "expired", list[0].Status)
	left, err := os.ReadDir(cfg.FileUploadDir + "/workspace-exports/" + strings.ToLower(owner))
	require.NoError(t, err)
	require.Empty(t, left, "the file of an expired copy is still there")

	// A server that stopped while making a copy starts it again, not forever.
	stuck, err := service.RequestExport(scoped, owner, "owner")
	require.NoError(t, err)
	set := func(attempts int) {
		_, err := db.Exec(ctx, `UPDATE workspace_exports SET status = 'running', attempts = $2 WHERE id = $1`, stuck.ID, attempts)
		require.NoError(t, err)
	}
	stored := func(want int, why string) {
		t.Helper()
		found, err := os.ReadDir(cfg.FileUploadDir + "/workspace-exports/" + strings.ToLower(owner))
		require.NoError(t, err)
		require.Len(t, found, want, why)
	}
	set(3)
	require.NoError(t, service.RunExports(ctx))
	list, err = service.Exports(scoped, owner)
	require.NoError(t, err)
	require.Equal(t, "failed", list[0].Status)
	set(1)
	require.NoError(t, service.RunExports(ctx))
	list, err = service.Exports(scoped, owner)
	require.NoError(t, err)
	require.Equal(t, "ready", list[0].Status)
	stored(1, "the copy")
	// It stopped with the file stored and the copy not yet marked as made.
	set(1)
	require.NoError(t, service.RunExports(ctx))
	stored(1, "the file of the attempt before is still there")
	set(3)
	require.NoError(t, service.RunExports(ctx))
	require.NoError(t, service.RunExports(ctx))
	stored(0, "the file of a copy that failed is still there")
}
