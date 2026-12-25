package seed

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"
)

// refreshSecretSuffixes end the normalized name (lowercase letters and
// digits) of a credential or session value: a refresh never copies one, at
// any depth, and blanks it in rows it keeps.
var refreshSecretSuffixes = []string{
	"password", "passwd", "passphrase", "passwordhash", "pinhash", "pincode",
	"secret", "secretkey", "token", "apikey", "accesskey", "privatekey", "signingkey",
	"credential", "credentials", "currentsession", "totpseed", "otpsecret",
}

// refreshScrubBlank are blanked credential columns that cannot be null.
var refreshScrubBlank = map[string]any{"secret": ""}

// refreshKeyValueColumns are settings rows that name their value: the value
// of a credential setting, or of an encrypted one, is blanked.
var refreshKeyValueColumns = [][2]string{{"setting_key", "setting_value"}, {"key", "value"}, {"config_key", "config_value"}}

func normalizeRefreshKey(key string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(key) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// isSecretRefreshKey matches credential names in any case or format:
// smtp_password, apiKey, clientSecret, access-token.
func isSecretRefreshKey(key string) bool {
	k := normalizeRefreshKey(key)
	for _, suffix := range refreshSecretSuffixes {
		if strings.HasSuffix(k, suffix) {
			return true
		}
	}
	return false
}

// refreshSeedOwned are files the seed writes itself rather than captures: a
// refresh leaves them as they are. Every stub/ file is also seed-owned: the
// logic seed pack generates them as development-only plugin rows.
var refreshSeedOwned = map[string]string{
	"ops/decision_tables.json":  "logic seed pack rules, published only for logic catalog keys",
	"pos/sales.json":            "POS ledger the seed reconciles (tenders, drawer refunds, session closes)",
	"pos/payments.json":         "POS ledger the seed reconciles (tenders, drawer refunds, session closes)",
	"pos/cash_movements.json":   "POS ledger the seed reconciles (tenders, drawer refunds, session closes)",
	"pos/returns.json":          "POS ledger the seed reconciles (tenders, drawer refunds, session closes)",
	"pos/cashier_sessions.json": "POS ledger the seed reconciles (tenders, drawer refunds, session closes)",
}

func refreshSeedOwnedReason(scopeRel string) string {
	if reason := refreshSeedOwned[scopeRel]; reason != "" {
		return reason
	}
	if strings.HasPrefix(scopeRel, "stub/") {
		return "logic seed pack stub (development only)"
	}
	return ""
}

// refreshPreserved are columns the seed keeps consistent with other files:
// a refresh never changes them on a kept row.
var refreshPreserved = map[string]map[string]bool{
	// An account's employee and default company agree (validateUserEmployeeLinks).
	"workspace_members": {"employee_id": true, "default_company_id": true},
	// A barcode belongs to one product or variant (product_barcodes): the seed
	// keeps a product's barcode on its variant.
	"products": {"barcode": true},
	// Loyalty totals follow the loyalty ledgers the bundle holds; balances are
	// recomputed from open items at seed time.
	"customers": {"loyalty_points": true, "total_points_earned": true, "total_points_redeemed": true, "account_balance": true},
	"vendors":   {"current_balance": true},
}

// refreshPreservedEverywhere are columns no kept row takes from the source:
// amounts are kept in the company base currency, which the seed writes.
var refreshPreservedEverywhere = []string{"currency"}

// refreshNeverRetained are access grants: a row the source no longer grants
// is removed even while other rows reference it.
var refreshNeverRetained = map[string]bool{"workspace_members": true, "user_roles": true}

// refreshLifecycleColumns take a newer source row's empty value too: it
// restores a deleted or archived row.
var refreshLifecycleColumns = map[string]bool{"deleted_at": true, "archived_at": true, "archived_by_id": true, "archive_reason": true}

// refreshPolicy is how one file's rows map to source rows.
type refreshPolicy struct {
	key         string
	aliases     map[string]string // file key -> source column
	drop        map[string]bool
	set         map[string]any
	preserve    map[string]bool
	updatedAt   string
	sourceWins  bool
	required    map[string]RefreshTargetColumn
	neverRetain bool
	excludeAdd  map[string]bool // keys another bundle file of the same table holds
}

func (p refreshPolicy) column(key string) string {
	if c, ok := p.aliases[key]; ok {
		return c
	}
	return key
}

func refreshPolicyFor(table string, opts RefreshOptions) refreshPolicy {
	p := refreshPolicy{
		key: "id", updatedAt: "updated_at", preserve: map[string]bool{},
		sourceWins: opts.SourceWins, neverRetain: refreshNeverRetained[table],
	}
	for k := range refreshPreserved[table] {
		p.preserve[k] = true
	}
	for _, k := range refreshPreservedEverywhere {
		p.preserve[k] = true
	}
	switch table {
	case "gift_card_pins":
		p.key = "gift_card_id"
	case "workspace_members":
		p.aliases = map[string]string{"created_date": "created_at", "updated_date": "updated_at"}
		p.updatedAt = "updated_date"
		p.drop = map[string]bool{"password": true, "seed_role": true}
		p.set = map[string]any{"linearbits_member": true}
	case "tenants":
		p.set = map[string]any{}
		if opts.TenantName != "" {
			p.set["name"] = opts.TenantName
		}
		if opts.TenantCode != "" {
			p.set["code"] = opts.TenantCode
		}
	}
	return p
}

// scrubRefreshValue blanks credentials nested in a JSON value.
func scrubRefreshValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			if isSecretRefreshKey(k) {
				if e != nil {
					x[k] = nil
				}
				continue
			}
			x[k] = scrubRefreshValue(e)
		}
	case []any:
		for i, e := range x {
			x[i] = scrubRefreshValue(e)
		}
	}
	return v
}

// finishRefreshRow applies what every written row gets: dropped and forced
// keys, and blanked credentials.
func finishRefreshRow(row *refreshRow, p refreshPolicy) {
	for k := range p.drop {
		row.remove(k)
	}
	for _, k := range sortedKeys(p.set) {
		if !row.has(k) || !refreshValuesEqual(row.values[k], p.set[k]) {
			row.set(k, p.set[k])
		}
	}
	for _, k := range append([]string(nil), row.keys...) {
		v := row.values[k]
		if isSecretRefreshKey(k) {
			blank := refreshScrubBlank[k]
			if !refreshValuesEqual(v, blank) {
				row.set(k, blank)
			}
			continue
		}
		switch v.(type) {
		case map[string]any, []any:
			before, _ := json.Marshal(v)
			after, _ := json.Marshal(scrubRefreshValue(v))
			if !bytes.Equal(before, after) {
				row.set(k, v)
			}
		}
	}
	encrypted, _ := row.values["is_encrypted"].(bool)
	for _, kv := range refreshKeyValueColumns {
		name, _ := row.values[kv[0]].(string)
		if !row.has(kv[1]) || row.values[kv[1]] == nil || (!encrypted && !isSecretRefreshKey(name)) {
			continue
		}
		row.set(kv[1], nil)
	}
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// sourceIsNewer is true when the source row's version is later than the file's.
func sourceIsNewer(fileValue, sourceValue any) bool {
	fs, _ := fileValue.(string)
	ss, _ := sourceValue.(string)
	ft, okf := parseRefreshTime(fs)
	st, oks := parseRefreshTime(ss)
	return okf && oks && st.After(ft)
}

// updateRefreshRow copies the source's differing values into a kept row. An
// empty source value replaces the file's only under SourceWins or for a
// lifecycle column (a restore), and a row whose only difference is its
// updated_at (a seed follow-up touched it) is left alone.
func updateRefreshRow(row *refreshRow, src map[string]any, p refreshPolicy) {
	if !p.sourceWins && !sourceIsNewer(row.values[p.updatedAt], src[p.column(p.updatedAt)]) {
		return
	}
	pending := map[string]any{}
	for _, k := range row.keys {
		if k == p.key || p.preserve[k] || p.drop[k] {
			continue
		}
		sv, ok := src[p.column(k)]
		if !ok || refreshValuesEqual(row.values[k], sv) {
			continue
		}
		if isEmptyRefreshValue(sv) && !p.sourceWins && !refreshLifecycleColumns[k] {
			continue
		}
		pending[k] = sv
	}
	if _, stamp := pending[p.updatedAt]; stamp && len(pending) == 1 {
		return
	}
	for _, k := range append([]string(nil), row.keys...) {
		if v, ok := pending[k]; ok {
			row.set(k, v)
		}
	}
}

// mergedRefreshFile is one file's refresh before it is written.
type mergedRefreshFile struct {
	result    RefreshFileResult
	companyID string // the company scope, empty for a tenant file
	doc       *refreshDoc
	policy    refreshPolicy
	removed   []removedRefreshRow
	added     map[*refreshRow]bool
	original  map[*refreshRow]map[string][]byte // kept rows' values before the update
	sources   map[*refreshRow]map[string]any    // kept rows' source rows
}

type removedRefreshRow struct {
	row       *refreshRow
	index     int
	deletedAt any // the source's deleted_at when it soft-deleted the row
}

// mergeRefreshRows refreshes doc from the source rows of its scope: rows
// matched by key are kept and updated, source rows the file lacks are added
// with the file's columns, and file rows the source lacks or soft-deleted
// are removed.
func mergeRefreshRows(doc *refreshDoc, columns []string, source []map[string]any, softDeleted map[string]any, p refreshPolicy) *mergedRefreshFile {
	m := &mergedRefreshFile{
		doc: doc, policy: p, added: map[*refreshRow]bool{},
		original: map[*refreshRow]map[string][]byte{}, sources: map[*refreshRow]map[string]any{},
	}
	bySource := make(map[string]map[string]any, len(source))
	for _, src := range source {
		bySource[refreshKeyString(src[p.key])] = src
	}
	sorted := sort.SliceIsSorted(doc.rows, func(i, j int) bool {
		return refreshKeyString(doc.rows[i].values[p.key]) < refreshKeyString(doc.rows[j].values[p.key])
	})
	var template *refreshRow
	if len(doc.rows) > 0 {
		template = doc.rows[0]
	}
	inFile := map[string]bool{}
	kept := make([]*refreshRow, 0, len(doc.rows))
	for i, row := range doc.rows {
		key := refreshKeyString(row.values[p.key])
		inFile[key] = true
		src, ok := bySource[key]
		if !ok {
			m.removed = append(m.removed, removedRefreshRow{row: row, index: i, deletedAt: softDeleted[key]})
			m.result.Removed++
			continue
		}
		before := make(map[string][]byte, len(row.rawVals))
		for k, v := range row.rawVals {
			before[k] = v
		}
		m.original[row] = before
		m.sources[row] = src
		updateRefreshRow(row, src, p)
		finishRefreshRow(row, p)
		if row.changed {
			m.result.Updated++
		} else {
			m.result.Kept++
		}
		kept = append(kept, row)
	}
	for _, src := range source {
		key := refreshKeyString(src[p.key])
		if inFile[key] || p.excludeAdd[key] {
			continue
		}
		row := newRefreshRow(template)
		for _, k := range columns {
			if p.drop[k] {
				continue
			}
			if v, ok := src[p.column(k)]; ok {
				row.set(k, v)
			}
		}
		finishRefreshRow(row, p)
		if !fillRequired(row, p.required) {
			m.result.Unmapped++
			continue
		}
		m.added[row] = true
		m.result.Added++
		kept = append(kept, row)
	}
	if sorted {
		sort.SliceStable(kept, func(i, j int) bool {
			return refreshKeyString(kept[i].values[p.key]) < refreshKeyString(kept[j].values[p.key])
		})
	}
	doc.rows = kept
	return m
}

// refreshReferences collects every value held under a key ending in _id, at
// any depth of a row.
func refreshReferences(v any, under bool, into map[string]int) {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			refreshReferences(e, strings.HasSuffix(k, "_id") || strings.HasSuffix(k, "_ids"), into)
		}
	case []any:
		for _, e := range x {
			refreshReferences(e, under, into)
		}
	case string:
		if under && x != "" {
			into[x]++
		}
	}
}

// refreshHeld is what the refreshed bundle and everything else the profiles
// load hold: row keys, and row keys per table.
type refreshHeld struct {
	keys    map[string]bool
	byTable map[string]map[string]bool
}

func (h refreshHeld) add(table, key string) {
	h.keys[key] = true
	if table == "" {
		return
	}
	if h.byTable[table] == nil {
		h.byTable[table] = map[string]bool{}
	}
	h.byTable[table][key] = true
}

// closeRefreshReferences keeps a refreshed bundle whole: a kept row's
// reference to a row the source dropped takes the source's value when the
// bundle holds that one, a dropped row stays while another row still
// references it (soft-deleted when the source soft-deleted it, and never for
// an access grant), an added row that references a row nothing holds is left
// out, and an updated reference to such a row keeps the file's value.
// static is what the refresh leaves alone; fks, when known, are the target
// schema's references per table.
func closeRefreshReferences(files []*mergedRefreshFile, known map[string]bool, static refreshHeld, staticRefs map[string]int, fks map[string][]RefreshForeignKey) {
	for changed := true; changed; {
		changed = false
		held := refreshHeld{keys: map[string]bool{}, byTable: map[string]map[string]bool{}}
		for k := range static.keys {
			held.keys[k] = true
		}
		for table, keys := range static.byTable {
			for k := range keys {
				held.add(table, k)
			}
		}
		heldBy := map[string]string{}
		refs := make(map[string]int, len(staticRefs))
		for k, n := range staticRefs {
			refs[k] = n
		}
		for _, f := range files {
			for _, row := range f.doc.rows {
				key := refreshKeyString(row.values[f.policy.key])
				held.add(f.result.Table, key)
				heldBy[key] = f.companyID
				refreshReferences(map[string]any(row.values), false, refs)
			}
		}
		dangling := func(v any) bool {
			s, ok := v.(string)
			return ok && s != "" && known[s] && !held.keys[s]
		}
		missingParent := func(table, column string, v any) bool {
			s, ok := v.(string)
			if !ok || s == "" {
				return false
			}
			for _, fk := range fks[table] {
				if fk.Column != column {
					continue
				}
				if parents, managed := held.byTable[fk.RefTable]; managed && !parents[s] {
					return true
				}
			}
			return false
		}
		rowBroken := func(table string, row *refreshRow) bool {
			for _, k := range row.keys {
				if (strings.HasSuffix(k, "_id") && dangling(row.values[k])) || missingParent(table, k, row.values[k]) {
					return true
				}
			}
			return false
		}
		for _, f := range files {
			for row, src := range f.sources {
				for _, k := range row.keys {
					if !strings.HasSuffix(k, "_id") || f.policy.preserve[k] || !dangling(row.values[k]) {
						continue
					}
					sv, ok := src[f.policy.column(k)].(string)
					if !ok || sv == "" || !held.keys[sv] || refreshValuesEqual(row.values[k], sv) {
						continue
					}
					if owner, merged := heldBy[sv]; merged && owner != "" && owner != f.companyID {
						continue
					}
					if !row.changed {
						f.result.Kept--
						f.result.Updated++
					}
					refs[refreshKeyString(row.values[k])]--
					row.set(k, sv)
					changed = true
				}
			}
		}
		for _, f := range files {
			var stillRemoved []removedRefreshRow
			for _, r := range f.removed {
				soft := r.deletedAt != nil
				if f.policy.neverRetain || refs[refreshKeyString(r.row.values[f.policy.key])] == 0 || (soft && !r.row.has("deleted_at")) {
					stillRemoved = append(stillRemoved, r)
					continue
				}
				f.restore(r)
				if soft {
					r.row.set("deleted_at", r.deletedAt)
				}
				changed = true
			}
			f.removed = stillRemoved
			rows := f.doc.rows[:0]
			for _, row := range f.doc.rows {
				if f.added[row] && rowBroken(f.result.Table, row) {
					delete(f.added, row)
					f.result.Added--
					f.result.Unmapped++
					changed = true
					continue
				}
				if before, ok := f.original[row]; ok && row.changed {
					for _, k := range row.keys {
						if before[k] == nil {
							continue
						}
						if (strings.HasSuffix(k, "_id") && dangling(row.values[k])) || missingParent(f.result.Table, k, row.values[k]) {
							row.rawVals[k] = before[k]
							row.values[k], _ = decodeRefreshValue(before[k])
							changed = true
						}
					}
				}
				rows = append(rows, row)
			}
			f.doc.rows = rows
		}
	}
}

func (f *mergedRefreshFile) restore(r removedRefreshRow) {
	index := r.index
	if index > len(f.doc.rows) {
		index = len(f.doc.rows)
	}
	f.doc.rows = append(f.doc.rows[:index], append([]*refreshRow{r.row}, f.doc.rows[index:]...)...)
	f.result.Removed--
	f.result.Retained++
}
