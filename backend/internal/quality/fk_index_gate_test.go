package quality

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/testutil/schemasql"
)

var (
	createIndexRe = regexp.MustCompile(`(?is)CREATE\s+(?:UNIQUE\s+)?INDEX\s+(?:CONCURRENTLY\s+)?(?:IF\s+NOT\s+EXISTS\s+)?(\S+)\s+ON\s+(?:ONLY\s+)?(\S+)\s*(?:USING\s+\w+\s*)?\(([^;]*?)\)\s*(?:WHERE\s+[^;]*?)?;`)
	dropIndexRe   = regexp.MustCompile(`(?is)DROP\s+INDEX\s+(?:IF\s+NOT\s+EXISTS\s+)?(?:\w+\.)?"?([a-zA-Z0-9_]+)"?\b`)
	createTableRe = regexp.MustCompile(`(?is)CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?(\S+)\s*\((.*?)\n\);`)
	alterFKRe     = regexp.MustCompile(`(?is)ALTER\s+TABLE\s+(?:ONLY\s+)?(\S+)\s+ADD\s+(?:CONSTRAINT\s+\S+\s+)?FOREIGN\s+KEY\s*\(([^)]+)\)\s+REFERENCES`)
	alterPKRe     = regexp.MustCompile(`(?is)ALTER\s+TABLE\s+(?:ONLY\s+)?(\S+)\s+ADD\s+(?:CONSTRAINT\s+\S+\s+)?PRIMARY\s+KEY\s*\(([^)]+)\)`)
	inlineFKRe    = regexp.MustCompile(`(?im)^\s*"?([a-z_][a-z0-9_]*)"?\s+[^,\n]*\bREFERENCES\b`)
	tableFKRe     = regexp.MustCompile(`(?is)FOREIGN\s+KEY\s*\(([^)]+)\)\s+REFERENCES`)
	tablePKRe     = regexp.MustCompile(`(?is)PRIMARY\s+KEY\s*\(([^)]+)\)`)
	inlinePKRe    = regexp.MustCompile(`(?im)^\s*"?([a-z_][a-z0-9_]*)"?\s+[^,\n]*\bPRIMARY\s+KEY\b`)
)

func normIdent(s string) string {
	s = strings.ToLower(strings.Trim(strings.TrimSpace(s), `"`))
	if idx := strings.LastIndexByte(s, '.'); idx >= 0 {
		s = s[idx+1:]
	}
	return s
}

func splitCols(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		fields := strings.Fields(strings.TrimSpace(p))
		if len(fields) == 0 {
			continue
		}
		out = append(out, normIdent(fields[0]))
	}
	return out
}

func hasPrefix(full, prefix []string) bool {
	if len(full) < len(prefix) {
		return false
	}
	for i := range prefix {
		if full[i] != prefix[i] {
			return false
		}
	}
	return true
}

func collectUnindexedFKs(sql string) []string {
	// Track dropped indexes so a migration that drops the last index on a FK is caught.
	dropped := map[string]int{}
	for _, m := range dropIndexRe.FindAllStringSubmatchIndex(sql, -1) {
		name := strings.ToLower(sql[m[2]:m[3]])
		if m[0] > dropped[name] {
			dropped[name] = m[0]
		}
	}

	idxByTable := map[string][][]string{}
	for _, m := range createIndexRe.FindAllStringSubmatchIndex(sql, -1) {
		name := normIdent(sql[m[2]:m[3]])
		if dropPos, ok := dropped[name]; ok && dropPos > m[1] {
			continue
		}
		tbl := normIdent(sql[m[4]:m[5]])
		cols := splitCols(sql[m[6]:m[7]])
		if len(cols) > 0 {
			idxByTable[tbl] = append(idxByTable[tbl], cols)
		}
	}

	pkByTable := map[string][][]string{}
	fks := map[string]struct{}{}
	addFK := func(tbl string, cols []string) {
		key := strings.Join(cols, ",")
		if key == "tenant_id" || key == "company_id" || key == "tenant_id,company_id" {
			return
		}
		fks[tbl+"("+key+")"] = struct{}{}
	}

	for _, m := range createTableRe.FindAllStringSubmatch(sql, -1) {
		tbl := normIdent(m[1])
		body := m[2]
		for _, fm := range inlineFKRe.FindAllStringSubmatch(body, -1) {
			addFK(tbl, []string{normIdent(fm[1])})
		}
		for _, fm := range tableFKRe.FindAllStringSubmatch(body, -1) {
			addFK(tbl, splitCols(fm[1]))
		}
		for _, pm := range tablePKRe.FindAllStringSubmatch(body, -1) {
			pkByTable[tbl] = append(pkByTable[tbl], splitCols(pm[1]))
		}
		for _, pm := range inlinePKRe.FindAllStringSubmatch(body, -1) {
			pkByTable[tbl] = append(pkByTable[tbl], []string{normIdent(pm[1])})
		}
	}
	for _, m := range alterFKRe.FindAllStringSubmatch(sql, -1) {
		addFK(normIdent(m[1]), splitCols(m[2]))
	}
	for _, m := range alterPKRe.FindAllStringSubmatch(sql, -1) {
		pkByTable[normIdent(m[1])] = append(pkByTable[normIdent(m[1])], splitCols(m[2]))
	}

	var missing []string
	for fk := range fks {
		open := strings.IndexByte(fk, '(')
		tbl := fk[:open]
		cols := strings.Split(fk[open+1:len(fk)-1], ",")
		covered := false
		for _, pk := range pkByTable[tbl] {
			if hasPrefix(pk, cols) {
				covered = true
				break
			}
		}
		if !covered {
			for _, ix := range idxByTable[tbl] {
				if hasPrefix(ix, cols) {
					covered = true
					break
				}
				if len(cols) == 3 && cols[0] == "tenant_id" && cols[1] == "company_id" && ix[0] == cols[2] {
					covered = true
					break
				}
			}
		}
		if !covered {
			missing = append(missing, fk)
		}
	}
	sort.Strings(missing)
	return missing
}

func TestFKIndexGate_AllForeignKeysShrinkOnly(t *testing.T) {
	sql := schemasql.SQL(t)
	missing := collectUnindexedFKs(sql)

	baselinePath := filepath.Join("testdata", "unindexed_fk_baseline.txt")
	if os.Getenv("UPDATE_FK_INDEX_BASELINE") == "1" {
		var b strings.Builder
		b.WriteString("# Foreign keys without a leading index (shrink-only; never add new lines).\n")
		b.WriteString("# Format: <table>(<col1>,<col2>...)\n")
		for _, entry := range missing {
			b.WriteString(entry)
			b.WriteByte('\n')
		}
		if err := os.WriteFile(baselinePath, []byte(b.String()), 0o644); err != nil {
			t.Fatalf("write baseline: %v", err)
		}
	}

	raw, err := os.ReadFile(baselinePath)
	if err != nil {
		t.Fatalf("read %s: %v", baselinePath, err)
	}
	allowed := map[string]bool{}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		allowed[line] = true
	}

	for _, fk := range missing {
		if !allowed[fk] {
			t.Errorf("new unindexed foreign key %s — add a supporting CREATE INDEX in backend/db/migrations/erp/", fk)
		}
	}
	present := map[string]bool{}
	for _, fk := range missing {
		present[fk] = true
	}
	var stale []string
	for fk := range allowed {
		if !present[fk] {
			stale = append(stale, fk)
		}
	}
	if len(stale) > 0 {
		sort.Strings(stale)
		t.Errorf("shrink-only baseline %s has %d resolved entries — remove them:\n%s", baselinePath, len(stale), strings.Join(stale, "\n"))
	}
}
