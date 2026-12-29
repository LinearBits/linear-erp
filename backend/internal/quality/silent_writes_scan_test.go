package quality

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

const (
	writeCreate = "create"
	writeUpdate = "update"
	writeDelete = "delete"
	// writeUpsert is an INSERT … ON CONFLICT DO UPDATE.
	writeUpsert = "upsert"
)

// recordTypes are the record types a guard looks for: by any spelling of their
// name (entitypolicy.NormalizeEntity) and by their table.
type recordTypes struct{ names, tables map[string]string }

// recordWrite is a record written past its entity service.
type recordWrite struct {
	pkg, function, change, entity string
	at                            string // file:line
}

func (w recordWrite) key() string {
	change := w.change
	if change == writeUpsert {
		change = writeCreate
	}
	return strings.Join([]string{strings.TrimPrefix(w.pkg, "internal/modules/"), w.function, change, w.entity}, "\t")
}

// announced is a change a function publishes. entity is "" when the function
// does not name the record type.
type announced struct{ entity, change string }

func (a announced) covers(w recordWrite) bool {
	if a.entity != "" && a.entity != w.entity {
		return false
	}
	switch w.change {
	case writeUpdate:
		return true
	case writeUpsert:
		return a.change != writeDelete
	}
	return a.change == "" || a.change == w.change
}

// moduleFunc is a function of a module, or a variable that holds some.
type moduleFunc struct {
	name   string // without its receiver, as a call names it
	writes []recordWrite
	tells  []announced
	// uses are the functions it names, each with the record types it hands
	// them.
	uses map[string][]string
}

func (f *moduleFunc) use(name string, entities ...string) {
	f.uses[name] = append(f.uses[name], entities...)
}

// moduleSource reads the packages of the backend as they are needed.
type moduleSource struct {
	root     string
	fset     *token.FileSet
	types    recordTypes
	packages map[string]*sourcePackage // by directory below root
	texts    map[ast.Expr]knownText
}

type sourcePackage struct {
	files  []*sourceFile
	values map[string]sourceValue // constants and variables
}

type sourceFile struct {
	path    string
	tree    *ast.File
	imports map[string]string // name -> directory below root
}

type sourceValue struct {
	file *sourceFile
	expr ast.Expr
}

type knownText struct {
	text string
	ok   bool
}

func (s *moduleSource) load(dir string) (*sourcePackage, error) {
	if pkg, ok := s.packages[dir]; ok {
		return pkg, nil
	}
	if s.packages == nil {
		s.packages, s.texts = map[string]*sourcePackage{}, map[ast.Expr]knownText{}
	}
	pkg := &sourcePackage{values: map[string]sourceValue{}}
	s.packages[dir] = pkg
	entries, err := os.ReadDir(filepath.Join(s.root, filepath.FromSlash(dir)))
	if os.IsNotExist(err) {
		return pkg, nil
	}
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if name := entry.Name(); entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		path := dir + "/" + entry.Name()
		tree, err := parser.ParseFile(s.fset, filepath.Join(s.root, filepath.FromSlash(path)), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		pkg.add(&sourceFile{path: path, tree: tree, imports: map[string]string{}})
	}
	return pkg, nil
}

func (p *sourcePackage) add(file *sourceFile) {
	p.files = append(p.files, file)
	for _, spec := range file.tree.Imports {
		path, _ := strconv.Unquote(spec.Path.Value)
		below, ours := strings.CutPrefix(path, "github.com/LinearBits/linear-erp/")
		if !ours {
			continue
		}
		name := below[strings.LastIndex(below, "/")+1:]
		if spec.Name != nil {
			name = spec.Name.Name
		}
		file.imports[name] = below
	}
	for _, decl := range file.tree.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || (gen.Tok != token.CONST && gen.Tok != token.VAR) {
			continue
		}
		for _, spec := range gen.Specs {
			value := spec.(*ast.ValueSpec)
			for i, name := range value.Names {
				if i < len(value.Values) {
					p.values[name.Name] = sourceValue{file, value.Values[i]}
				}
			}
		}
	}
}

// functions reads the functions of every package below dir.
func (s *moduleSource) functions(dir string) ([]*moduleFunc, error) {
	var out []*moduleFunc
	err := filepath.WalkDir(filepath.Join(s.root, filepath.FromSlash(dir)), func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return err
		}
		if name := d.Name(); name == "testdata" || name == "repomock" {
			return filepath.SkipDir
		}
		rel, err := filepath.Rel(s.root, path)
		if err != nil {
			return err
		}
		below := filepath.ToSlash(rel)
		pkg, err := s.load(below)
		if err != nil {
			return err
		}
		for _, file := range pkg.files {
			for _, decl := range file.tree.Decls {
				switch d := decl.(type) {
				case *ast.FuncDecl:
					if d.Body != nil {
						out = append(out, s.function(below, file, d.Name.Name, receiver(d), d.Body))
					}
				case *ast.GenDecl:
					if d.Tok != token.VAR {
						continue
					}
					for _, spec := range d.Specs {
						variables := spec.(*ast.ValueSpec)
						for i, value := range variables.Values {
							if i < len(variables.Names) && holdsFunc(value) {
								out = append(out, s.function(below, file, variables.Names[i].Name, "", value))
							}
						}
					}
				}
			}
		}
		return nil
	})
	return out, err
}

func receiver(d *ast.FuncDecl) string {
	if d.Recv == nil || len(d.Recv.List) == 0 {
		return ""
	}
	t := d.Recv.List[0].Type
	if pointer, ok := t.(*ast.StarExpr); ok {
		t = pointer.X
	}
	if generic, ok := t.(*ast.IndexExpr); ok {
		t = generic.X
	}
	if name, ok := t.(*ast.Ident); ok {
		return name.Name + "."
	}
	return ""
}

func holdsFunc(e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if _, ok := n.(*ast.FuncLit); ok {
			found = true
		}
		return !found
	})
	return found
}

// portWrites are the writes of the CRUD port by the number of their arguments.
// The record type is the second one.
var portWrites = map[string]struct {
	arguments int
	change    string
}{
	"Create": {3, writeCreate}, "Update": {4, writeUpdate}, "Delete": {3, writeDelete}, "HardDelete": {3, writeDelete},
	"Archive": {4, writeUpdate}, "Restore": {3, writeUpdate}, "Void": {4, writeUpdate},
}

var announcers = map[string]string{
	"PublishCreated": writeCreate, "PublishUpdated": writeUpdate, "PublishStatusChange": writeUpdate, "PublishDeleted": writeDelete,
}

var markedChanges = map[string]string{
	"RecordCreated": writeCreate, "RecordUpdated": writeUpdate, "RecordDeleted": writeDelete,
}

func (s *moduleSource) function(dir string, file *sourceFile, name, recv string, body ast.Node) *moduleFunc {
	// SQL-fragment providers return statements for another module to execute
	// inside its own announced company move transaction.
	if name == "ProductCompanyMoveSQL" {
		return &moduleFunc{name: name, uses: map[string][]string{}}
	}
	f := &moduleFunc{name: name, uses: map[string][]string{}}
	write := func(n ast.Node, entity, change string) {
		at := s.fset.Position(n.Pos())
		f.writes = append(f.writes, recordWrite{
			pkg: dir, function: recv + name, change: change, entity: entity, at: file.path + ":" + strconv.Itoa(at.Line),
		})
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.CallExpr:
			s.call(f, dir, file, v, write)
		case *ast.BinaryExpr:
			if text, ok := s.text(dir, file, v, 0); ok {
				s.sql(text, v, write)
				return false
			}
		case *ast.BasicLit:
			if text, ok := s.text(dir, file, v, 0); ok {
				s.sql(text, v, write)
			}
		case *ast.SelectorExpr:
			f.use(v.Sel.Name)
			if pkg, ok := v.X.(*ast.Ident); ok && file.imports[pkg.Name] != "" {
				if text, ok := s.text(dir, file, v, 0); ok {
					s.sql(text, v, write)
				}
				return false
			}
		case *ast.Ident:
			f.use(v.Name)
			if text, ok := s.text(dir, file, v, 0); ok {
				s.sql(text, v, write)
			}
		}
		return true
	})
	return f
}

// call notes what a call writes, announces or hands on.
func (s *moduleSource) call(f *moduleFunc, dir string, file *sourceFile, call *ast.CallExpr, write func(ast.Node, string, string)) {
	var called string
	method := false
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		called = fun.Name
	case *ast.SelectorExpr:
		called, method = fun.Sel.Name, true
	}
	if port, ok := portWrites[called]; ok && method && len(call.Args) == port.arguments {
		// entityaccess.Service methods (held in fields named "records") delegate
		// straight to the entity's own service, which enforces rules and emits
		// record events; flagging them here would force duplicate announcements.
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
			if recv, ok := sel.X.(*ast.SelectorExpr); ok && recv.Sel.Name == "records" {
				for _, imp := range file.imports {
					if imp == "internal/platform/entityaccess" {
						return
					}
				}
			}
		}
		if entity, known := s.recordType(dir, file, call.Args[1]); known {
			if called != "Update" || !onlyStamps(writtenKeys(call.Args[3])) {
				write(call, entity, port.change)
			}
			return
		}
	}
	// sqlc keeps the statement of its method CreateSale in the constant createSale.
	if queries, ok := file.imports["dbgen"]; ok && method {
		if text, known := s.value(queries, strings.ToLower(called[:1])+called[1:], 0); known {
			s.sql(text, call, write)
		}
	}
	if change, ok := announcers[called]; ok && len(call.Args) >= 3 {
		entity, _ := s.recordType(dir, file, call.Args[1])
		f.tells = append(f.tells, announced{entity, change})
		return
	}
	if called == "MarkRecordChange" && len(call.Args) == 4 {
		change := ""
		if what, ok := call.Args[1].(*ast.SelectorExpr); ok {
			change = markedChanges[what.Sel.Name]
		}
		f.tells = append(f.tells, announced{"", change})
		return
	}
	for _, arg := range call.Args {
		if entity, known := s.recordType(dir, file, arg); known {
			f.use(called, entity)
		}
	}
}

func (s *moduleSource) recordType(dir string, file *sourceFile, e ast.Expr) (string, bool) {
	text, ok := s.text(dir, file, e, 0)
	if !ok {
		return "", false
	}
	name, ok := s.types.names[entitypolicy.NormalizeEntity(text)]
	return name, ok
}

// text is the constant text of an expression, with " ? " for each part that is
// known only when it runs. ok is false when nothing of it is known.
func (s *moduleSource) text(dir string, file *sourceFile, e ast.Expr, depth int) (string, bool) {
	if depth > 8 {
		return "", false
	}
	if known, ok := s.texts[e]; ok {
		return known.text, known.ok
	}
	text, ok := s.readText(dir, file, e, depth)
	s.texts[e] = knownText{text, ok}
	return text, ok
}

func (s *moduleSource) readText(dir string, file *sourceFile, e ast.Expr, depth int) (string, bool) {
	switch v := e.(type) {
	case *ast.BasicLit:
		if v.Kind != token.STRING {
			return "", false
		}
		text, err := strconv.Unquote(v.Value)
		return text, err == nil
	case *ast.ParenExpr:
		return s.text(dir, file, v.X, depth+1)
	case *ast.BinaryExpr:
		left, okLeft := s.text(dir, file, v.X, depth+1)
		right, okRight := s.text(dir, file, v.Y, depth+1)
		if !okLeft {
			left = " ? "
		}
		if !okRight {
			right = " ? "
		}
		return left + right, okLeft || okRight
	case *ast.Ident:
		return s.value(dir, v.Name, depth)
	case *ast.SelectorExpr:
		if pkg, ok := v.X.(*ast.Ident); ok {
			if below := file.imports[pkg.Name]; below != "" {
				return s.value(below, v.Sel.Name, depth)
			}
		}
	case *ast.CallExpr:
		if to, ok := v.Fun.(*ast.Ident); ok && to.Name == "string" && len(v.Args) == 1 {
			return s.text(dir, file, v.Args[0], depth+1)
		}
	}
	return "", false
}

func (s *moduleSource) value(dir, name string, depth int) (string, bool) {
	pkg, err := s.load(dir)
	if err != nil {
		return "", false
	}
	value, ok := pkg.values[name]
	if !ok {
		return "", false
	}
	return s.text(dir, value.file, value.expr, depth+1)
}

func writtenKeys(e ast.Expr) []string {
	lit, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil
	}
	var out []string
	for _, element := range lit.Elts {
		pair, ok := element.(*ast.KeyValueExpr)
		if !ok {
			return nil
		}
		key, ok := pair.Key.(*ast.BasicLit)
		if !ok {
			return nil
		}
		name, _ := strconv.Unquote(key.Value)
		out = append(out, name)
	}
	return out
}

func onlyStamps(columns []string) bool {
	return len(columns) > 0 && !slices.ContainsFunc(columns, func(column string) bool {
		return !stamps[column] && !entitypolicy.IsSecretInput(column)
	})
}

const sqlTableName = `\s+(?:ONLY\s+)?(?:"?[a-z_]\w*"?\.)?"?([a-z_]\w*)"?`

var (
	insertInto = regexp.MustCompile(`(?i)\bINSERT\s+INTO` + sqlTableName)
	updateSet  = regexp.MustCompile(`(?i)\bUPDATE` + sqlTableName + `(?:\s+(?:AS\s+)?[a-z_]\w*)?\s+SET\b`)
	deleteFrom = regexp.MustCompile(`(?i)\bDELETE\s+FROM` + sqlTableName)
	endOfSet   = regexp.MustCompile(`(?i)^\s(?:FROM|WHERE|RETURNING)\b`)
)

func (s *moduleSource) sql(text string, n ast.Node, write func(ast.Node, string, string)) {
	if len(text) < len("UPDATE t SET") || !strings.ContainsAny(text, " \n\t") {
		return
	}
	for _, m := range insertInto.FindAllStringSubmatchIndex(text, -1) {
		if entity, ok := s.types.tables[strings.ToLower(text[m[2]:m[3]])]; ok {
			change := writeCreate
			if strings.Contains(strings.ToUpper(text[m[1]:]), "DO UPDATE") {
				change = writeUpsert
			}
			write(n, entity, change)
		}
	}
	for _, m := range updateSet.FindAllStringSubmatchIndex(text, -1) {
		if entity, ok := s.types.tables[strings.ToLower(text[m[2]:m[3]])]; ok && !onlyStamps(columnsSet(text[m[1]:])) {
			write(n, entity, writeUpdate)
		}
	}
	for _, m := range deleteFrom.FindAllStringSubmatchIndex(text, -1) {
		if entity, ok := s.types.tables[strings.ToLower(text[m[2]:m[3]])]; ok {
			write(n, entity, writeDelete)
		}
	}
}

// columnsSet are the columns of a SET clause, nil when it cannot be read.
func columnsSet(clause string) []string {
	var out []string
	depth, start, quoted := 0, 0, false
	for i := 0; i <= len(clause); i++ {
		end := i == len(clause)
		if !end {
			switch c := clause[i]; {
			case c == '\'':
				quoted = !quoted
			case quoted:
			case c == '(':
				depth++
			case c == ')':
				depth--
				end = depth < 0
			case depth == 0:
				end = endOfSet.MatchString(clause[i:])
			}
		}
		if !end && (quoted || depth != 0 || clause[i] != ',') {
			continue
		}
		column, _, ok := strings.Cut(clause[start:i], "=")
		column = strings.ToLower(strings.Trim(strings.TrimSpace(column), `"`))
		if !ok || column == "" || strings.ContainsAny(column, "?%$( \n") {
			return nil
		}
		out = append(out, column)
		if end {
			return out
		}
		start = i + 1
	}
	return nil
}

// silentWrites are the writes nobody hears of: neither the function that makes
// one nor a caller of it announces the change, itself or through a function it
// calls.
func silentWrites(functions []*moduleFunc) []recordWrite {
	byName := map[string][]*moduleFunc{}
	for _, f := range functions {
		byName[f.name] = append(byName[f.name], f)
	}
	callers := map[*moduleFunc][]*moduleFunc{}
	for _, f := range functions {
		for name := range f.uses {
			for _, called := range byName[name] {
				if called != f {
					callers[called] = append(callers[called], f)
				}
			}
		}
	}
	const callsDown = 2
	type asked struct {
		f    *moduleFunc
		down int
	}
	known := map[asked][]announced{}
	var tells func(f *moduleFunc, down int) []announced
	tells = func(f *moduleFunc, down int) []announced {
		at := asked{f, down}
		if out, ok := known[at]; ok {
			return out
		}
		out := slices.Clone(f.tells)
		known[at] = out
		if down == 0 {
			return out
		}
		for name, about := range f.uses {
			for _, called := range byName[name] {
				if called == f {
					continue
				}
				for _, a := range tells(called, down-1) {
					if a.entity != "" || len(about) == 0 {
						out = append(out, a)
						continue
					}
					for _, entity := range about {
						out = append(out, announced{entity, a.change})
					}
				}
			}
		}
		known[at] = out
		return out
	}
	var out []recordWrite
	for _, f := range functions {
		for _, w := range f.writes {
			if !slices.ContainsFunc(append(slices.Clone(callers[f]), f), func(g *moduleFunc) bool {
				return slices.ContainsFunc(tells(g, callsDown), func(a announced) bool { return a.covers(w) })
			}) {
				out = append(out, w)
			}
		}
	}
	return out
}

func TestColumnsSetReadsASetClause(t *testing.T) {
	for clause, want := range map[string]string{
		" updated_at = NOW() WHERE id = $1":                                           "updated_at",
		" a = COALESCE(b, c), \"version\" = version + 1\n\tFROM x WHERE x.a = 1":      "a version",
		" note = 'where, from = here', b = (SELECT 1 FROM t WHERE t.x = 1) RETURNING": "note b",
		" a = 1 ON CONFLICT":  "a",
		" a = 1) SELECT 1":    "a",
		" (a, b) = (1, 2)":    "",
		"  ? , b = 1 WHERE x": "",
	} {
		if got := strings.Join(columnsSet(clause), " "); got != want {
			t.Errorf("%q sets %q, want %q", clause, got, want)
		}
	}
}
