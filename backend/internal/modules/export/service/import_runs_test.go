package service

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestSameValue(t *testing.T) {
	for _, same := range [][2]any{
		{"9.50", 9.5}, {9.5, "9.5000"}, {0.5, "0.50"}, {nil, ""}, {" Cairo ", "Cairo"}, {true, true}, {30, 30.0},
	} {
		if !sameValue(same[0], same[1]) {
			t.Errorf("%#v and %#v are the same", same[0], same[1])
		}
	}
	for _, different := range [][2]any{
		{"0100", "100"}, {"9.50", "9.5"}, {nil, 0.0}, {"Cairo", "cairo"}, {true, false}, {10, "10a"},
	} {
		if sameValue(different[0], different[1]) {
			t.Errorf("%#v and %#v are not the same", different[0], different[1])
		}
	}
}

func TestRowRefusal(t *testing.T) {
	pg := func(code string) error { return fmt.Errorf("insert: %w", &pgconn.PgError{Code: code}) }
	for name, c := range map[string]struct {
		err      error
		tolerant bool
		refused  bool
	}{
		"a rule says no":                 {err: apperr.Validation("no name"), refused: true},
		"two with one code":              {err: pg("23505"), refused: true},
		"a value too long":               {err: pg("22001"), refused: true},
		"the disk is full":               {err: pg("53100"), tolerant: true},
		"another transaction came first": {err: pg("40001"), tolerant: true},
		"another try is asked for":       {err: dbpkg.ErrStaleSnapshot, tolerant: true},
		"the server is stopping":         {err: context.Canceled, tolerant: true},
		"an unknown error at first":      {err: pg("42703")},
		"an unknown error again":         {err: pg("42703"), tolerant: true, refused: true},
		"not about the row":              {err: errors.New("no connection"), tolerant: true},
	} {
		if message, refused := rowRefusal(c.err, c.tolerant); refused != c.refused || refused == (message == "") {
			t.Errorf("%s: %q %v", name, message, refused)
		}
	}
}

func TestImportRowInput(t *testing.T) {
	good := ImportRowInput{Line: 2, Data: map[string]any{"name": "Mug", "price": 12.5, "active": true}}
	if err := good.check(); err != nil {
		t.Fatal(err)
	}
	for name, bad := range map[string]ImportRowInput{
		"no line":          {Data: map[string]any{"name": "Mug"}},
		"an id":            {Line: 2, Data: map[string]any{"id": "x"}},
		"not a column":     {Line: 2, Data: map[string]any{"name; drop": "x"}},
		"a list":           {Line: 2, Data: map[string]any{"name": []any{"x"}}},
		"an object":        {Line: 2, Data: map[string]any{"raw_payload": map[string]any{"a": 1}}},
		"a very long text": {Line: 2, Data: map[string]any{"name": strings.Repeat("x", maxFieldLength+1)}},
	} {
		if err := bad.check(); apperr.HTTPStatus(err) != 422 {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestImportOutcome(t *testing.T) {
	for want, counts := range map[string]ImportCounts{
		importCompleted: {Created: 2, Skipped: 1},
		importPartial:   {Skipped: 1, Refused: 1},
		importFailed:    {Refused: 3},
	} {
		if got := counts.outcome(); got != want {
			t.Errorf("%+v is %s, want %s", counts, got, want)
		}
	}
}

// Every kind of record the wizard offers has an owner whose switch is checked.
func TestImportTargetsMatchThemselves(t *testing.T) {
	for name, target := range importTargets {
		if targetName(strings.ToLower(name)) != name || len(target.match) == 0 {
			t.Errorf("%s: %+v", name, target)
		}
	}
	if targetName("Invoice") != "" || canMatchOn("Customer", "credit_limit") {
		t.Error("an invoice is not imported from a file, and a limit tells nobody apart")
	}
}

func TestImportHistoryKeepsServerFieldsFromClients(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	history := NewImportHistoryService(deps)
	ctx := context.Background()
	created, err := history.Create(ctx, map[string]any{"import_type": "customer", "entity": "Customer", "started_by_id": "someone", "undone_by_id": "someone"})
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"entity", "started_by_id", "undone_by_id"} {
		if created[field] != nil {
			t.Errorf("a client set %s", field)
		}
	}
	server, err := repo.Create(ctx, "ImportHistory", map[string]any{"id": "run-1", "entity": "Customer", "status": "in_progress"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := history.Update(ctx, fmt.Sprint(server["id"]), map[string]any{"status": "completed"}); !apperr.IsForbidden(err) {
		t.Errorf("a client moved an import the server runs: %v", err)
	}
}

func TestAStoppedImportSaysWhatToDo(t *testing.T) {
	broken := apperr.ServiceUnavailable("Your company's rule \"Our customers\" could not check this, so nothing was saved. Correct the rule or turn it off, then try again.")
	for name, c := range map[string]struct {
		refused bool
		cause   error
		want    string
	}{
		"the person may no longer do it": {true, apperr.Forbidden("You may not add customers."), "You may not add customers."},
		"a rule that cannot run":         {false, fmt.Errorf("line 2: %w", broken.WithDetails(map[string]any{rulehooks.RefusedBy: "record.customer.create"})), broken.Message},
		"the database is away":           {false, apperr.ServiceUnavailable("pool closed"), "The server could not go on. Try again later."},
		"anything else":                  {false, errors.New("dial tcp 10.0.0.1"), "The server could not go on. Try again later."},
	} {
		if got := problemOf(c.refused, c.cause); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// A workflow step and a rule of the company find the import an action is about
// by its description.
func TestImportActionsNameTheirImport(t *testing.T) {
	registry := functions.NewRegistry()
	RegisterImportFunctions(registry, &ImportService{})
	want := []functions.LifecycleFunction{
		{Name: "cancelImport", Entity: "ImportHistory", Verb: "cancel", IDKey: "id"},
		{Name: "startImport", Entity: "ImportHistory", Verb: "start", IDKey: "id"},
		{Name: "undoImport", Entity: "ImportHistory", Verb: "undo", IDKey: "id"},
	}
	if got := registry.LifecycleFunctions(); !reflect.DeepEqual(got, want) {
		t.Fatalf("described = %+v, want %+v", got, want)
	}
}
