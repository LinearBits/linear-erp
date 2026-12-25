package seed

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/companycode"
)

// RefreshOptions steer RefreshTenantBundle.
type RefreshOptions struct {
	// TenantName and TenantCode, when set, replace the source's on the tenant row.
	TenantName string
	TenantCode string
	// Keep lists bundle-relative files left as they are.
	Keep []string
	// SourceWins updates every differing value of a kept row from the source,
	// empty ones included. Otherwise a row is updated only when the source row
	// is newer by updated_at, and an empty source value never erases one, so
	// rewrites the source never made (a later migration's backfill, a curated
	// fixture) survive.
	SourceWins bool
	DryRun     bool
	// Target, when set, is a database on the current schema: a new row that
	// leaves one of its required columns empty gets the column's default, or
	// is left out when the column has none, and a new row whose foreign key
	// names a row no profile loads is left out.
	Target RefreshTarget
	// Validate runs every profile's seed validation on the refreshed files
	// before any is written, and refuses the refresh when one fails.
	Validate bool
}

// RefreshTargetColumn is a column of the current schema.
type RefreshTargetColumn struct {
	NotNull bool
	Default string // the default expression, empty for none
}

// RefreshForeignKey is a single-column reference of the current schema (the
// tenant and company columns of a scoped key left out).
type RefreshForeignKey struct {
	Table    string
	Column   string
	RefTable string
}

// RefreshTarget describes the schema a refreshed bundle is seeded into.
type RefreshTarget interface {
	TargetColumns(ctx context.Context, table string) (map[string]RefreshTargetColumn, error)
	ForeignKeys(ctx context.Context) ([]RefreshForeignKey, error)
}

var refreshDefaultLiteral = regexp.MustCompile(`^'((?:[^']|'')*)'(?:::[a-z ]+)?$`)

// refreshDefaultValue is the JSON value of a literal column default.
func refreshDefaultValue(expr string) (any, bool) {
	expr = strings.TrimSpace(expr)
	if m := refreshDefaultLiteral.FindStringSubmatch(expr); m != nil {
		return strings.ReplaceAll(m[1], "''", "'"), true
	}
	switch expr {
	case "true":
		return true, true
	case "false":
		return false, true
	}
	if _, ok := new(big.Rat).SetString(expr); ok {
		return json.Number(expr), true
	}
	return nil, false
}

// fillRequired gives a new row's empty required columns their defaults; it
// is false when a required column has no literal default to take.
func fillRequired(row *refreshRow, required map[string]RefreshTargetColumn) bool {
	for _, k := range append([]string(nil), row.keys...) {
		col, ok := required[k]
		if !ok || !col.NotNull || row.values[k] != nil {
			continue
		}
		v, ok := refreshDefaultValue(col.Default)
		if !ok {
			return false
		}
		row.set(k, v)
	}
	return true
}

// RefreshFileResult is what a refresh did to one bundle file.
type RefreshFileResult struct {
	File     string
	Table    string
	Kept     int
	Updated  int
	Added    int
	Removed  int
	Retained int // rows the source no longer has (or soft-deleted), kept because other rows still reference them
	Unmapped int // source rows in the file's scope it cannot take
	Note     string
}

// RefreshScope selects the source rows of one bundle file.
type RefreshScope struct {
	Table     string
	Key       string
	TenantID  string
	CompanyID string // set for a company file
	// TenantLevel limits a tenant file to rows with no company, because the
	// same file also exists per company.
	TenantLevel bool
	HasTenant   bool
	HasCompany  bool
}

// RefreshSource reads the rows a refresh copies.
type RefreshSource interface {
	// TableColumns lists a table's columns, none when it does not exist.
	TableColumns(ctx context.Context, table string) ([]string, error)
	// ScopeRows returns the scope's rows, soft-deleted ones included (the
	// refresh drops those); for users, the accounts holding an active role
	// in the scope.
	ScopeRows(ctx context.Context, scope RefreshScope) ([]map[string]any, error)
}

// refreshBundleFile is one JSON file of a tenant bundle.
type refreshBundleFile struct {
	rel       string // relative to the bundle
	scopeRel  string // relative to its tenant or company scope
	companyID string
	table     string
}

// RefreshTenantBundle refreshes every JSON file of a shared tenant bundle
// (db/seed/data/tenants/<CODE>) from a source database by row key: kept rows
// are updated, the scope's new source rows are added with the file's
// columns, and rows the source no longer has or soft-deleted are removed.
// Credentials and session state are never copied, users become LinearBits
// member accounts without a password, and fixture accounts, accounts on
// domains the bundle has not reviewed and rows a profile already holds are
// left out. Files are rewritten in their own layout, only when they change.
func RefreshTenantBundle(ctx context.Context, source RefreshSource, bundleDir string, opts RefreshOptions) ([]RefreshFileResult, error) {
	bundleDir = filepath.Clean(bundleDir)
	if filepath.Base(filepath.Dir(bundleDir)) != SharedTenantsDir {
		return nil, fmt.Errorf("refresh: %s is not a tenant bundle under %s/", bundleDir, SharedTenantsDir)
	}
	dataRoot := filepath.Dir(filepath.Dir(bundleDir))
	tenants, err := readRefreshRows(filepath.Join(bundleDir, "tenant", "tenants.json"))
	if err != nil {
		return nil, fmt.Errorf("refresh: read the bundle tenant: %w", err)
	}
	if len(tenants) != 1 {
		return nil, fmt.Errorf("refresh: tenant/tenants.json must hold one tenant, has %d", len(tenants))
	}
	tenantID, _ := tenants[0]["id"].(string)
	companies, err := readRefreshRows(filepath.Join(bundleDir, "tenant", "companies.json"))
	if err != nil {
		return nil, fmt.Errorf("refresh: read the bundle companies: %w", err)
	}
	companyIDs := map[string]string{}
	for _, c := range companies {
		id, _ := c["id"].(string)
		companyIDs[companycode.Resolve(c)] = id
	}
	steps := map[string]string{}
	for _, step := range allSeedSteps() {
		steps[step.FileName] = step.TableName
	}
	catalog, err := loadRefreshCatalog(dataRoot, steps)
	if err != nil {
		return nil, fmt.Errorf("refresh: %w", err)
	}
	domains, listed, err := readBundleEmailDomains(bundleDir)
	if err != nil {
		return nil, fmt.Errorf("refresh: %w", err)
	}
	keep := map[string]bool{}
	for _, k := range opts.Keep {
		keep[filepath.ToSlash(filepath.Clean(k))] = true
	}

	var files []refreshBundleFile
	err = filepath.WalkDir(bundleDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".json" {
			return err
		}
		rel, _ := filepath.Rel(bundleDir, path)
		rel = filepath.ToSlash(rel)
		f := refreshBundleFile{rel: rel, scopeRel: rel}
		if parts := strings.SplitN(rel, "/", 3); parts[0] == "companies" && len(parts) == 3 {
			id, ok := companyIDs[parts[1]]
			if !ok {
				return fmt.Errorf("refresh: companies/%s has no company in tenant/companies.json", parts[1])
			}
			f.companyID, f.scopeRel = id, parts[2]
		}
		f.table = refreshTableFor(f.scopeRel, steps)
		files = append(files, f)
		return nil
	})
	if err != nil {
		return nil, err
	}
	companyFiles := map[string]bool{}
	for _, f := range files {
		if f.companyID != "" {
			companyFiles[f.scopeRel] = true
		}
	}

	docs := make([]*refreshDoc, len(files))
	columns := map[string][]string{}
	heldIn := map[int]map[string]bool{} // file index -> its row keys
	for i, f := range files {
		data, err := os.ReadFile(filepath.Join(bundleDir, filepath.FromSlash(f.rel))) // #nosec G304 -- bundle file
		if err != nil {
			return nil, err
		}
		if docs[i], err = parseRefreshDoc(data); err != nil {
			return nil, fmt.Errorf("refresh: %s: %w", f.rel, err)
		}
		seen := map[string]bool{}
		for _, k := range columns[f.scopeRel] {
			seen[k] = true
		}
		for _, row := range docs[i].rows {
			for _, k := range row.keys {
				if !seen[k] {
					seen[k] = true
					columns[f.scopeRel] = append(columns[f.scopeRel], k)
				}
			}
		}
		if f.table != "" {
			key := refreshPolicyFor(f.table, opts).key
			heldIn[i] = map[string]bool{}
			for _, row := range docs[i].rows {
				heldIn[i][refreshKeyString(row.values[key])] = true
			}
		}
	}
	var fks map[string][]RefreshForeignKey
	if opts.Target != nil {
		list, err := opts.Target.ForeignKeys(ctx)
		if err != nil {
			return nil, fmt.Errorf("refresh: target references: %w", err)
		}
		fks = map[string][]RefreshForeignKey{}
		for _, fk := range list {
			fks[fk.Table] = append(fks[fk.Table], fk)
		}
	}

	known := map[string]bool{tenantID: true}
	for _, id := range companyIDs {
		known[id] = true
	}
	var merged []*mergedRefreshFile
	results := make([]RefreshFileResult, 0, len(files))
	resultIndex := map[*mergedRefreshFile]int{}
	for i, f := range files {
		doc := docs[i]
		result := RefreshFileResult{File: f.rel, Table: f.table, Kept: len(doc.rows)}
		policy := refreshPolicyFor(f.table, opts)
		for _, row := range doc.rows {
			known[refreshKeyString(row.values[policy.key])] = true
		}
		note := ""
		switch {
		case keep[f.rel]:
			note = "kept as is (--keep)"
		case refreshSeedOwnedReason(f.scopeRel) != "":
			note = "seed-owned: " + refreshSeedOwnedReason(f.scopeRel)
		case f.table == "":
			note = "no seed step reads it"
		}
		if note != "" {
			result.Note = note
			results = append(results, result)
			continue
		}
		cols, err := source.TableColumns(ctx, f.table)
		if err != nil {
			return nil, fmt.Errorf("refresh: %s: %w", f.rel, err)
		}
		if len(cols) == 0 {
			result.Note = "table not in the source"
			results = append(results, result)
			continue
		}
		hasCol := map[string]bool{}
		for _, c := range cols {
			hasCol[c] = true
		}
		scope := RefreshScope{
			Table: f.table, Key: policy.key, TenantID: tenantID, CompanyID: f.companyID,
			HasTenant: hasCol["tenant_id"], HasCompany: hasCol["company_id"],
		}
		scope.TenantLevel = f.companyID == "" && scope.HasCompany && companyFiles[f.scopeRel]
		if f.companyID != "" && !scope.HasCompany && f.table != "workspace_members" {
			result.Note = "company file of a table without company_id"
			results = append(results, result)
			continue
		}
		rows, err := source.ScopeRows(ctx, scope)
		if err != nil {
			return nil, fmt.Errorf("refresh: %s: %w", f.rel, err)
		}
		// A table several files feed (a user in two companies, stub and
		// catalog gift cards) gets a new row only where no file holds it.
		policy.excludeAdd = map[string]bool{}
		for j, keys := range heldIn {
			if j == i || files[j].table != f.table {
				continue
			}
			for k := range keys {
				policy.excludeAdd[k] = true
			}
		}
		var taken []map[string]any
		softDeleted := map[string]any{}
		for _, row := range rows {
			normalizeRefreshNumbers(row)
			scrubRefreshValue(row)
			key := refreshKeyString(row[policy.key])
			known[key] = true
			if !isEmptyRefreshValue(row["deleted_at"]) {
				softDeleted[key] = row["deleted_at"]
				continue
			}
			if catalog.keys[f.scopeRel][key] {
				result.Unmapped++
				continue
			}
			if f.table == "workspace_members" && !isBundleAccountEmail(strVal(row["email"]), domains, listed) {
				result.Unmapped++
				continue
			}
			if f.table == "tenant_modules" {
				code, _ := row["module_code"].(string)
				id, ok := catalog.modules[code]
				if !ok {
					result.Unmapped++
					continue
				}
				row["module_id"] = id
			}
			taken = append(taken, row)
		}
		if len(doc.rows) > 0 && len(rows) > 0 && !refreshKeysOverlap(doc, rows, policy.key) {
			result.Unmapped = len(rows)
			result.Note = "no shared row keys: the source rows are another lineage"
			results = append(results, result)
			continue
		}
		if len(columns[f.scopeRel]) == 0 && len(taken) > 0 {
			result.Unmapped += len(taken)
			result.Note = "no column set to map new rows into"
			results = append(results, result)
			continue
		}
		if opts.Target != nil {
			if policy.required, err = opts.Target.TargetColumns(ctx, f.table); err != nil {
				return nil, fmt.Errorf("refresh: %s: target: %w", f.rel, err)
			}
		}
		m := mergeRefreshRows(doc, columns[f.scopeRel], taken, softDeleted, policy)
		m.companyID = f.companyID
		m.result.File, m.result.Table = f.rel, f.table
		m.result.Unmapped += result.Unmapped
		resultIndex[m] = len(results)
		results = append(results, m.result)
		merged = append(merged, m)
	}
	static := refreshHeld{keys: map[string]bool{}, byTable: map[string]map[string]bool{}}
	for k := range catalog.held.keys {
		static.keys[k] = true
	}
	for table, keys := range catalog.held.byTable {
		for k := range keys {
			static.add(table, k)
		}
	}
	static.add("tenants", tenantID)
	for _, id := range companyIDs {
		static.add("companies", id)
	}
	staticRefs := map[string]int{}
	mergedDocs := map[*refreshDoc]bool{}
	for _, m := range merged {
		mergedDocs[m.doc] = true
	}
	for i, doc := range docs {
		if mergedDocs[doc] {
			continue
		}
		key := refreshPolicyFor(files[i].table, opts).key
		for _, row := range doc.rows {
			static.add(files[i].table, refreshKeyString(row.values[key]))
			refreshReferences(map[string]any(row.values), false, staticRefs)
		}
	}
	closeRefreshReferences(merged, known, static, staticRefs, fks)
	outputs := map[string][]byte{}
	for _, m := range merged {
		results[resultIndex[m]] = m.result
		if out := m.doc.render(); !bytes.Equal(out, m.doc.original) {
			outputs[m.result.File] = out
		}
	}
	if opts.Validate {
		if err := validateRefreshedBundle(bundleDir, outputs); err != nil {
			return results, err
		}
	}
	if opts.DryRun {
		return results, nil
	}
	for _, rel := range sortedKeys(outputs) {
		path := filepath.Join(bundleDir, filepath.FromSlash(rel))
		if err := os.WriteFile(path, outputs[rel], 0o644); err != nil { // #nosec G306 -- seed fixture
			return nil, err
		}
	}
	return results, nil
}
