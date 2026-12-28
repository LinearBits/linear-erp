package workspacedata

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	"github.com/LinearBits/linear-erp/internal/pkg/csvcell"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/storage"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// manifest is manifest.json of a copy: what it holds, and what it leaves out.
type manifest struct {
	Format        string            `json:"format"`
	FormatVersion int               `json:"format_version"`
	WorkspaceID   string            `json:"workspace_id"`
	WorkspaceName string            `json:"workspace_name"`
	CreatedAt     time.Time         `json:"created_at"`
	RecordCount   int64             `json:"record_count"`
	Tables        []manifestTable   `json:"tables"`
	EmptyTables   []string          `json:"empty_tables"`
	LeftOutTables map[string]string `json:"left_out_tables"`
	Files         manifestFiles     `json:"files"`
}

type manifestTable struct {
	File           string   `json:"file"`
	Table          string   `json:"table"`
	Entity         string   `json:"entity,omitempty"`
	Rows           int64    `json:"rows"`
	SHA256         string   `json:"sha256"`
	Columns        []string `json:"columns"`
	LeftOutColumns []string `json:"left_out_columns,omitempty"`
}

type manifestFiles struct {
	Count   int      `json:"count"`
	Bytes   int64    `json:"bytes"`
	Missing []string `json:"missing"`
}

const readme = `This is a full copy of your workspace.

data/           One CSV file for each kind of record. They open in Excel, Google
                Sheets or Numbers. An empty kind has no file.
files/          The pictures and documents your team uploaded. The address stored
                with a record ends with the name of its file.
private-files/  The files kept with records, such as contracts and receipts.
                data/record_attachments.csv says which record each one belongs
                to and what it was called.
manifest.json   How many records each file holds, and what was left out.

Passwords, PINs, sign-in codes, access keys and connection passwords are not in
this copy. Everything else is, including pay and bank details, so keep it where
only you can open it.
`

// copyWorkspace writes the ZIP of one workspace. The records are read in one
// transaction, so they agree with each other however long it takes. It runs in
// the workspace's own scope: row-level security holds for the copy too.
func (s *Service) copyWorkspace(ctx context.Context, tenantID string, files storage.Storage, out io.Writer) (manifest, error) {
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID})
	doc := manifest{
		Format: "workspace-copy", FormatVersion: 1, WorkspaceID: tenantID, CreatedAt: s.now().UTC(),
		Tables: []manifestTable{}, EmptyTables: []string{}, LeftOutTables: map[string]string{},
		Files: manifestFiles{Missing: []string{}},
	}
	archive := zip.NewWriter(out)
	if err := writeEntry(archive, "README.txt", strings.NewReader(readme)); err != nil {
		return doc, err
	}
	if err := s.copyRecords(ctx, tenantID, archive, &doc); err != nil {
		return doc, err
	}
	if err := copyFiles(ctx, tenantID, files, archive, &doc); err != nil {
		return doc, err
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return doc, err
	}
	if err := writeEntry(archive, "manifest.json", strings.NewReader(string(raw)+"\n")); err != nil {
		return doc, err
	}
	return doc, archive.Close()
}

func (s *Service) copyRecords(ctx context.Context, tenantID string, archive *zip.Writer, doc *manifest) error {
	tx, err := s.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return fmt.Errorf("start reading the workspace: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	// One large table may take longer than a page may; each statement still ends.
	if _, err := tx.Exec(ctx, `SET LOCAL statement_timeout = '30min'`); err != nil {
		return err
	}
	tables, err := workspaceTables(ctx, tx)
	if err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, `SELECT name FROM tenants WHERE id = $1`, tenantID).Scan(&doc.WorkspaceName); err != nil {
		return fmt.Errorf("read the workspace: %w", err)
	}
	profile, err := tenantColumns(ctx, tx)
	if err != nil {
		return err
	}
	entities := EntityNames()
	for _, t := range append([]table{profile}, tables...) {
		if reason, out := leftOutTables[t.Name]; out {
			doc.LeftOutTables[t.Name] = reason
			continue
		}
		if t.Unreadable {
			doc.LeftOutTables[t.Name] = "predictions this server is not allowed to read"
			continue
		}
		scope := "tenant_id"
		if t.Name == tenantsTable {
			scope = "id"
		}
		entry, err := copyTable(ctx, tx, t, scope, tenantID, archive)
		if err != nil {
			return fmt.Errorf("copy %s: %w", t.Name, err)
		}
		if entry.Rows == 0 {
			doc.EmptyTables = append(doc.EmptyTables, t.Name)
			continue
		}
		entry.Entity = entities[t.Name]
		doc.RecordCount += entry.Rows
		doc.Tables = append(doc.Tables, entry)
	}
	return nil
}

func tenantColumns(ctx context.Context, q dbpkg.DBTX) (table, error) {
	rows, err := q.Query(ctx, `
		SELECT a.attname, format_type(a.atttypid, NULL) FROM pg_attribute a
		 WHERE a.attrelid = 'tenants'::regclass AND a.attnum > 0 AND NOT a.attisdropped ORDER BY a.attnum`)
	if err != nil {
		return table{}, err
	}
	defer rows.Close()
	out := table{Name: tenantsTable}
	for rows.Next() {
		var col column
		if err := rows.Scan(&col.Name, &col.Type); err != nil {
			return table{}, err
		}
		out.Columns = append(out.Columns, col)
	}
	return out, rows.Err()
}

// copyTable writes one CSV file. A table without rows writes none.
func copyTable(ctx context.Context, tx pgx.Tx, t table, scope, tenantID string, archive *zip.Writer) (manifestTable, error) {
	kept, secrets := copiedColumns(t)
	entry := manifestTable{File: "data/" + t.Name + ".csv", Table: t.Name, LeftOutColumns: secrets}
	selected := make([]string, 0, len(kept))
	encrypted := -1
	for i, col := range kept {
		entry.Columns = append(entry.Columns, col.Name)
		selected = append(selected, pgx.Identifier{col.Name}.Sanitize()+"::text")
		if col.Name == "is_encrypted" {
			encrypted = i
		}
	}
	rows, err := tx.Query(ctx, pgkit.FormatSQL(`SELECT %s FROM %s WHERE %s = $1`,
		pgkit.LiteralSQL(strings.Join(selected, ", ")), pgkit.LiteralSQL(quotedTable(t.Name)), pgkit.LiteralSQL(scope)).SQL(), tenantID)
	if err != nil {
		return entry, err
	}
	defer rows.Close()

	var sheet *csv.Writer
	digest := sha256.New()
	values := make([]*string, len(kept))
	targets := make([]any, len(kept))
	for i := range values {
		targets[i] = &values[i]
	}
	record := make([]string, len(kept))
	for rows.Next() {
		if sheet == nil {
			file, err := archive.CreateHeader(&zip.FileHeader{Name: entry.File, Method: zip.Deflate, Modified: time.Now().UTC()})
			if err != nil {
				return entry, err
			}
			both := io.MultiWriter(file, digest)
			if _, err := io.WriteString(both, csvcell.BOM); err != nil {
				return entry, err
			}
			sheet = csv.NewWriter(both)
			if err := sheet.Write(entry.Columns); err != nil {
				return entry, err
			}
		}
		if err := rows.Scan(targets...); err != nil {
			return entry, err
		}
		sealedRow := encrypted >= 0 && values[encrypted] != nil && *values[encrypted] == "true"
		for i, value := range values {
			record[i] = ""
			switch {
			case value == nil:
			case sealedRow && strings.HasPrefix(kept[i].Type, "json"):
				record[i] = removedSecret
			default:
				record[i] = csvcell.Safe(withoutSecrets(*value, kept[i].Type))
			}
		}
		if err := sheet.Write(record); err != nil {
			return entry, err
		}
		entry.Rows++
	}
	if err := rows.Err(); err != nil {
		return entry, err
	}
	if sheet != nil {
		sheet.Flush()
		if err := sheet.Error(); err != nil {
			return entry, err
		}
		entry.SHA256 = hex.EncodeToString(digest.Sum(nil))
	}
	return entry, nil
}

// copyFiles adds every uploaded file. One that went missing since the listing
// is named in the manifest instead of failing the copy; a store that cannot be
// read fails it.
func copyFiles(ctx context.Context, tenantID string, files storage.Storage, archive *zip.Writer, doc *manifest) error {
	for _, folder := range []struct{ key, name string }{
		{filesFolder(tenantID), "files"}, {storage.PrivateFolder(tenantID), "private-files"},
	} {
		if err := copyFolder(ctx, files, folder.key, folder.name, archive, doc); err != nil {
			return err
		}
	}
	return nil
}

func copyFolder(ctx context.Context, files storage.Storage, folder, called string, archive *zip.Writer, doc *manifest) error {
	stored, err := files.List(ctx, folder)
	if err != nil {
		return fmt.Errorf("list the uploaded files: %w", err)
	}
	sort.Slice(stored, func(i, j int) bool { return stored[i].Key < stored[j].Key })
	for _, object := range stored {
		name := path.Join(called, strings.TrimPrefix(object.Key, folder))
		written, err := copyFile(ctx, files, object.Key, name, archive)
		if storage.IsNotFound(err) {
			doc.Files.Missing = append(doc.Files.Missing, name)
			continue
		}
		if err != nil {
			return fmt.Errorf("copy an uploaded file: %w", err)
		}
		doc.Files.Count++
		doc.Files.Bytes += written
	}
	return nil
}

func copyFile(ctx context.Context, files storage.Storage, key, name string, archive *zip.Writer) (int64, error) {
	in, err := files.Download(ctx, key)
	if err != nil {
		return 0, err
	}
	defer func() { _ = in.Close() }()
	// Pictures and PDFs are compressed already.
	out, err := archive.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store, Modified: time.Now().UTC()})
	if err != nil {
		return 0, err
	}
	return io.Copy(out, in)
}

func writeEntry(archive *zip.Writer, name string, from io.Reader) error {
	out, err := archive.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Now().UTC()})
	if err != nil {
		return err
	}
	_, err = io.Copy(out, from)
	return err
}
