package personaldata

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/pkg/csvcell"
	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/signedlink"
	"github.com/LinearBits/linear-erp/internal/platform/storage"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/workspacedata"
)

// PublicCopiesPath is where a person's copy is downloaded, relative to the API
// origin.
const PublicCopiesPath = "/api/v1/public/system/privacy-copies/"

// Readable tells whether the caller may read columns of a record type, the
// fields the company added among them (custom_fields.<key>). A role
// that hides pay or bank details cannot take a copy that holds them.
type Readable func(ctx context.Context, entity string, columns []string) bool

// CopyLink answers a request for a copy with a link that starts its download.
// Each link is recorded: the copy holds everything about the person.
func (s *Service) CopyLink(ctx context.Context, id string, readable Readable) (link string, until time.Time, err error) {
	if !s.links.Ready() {
		return "", until, apperr.ServiceUnavailable("this server has no signing key for downloads")
	}
	scope := tenant.FromContext(ctx)
	err = s.tx.WithTx(ctx, func(ctx context.Context, _ dbpkg.Tx) error {
		request, err := s.load(ctx, id, true)
		if err != nil {
			return err
		}
		if request.Kind != KindExport {
			return apperr.Validation("this request asks for erasure, not for a copy")
		}
		if request.Status == statusRefused {
			return errDecided
		}
		list, err := tables(ctx, s.querier(ctx), request.PersonKind)
		if err != nil {
			return err
		}
		if _, erased, err := s.person(ctx, list, request.PersonID, false); err != nil {
			return err
		} else if erased {
			return apperr.Conflict("this person's details were erased; there is nothing left to copy")
		}
		entities := workspacedata.EntityNames()
		for _, t := range list {
			entity := entities[t.Table]
			if t.OnlyNamed || entity == "" {
				continue
			}
			columns := make([]string, 0, len(t.columns))
			for _, c := range copiedColumns(t) {
				columns = append(columns, c.Name)
			}
			if slices.Contains(columns, customfields.Column) {
				added, err := customfields.Load(ctx, s.querier(ctx), entity)
				if err != nil {
					return err
				}
				for _, field := range added {
					columns = append(columns, field.Name())
				}
			}
			if !readable(ctx, entity, columns) {
				return apperr.Forbidden("your role does not show you everything about this person, so you cannot take their copy; ask the workspace owner")
			}
		}
		if request.Status == statusOpen {
			if _, err := s.querier(ctx).Exec(ctx, `
				UPDATE privacy_requests SET status = 'completed', decided_by_id = $3, decided_at = $4, updated_at = now()
				 WHERE tenant_id = $1 AND id = $2`, scope.TenantID, id, scope.UserID, s.now()); err != nil {
				return err
			}
			if err := announceDecided(ctx, request, statusCompleted); err != nil {
				return err
			}
		}
		until = s.now().Add(signedlink.Lifetime)
		link = PublicCopiesPath + url.PathEscape(scope.TenantID) + "/" + url.PathEscape(scope.CompanyID) + "/" + url.PathEscape(id) +
			"?" + s.links.Query(copySubject(scope.TenantID, scope.CompanyID, id), until)
		return s.audit(ctx, "PrivacyRequest", id, "copy", map[string]any{"person_kind": request.PersonKind, "person_id": request.PersonID})
	})
	return link, until, err
}

func copySubject(tenantID, companyID, id string) string {
	return strings.Join([]string{tenantID, companyID, id}, "\n")
}

// OpenCopy checks a download link and returns the scope it was signed for with
// the file's name.
func (s *Service) OpenCopy(ctx context.Context, tenantID, companyID, id, expires, sig string) (context.Context, Request, string, error) {
	if !s.links.Valid(copySubject(tenantID, companyID, id), expires, sig, s.now()) {
		return ctx, Request{}, "", apperr.Forbidden("this download link has expired; open the request and download again")
	}
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	request, err := s.load(ctx, id, false)
	if err != nil {
		return ctx, request, "", err
	}
	return ctx, request, "personal-data-" + string(request.PersonKind) + "-" + s.now().UTC().Format(time.DateOnly) + ".zip", nil
}

// bookkeeping are columns every table has that say nothing about the person.
var bookkeeping = map[string]bool{
	"tenant_id": true, "company_id": true, "raw_payload": true, "version": true, "is_sample": true, "is_system": true,
	"created_by": true, "created_by_id": true, "updated_by": true, "updated_by_id": true, "archived_by_id": true, "archive_reason": true,
	"voided_by_id": true, "deleted_at": true, "idempotency_key": true, "request_hash": true, "external_source": true, "dedupe_key": true,
	"anonymized_at": true, "search_vector": true,
}

// businessFigure matches what a sale cost the business, which is not the
// person's data.
var businessFigure = regexp.MustCompile(`(^|_)(cost|costs|profit|margin)(_|$)`)

func isBusinessFigure(name string) bool { return businessFigure.MatchString(name) }

// copiedColumns are the columns of a table that go into the person's copy.
func copiedColumns(t personalTable) []column {
	others := map[string]bool{}
	for _, kind := range Kinds {
		if kind == t.Of {
			continue
		}
		for _, o := range declared(kind) {
			if o.Table != t.Table {
				continue
			}
			for _, name := range o.PersonalColumns() {
				others[name] = true
			}
		}
	}
	own := t.PersonalColumns()
	var out []column
	for _, c := range t.columns {
		if bookkeeping[c.Name] || workspacedata.IsSecretColumn(c.Name) || slices.Contains(t.Internal, c.Name) ||
			isBusinessFigure(c.Name) || (others[c.Name] && !slices.Contains(own, c.Name)) {
			continue
		}
		out = append(out, c)
	}
	return out
}

const copyReadme = `This is a copy of the personal data %s keeps about you.

%s
The files open in Excel, Google Sheets or Numbers. files/ holds the pictures
and documents that are stored with your record.

Passwords and PINs are never shown to anyone and are not in here.
`

// WriteCopy writes the person's ZIP. It reads in one transaction, so the files
// agree with each other.
func (s *Service) WriteCopy(ctx context.Context, request Request, out io.Writer) error {
	tx, err := s.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if _, err := tx.Exec(ctx, `SET LOCAL statement_timeout = '5min'`); err != nil {
		return err
	}
	ctx = dbpkg.ContextWithTx(ctx, tx)
	list, err := tables(ctx, tx, request.PersonKind)
	if err != nil {
		return err
	}
	if _, erased, err := s.person(ctx, list, request.PersonID, false); err != nil {
		return err
	} else if erased {
		return apperr.Conflict("this person's details were erased; there is nothing left to copy")
	}
	accounts, err := s.accounts(ctx, list, request.PersonID)
	if err != nil {
		return err
	}
	archive := zip.NewWriter(out)
	var contents strings.Builder
	var files []string
	used := map[string]int{}
	for _, t := range list {
		if t.OnlyNamed {
			continue
		}
		name := fileName(t.Label)
		if used[name]++; used[name] > 1 {
			name = fmt.Sprintf("%s-%d", name, used[name])
		}
		n, err := s.copyTable(ctx, tx, t, request.PersonID, accounts, name+".csv", archive)
		if err != nil {
			return fmt.Errorf("copy %s: %w", t.Table, err)
		}
		if n == 0 {
			continue
		}
		fmt.Fprintf(&contents, "%-46s %d\n", name+".csv", n)
		if len(t.Files)+len(t.StorageKeys) > 0 {
			ids, err := s.ids(ctx, t, request.PersonID, accounts, "", 0)
			if err != nil {
				return err
			}
			found, err := s.storedFiles(ctx, t, ids)
			if err != nil {
				return err
			}
			files = append(files, found...)
		}
	}
	if err := s.copyFiles(ctx, slices.Compact(slices.Sorted(slices.Values(files))), archive); err != nil {
		return err
	}
	readme, err := archive.CreateHeader(&zip.FileHeader{Name: "README.txt", Method: zip.Deflate, Modified: s.now().UTC()})
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(readme, copyReadme, s.companyName(ctx), contents.String()); err != nil {
		return err
	}
	return archive.Close()
}

func (s *Service) companyName(ctx context.Context) string {
	scope := tenant.FromContext(ctx)
	var name string
	if err := s.querier(ctx).QueryRow(ctx, `SELECT name FROM companies WHERE tenant_id = $1 AND id = $2`, scope.TenantID, scope.CompanyID).Scan(&name); err != nil || name == "" {
		return "this business"
	}
	return name
}

func fileName(label string) string {
	return strings.Trim(regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(strings.ToLower(label), "-"), "-")
}

func (s *Service) copyTable(ctx context.Context, tx pgx.Tx, t personalTable, personID string, accounts []string, name string, archive *zip.Writer) (int, error) {
	columns := copiedColumns(t)
	selected := make([]string, 0, len(columns))
	header := make([]string, 0, len(columns))
	for _, c := range columns {
		selected = append(selected, "t."+pgx.Identifier{c.Name}.Sanitize()+"::text")
		header = append(header, c.Name)
	}
	rows, err := tx.Query(ctx, "SELECT "+strings.Join(selected, ", ")+" "+t.from(), scope(ctx), personID, accounts, companyScope(ctx))
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	values := make([]*string, len(columns))
	targets := make([]any, len(columns))
	for i := range values {
		targets[i] = &values[i]
	}
	record := make([]string, len(columns))
	var sheet *csv.Writer
	n := 0
	for rows.Next() {
		if sheet == nil {
			file, err := archive.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: s.now().UTC()})
			if err != nil {
				return n, err
			}
			if _, err := io.WriteString(file, csvcell.BOM); err != nil {
				return n, err
			}
			sheet = csv.NewWriter(file)
			if err := sheet.Write(header); err != nil {
				return n, err
			}
		}
		if err := rows.Scan(targets...); err != nil {
			return n, err
		}
		for i, value := range values {
			record[i] = ""
			if value != nil {
				record[i] = csvcell.Safe(withoutFigures(workspacedata.WithoutSecrets(*value, columns[i].Type), columns[i].Type))
			}
		}
		if err := sheet.Write(record); err != nil {
			return n, err
		}
		n++
	}
	if err := rows.Err(); err != nil {
		return n, err
	}
	if sheet == nil {
		return 0, nil
	}
	sheet.Flush()
	return n, sheet.Error()
}

// withoutFigures takes the business's cost and profit out of the lines a sale
// or an invoice keeps as JSON.
func withoutFigures(value, columnType string) string {
	if columnType != "jsonb" || !businessFigureKey.MatchString(value) {
		return value
	}
	dec := json.NewDecoder(strings.NewReader(value))
	dec.UseNumber()
	var doc any
	if dec.Decode(&doc) != nil {
		return ""
	}
	dropFigures(doc)
	clean, err := json.Marshal(doc)
	if err != nil {
		return ""
	}
	return string(clean)
}

var businessFigureKey = regexp.MustCompile(`cost|profit|margin`)

func dropFigures(doc any) {
	switch v := doc.(type) {
	case map[string]any:
		for key, child := range v {
			if isBusinessFigure(strings.ToLower(key)) {
				delete(v, key)
				continue
			}
			dropFigures(child)
		}
	case []any:
		for _, child := range v {
			dropFigures(child)
		}
	}
}

func zipAttachmentName(key string, used map[string]bool) string {
	base := path.Base(key)
	name := "files/" + base
	if !used[name] {
		used[name] = true
		return name
	}
	sum := sha256.Sum256([]byte(key))
	prefix := hex.EncodeToString(sum[:4])
	name = fmt.Sprintf("files/%s_%s", prefix, base)
	for n := 2; used[name]; n++ {
		name = fmt.Sprintf("files/%s_%d_%s", prefix, n, base)
	}
	used[name] = true
	return name
}

func (s *Service) copyFiles(ctx context.Context, keys []string, archive *zip.Writer) error {
	if len(keys) == 0 {
		return nil
	}
	files, err := s.storage()
	if err != nil {
		return err
	}
	used := make(map[string]bool, len(keys))
	for _, key := range keys {
		in, err := files.Download(ctx, key)
		if storage.IsNotFound(err) {
			continue
		}
		if err != nil {
			return fmt.Errorf("copy a stored file: %w", err)
		}
		out, err := archive.CreateHeader(&zip.FileHeader{Name: zipAttachmentName(key, used), Method: zip.Store, Modified: s.now().UTC()})
		if err == nil {
			_, err = io.Copy(out, in)
		}
		if err = errors.Join(err, in.Close()); err != nil {
			return err
		}
	}
	return nil
}
