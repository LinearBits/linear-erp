package quality

// A company's rules, its workflows and its webhooks hear of a record through
// the event of its write. An entity service publishes one; a module that writes
// past it (the CRUD port, Repo(), SQL) announces the record itself, with
// crud.PublishCreated and its neighbours or with an event of its own that is
// marked with events.MarkRecordChange. This ratchet lists the writes nobody
// hears of today in a shrink-only baseline; a new one fails.

import (
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/erp"
	"github.com/LinearBits/linear-erp/internal/platform/app"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

const (
	silentWritesBaselineFile = "internal/quality/testdata/silent_writes_baseline.txt"
	silentWritesUpdateEnv    = "UPDATE_SILENT_WRITES_BASELINE"
)

// documentLines are parts of a document that people can save on their own as
// well. Their module announces the document, with them.
var documentLines = map[string]bool{"purchaseorderitem": true, "rmaitem": true, "timesheetentry": true}

// stamps are columns that say nothing new about a record: the lock a write
// takes with SET updated_at, when somebody was last seen, how often a mail was
// opened, the key a form is sent once by, what a module notes for itself. What
// signs somebody in is not in any event either.
var stamps = map[string]bool{
	"updated_at": true, "version": true, "last_pos_login_at": true, "last_heartbeat": true,
	"opened_count": true, "clicked_count": true, "sent_count": true, "pos_pin_fingerprint": true,
	"online_request_id": true, "raw_payload": true, "last_login_at": true, "oidc_issuer": true, "oidc_subject": true,
}

// TestRecordWrites_AreAnnounced follows a write up to its caller and from both
// down through the functions they call. It goes by names, so it takes a write
// for announced when in doubt.
func TestRecordWrites_AreAnnounced(t *testing.T) {
	if err := app.BootstrapPluginsForTest(); err != nil {
		t.Fatalf("bootstrap plugins: %v", err)
	}
	types := recordTypes{names: map[string]string{}, tables: map[string]string{}}
	for _, entity := range erp.RecordTriggerEntityTypes() {
		key := entitypolicy.NormalizeEntity(entity)
		if def, ok := entityregistry.Get(entity); ok && rulehooks.Open(entity) && !documentLines[key] {
			types.names[key] = entity
			types.tables[strings.ToLower(def.TableName)] = entity
		}
	}
	if len(types.tables) < 100 {
		t.Fatalf("only %d record types are known; the guard would find nothing", len(types.tables))
	}

	root := erpBackendRoot(t)
	modules, err := os.ReadDir(filepath.Join(root, "internal", "modules"))
	if err != nil {
		t.Fatal(err)
	}
	source := &moduleSource{root: root, fset: token.NewFileSet(), types: types}
	found := map[string]string{}
	for _, module := range modules {
		// The workflow module runs the flows; its own records are not theirs.
		if !module.IsDir() || module.Name() == "workflow" {
			continue
		}
		functions, err := source.functions("internal/modules/" + module.Name())
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range silentWrites(functions) {
			found[w.key()] = w.at
		}
	}

	path := filepath.Join(root, filepath.FromSlash(silentWritesBaselineFile))
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		writeSilentWritesBaseline(t, path, slices.Collect(maps.Keys(found)))
		t.Fatalf("wrote %s with %d writes; review and commit it", silentWritesBaselineFile, len(found))
	}
	if err != nil {
		t.Fatal(err)
	}
	known := map[string]bool{}
	for line := range strings.Lines(string(raw)) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			known[line] = true
		}
	}
	if os.Getenv(silentWritesUpdateEnv) == "1" {
		maps.DeleteFunc(known, func(line string, _ bool) bool { return found[line] == "" })
		writeSilentWritesBaseline(t, path, slices.Collect(maps.Keys(known)))
	}
	for _, line := range slices.Sorted(maps.Keys(found)) {
		if !known[line] {
			t.Errorf("%s: %s, and no rule, workflow or webhook of the company hears of it: announce it in the same transaction "+
				"(crud.PublishCreated, PublishUpdated, PublishStatusChange, PublishDeleted) or mark the module's own event (docs/ARCHITECTURE.md, \"The company's own rules\")",
				found[line], strings.ReplaceAll(line, "\t", " "))
		}
	}
	for _, line := range slices.Sorted(maps.Keys(known)) {
		if found[line] == "" {
			t.Errorf("%s is not silent any more: delete it from %s, or rerun with %s=1",
				strings.ReplaceAll(line, "\t", " "), silentWritesBaselineFile, silentWritesUpdateEnv)
		}
	}
}

func writeSilentWritesBaseline(t *testing.T, path string, lines []string) {
	t.Helper()
	slices.Sort(lines)
	body := "# Record writes that no rule, workflow or webhook of a company hears of (\"<package>\\t<function>\\t<change>\\t<record type>\").\n" +
		"# Shrink-only: announce the write and delete its line. To take stock anew, delete this file and run the test once.\n" +
		strings.Join(lines, "\n") + "\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The guard has to see each way a module writes a record, and to leave alone
// what is announced or is no news.
func TestRecordWrites_GuardSeesEachDoor(t *testing.T) {
	types := recordTypes{
		names:  map[string]string{"salesorder": "SalesOrder", "customer": "Customer"},
		tables: map[string]string{"sales_orders": "SalesOrder", "customers": "Customer"},
	}
	for _, tc := range []struct {
		name, code string
		want       []string
	}{
		{"the CRUD port", `func (s *Service) Ship(ctx C) { s.deps.CRUD.Update(ctx, "SalesOrder", id, patch) }`, []string{"Service.Ship update SalesOrder"}},
		{"the repository of a service", `func Drop(ctx C) { svc.Repo().Delete(ctx, "sales_order", id) }`, []string{"Drop delete SalesOrder"}},
		{"a name of the module", `const kind = "SalesOrder"
			func Add(ctx C) { crud.Create(ctx, kind, row) }`, []string{"Add create SalesOrder"}},
		{"SQL", "func Add(ctx C) { tx.Exec(ctx, `INSERT INTO sales_orders (id) VALUES ($1)`) }", []string{"Add create SalesOrder"}},
		{"SQL in a constant, put together", `const table = "customers"
			const q = "UPDATE " + table + " SET name = $1, updated_at = NOW() WHERE id = $2"
			func Rename(ctx C) { tx.Exec(ctx, q) }`, []string{"Rename update Customer"}},
		{"a generated query", `import "github.com/LinearBits/linear-erp/internal/adapters/repository/dbgen"
			func Add(ctx C) { dbgen.New(tx).CreateOrder(ctx, row) }`, []string{"Add create SalesOrder"}},
		{"a function value", `var actions = map[string]func(C){"drop": func(ctx C) { tx.Exec(ctx, "DELETE FROM customers WHERE id = $1") }}`, []string{"actions delete Customer"}},
		{"another change is announced", `func Add(ctx C) {
			crud.Create(ctx, "SalesOrder", row)
			crud.Update(ctx, "Customer", id, patch)
			ev.PublishUpdated(ctx, "Customer", id, before, patch)
		}`, []string{"Add create SalesOrder"}},
		{"announced beside it", `func Add(ctx C) error {
			row, _ := crud.Create(ctx, "SalesOrder", row)
			return ev.PublishCreated(ctx, "SalesOrder", id, row)
		}`, nil},
		{"announced by its caller", `func add(ctx C) { tx.Exec(ctx, "INSERT INTO sales_orders (id) VALUES ($1)") }
			func Add(ctx C) error { add(ctx); return ev.PublishCreated(ctx, "SalesOrder", id, row) }`, nil},
		{"announced through a helper", `func (s *Service) Ship(ctx C) error { s.port.Update(ctx, "SalesOrder", id, patch); return s.tell(ctx, "SalesOrder", id) }
			func (s *Service) tell(ctx C, kind, id string) error { return ev.PublishUpdated(ctx, kind, id, before, after) }`, nil},
		{"an event of its own that is marked", `func Ship(ctx C) error {
			port.Update(ctx, "SalesOrder", id, patch)
			return out.Enqueue(ctx, Event{Payload: events.MarkRecordChange(row, events.RecordUpdated, "draft", "shipped")})
		}`, nil},
		{"a lock and a stamp", `func Lock(ctx C) {
			tx.Exec(ctx, "UPDATE customers SET updated_at = NOW(), version = version + 1 WHERE id = $1")
			port.Update(ctx, "SalesOrder", id, map[string]any{"updated_at": now})
		}`, nil},
		{"a type workflows do not see, a read, another call", `func Look(ctx C) {
			port.Create(ctx, "IdempotencyRecord", row)
			tx.Query(ctx, "SELECT id FROM sales_orders WHERE status = $1")
			s.Update(ctx, "SalesOrder", id)
		}`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for path, code := range map[string]string{
				"internal/modules/shop/shop.go":                    "package shop\n" + tc.code,
				"internal/adapters/repository/dbgen/orders.sql.go": "package dbgen\nconst createOrder = `INSERT INTO sales_orders (id) VALUES ($1)`",
			} {
				path = filepath.Join(dir, filepath.FromSlash(path))
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(code), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			source := &moduleSource{root: dir, fset: token.NewFileSet(), types: types}
			functions, err := source.functions("internal/modules/shop")
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, w := range silentWrites(functions) {
				got = append(got, strings.TrimPrefix(strings.ReplaceAll(w.key(), "\t", " "), "shop "))
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("silent: %v, want %v", got, tc.want)
			}
		})
	}
}
