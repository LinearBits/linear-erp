package crud

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

const ruled = "RuledOrder"

func init() {
	entityregistry.Register(entityregistry.EntityDefinition{Name: ruled, TableName: "ruled_orders"})
	entitypolicy.Register(ruled, entitypolicy.Behavior{Archivable: true, Voidable: true, RestrictedFields: []string{"balance"}})
}

type answer = func(facts map[string]any) (map[string]any, error)

// companyRules are the live rules of a company on ruled, one for a moment.
type companyRules struct {
	on     map[rulehooks.Moment]answer
	broken error
	asked  []string
	facts  []map[string]any
	ids    []string
	fills  bool
	kept   []string
}

func (r *companyRules) Live(context.Context) (map[string]struct{}, error) {
	keys := map[string]struct{}{}
	for moment := range r.on {
		keys[rulehooks.Record(ruled, moment).Key()] = struct{}{}
	}
	return keys, r.broken
}

func (r *companyRules) Describe(_ context.Context, key string) (rulehooks.Rule, error) {
	rule := rulehooks.Rule{Key: key, Title: "House rule", Open: true}
	if r.fills {
		rule.Sets = []string{"any"}
	}
	return rule, nil
}

func (r *companyRules) Run(ctx context.Context, key string, q rulehooks.Question) (map[string]any, error) {
	hook, _ := rulehooks.Parse(key)
	name := string(hook.Moment)
	if q.Again {
		name += " again"
	} else {
		rulehooks.WhenSaved(ctx, func() { r.kept = append(r.kept, name) })
	}
	r.asked, r.facts, r.ids = append(r.asked, name), append(r.facts, q.Facts), append(r.ids, q.About.ID)
	return r.on[hook.Moment](q.Facts)
}

func fine(map[string]any) (map[string]any, error) { return map[string]any{}, nil }

func refused(map[string]any) (map[string]any, error) {
	return map[string]any{"allowed": false, "message": "Not today."}, nil
}

func fillsIn(fields map[string]any) answer {
	return func(map[string]any) (map[string]any, error) { return map[string]any{"set": fields}, nil }
}

// savepointsOnly is an open transaction that takes savepoints and nothing else.
type savepointsOnly struct{ pgx.Tx }

func (*savepointsOnly) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

// countedPort counts how often a stored row is read.
type countedPort struct {
	*testutil.MockEntityRepository
	reads int
}

func (p *countedPort) Get(ctx context.Context, entity, id string) (map[string]any, error) {
	p.reads++
	return p.MockEntityRepository.Get(ctx, entity, id)
}

// underTest is a service whose module works out a total and refuses a rush
// order without a day, with rules before its writes.
func underTest(t *testing.T, rules *companyRules, seed ...map[string]any) (*CRUDService, *countedPort, *lifecycleOutbox) {
	t.Helper()
	repo := &countedPort{MockEntityRepository: testutil.NewMockEntityRepository()}
	repo.Seed(ruled, seed...)
	outbox := &lifecycleOutbox{}
	cfg := EntityConfig{
		EntityName: ruled, DefaultStatus: "draft",
		BeforeCreate: func(_ context.Context, data map[string]any) error {
			quantity, _ := data["quantity"].(float64)
			data["total"] = quantity * 10
			if data["priority"] == "rush" && data["day"] == nil {
				return apperr.Validation("day is required for a rush order")
			}
			return nil
		},
		NormalizeUpdate: func(_ context.Context, _ string, data map[string]any) error {
			if quantity, ok := data["quantity"].(float64); ok {
				data["total"] = quantity * 10
			}
			return nil
		},
	}
	judge := rulehooks.New(rulehooks.Config{})
	judge.Use(rules)
	return NewCRUDService(cfg, NewCRUDPort(repo), nil, nil, judge.Outbox(outbox), testutil.NoOpTxManager{}).WithRules(judge), repo, outbox
}

func stored(t *testing.T, repo *countedPort, id string) map[string]any {
	t.Helper()
	row, err := repo.MockEntityRepository.Get(context.Background(), ruled, id)
	if err != nil {
		t.Fatal(err)
	}
	return row
}

func TestARuleSeesANewRecordAsItWillBeSaved(t *testing.T) {
	rules := &companyRules{on: map[rulehooks.Moment]answer{rulehooks.Create: func(facts map[string]any) (map[string]any, error) {
		if total, _ := facts["total"].(float64); total > 100 {
			return map[string]any{"allowed": false, "message": "Too much."}, nil
		}
		return map[string]any{}, nil
	}}}
	svc, repo, outbox := underTest(t, rules)
	if _, err := svc.Create(context.Background(), map[string]any{"id": "o1", "quantity": 20.0}); apperr.HTTPStatus(err) != http.StatusUnprocessableEntity || apperr.ClientMessage(err) != "Too much." {
		t.Fatalf("an order of 200: %v", err)
	}
	if n, _ := repo.Count(context.Background(), ruled, nil); n != 0 || len(outbox.events) != 0 {
		t.Fatalf("a refused order was stored or announced: %d rows, %v", n, outbox.events)
	}
	row, err := svc.Create(context.Background(), map[string]any{"id": "o2", "quantity": 2.0})
	if err != nil || row["total"] != 20.0 {
		t.Fatalf("an order of 20: %v, %v", row, err)
	}
	if got := rules.facts[1]; got["status"] != "draft" || got["total"] != 20.0 || rules.ids[1] != row["id"] {
		t.Errorf("the rule is given %v about %q", got, rules.ids[1])
	}
	if want := []string{"create", "create"}; !slices.Equal(rules.asked, want) || len(outbox.events) != 1 {
		t.Errorf("asked %v and announced %d, want each write asked once", rules.asked, len(outbox.events))
	}
}

// The attempt in which a rule filled something in is undone. Its decision is
// what tells people why the field is filled, so it is kept with the save.
func TestADecisionThatFilledInIsKeptWithTheSave(t *testing.T) {
	rules := &companyRules{fills: true, on: map[rulehooks.Moment]answer{
		rulehooks.Create: fillsIn(map[string]any{"note": "Call first"}), rulehooks.Update: fillsIn(map[string]any{"note": "Call again"}),
	}}
	svc, repo, _ := underTest(t, rules)
	ctx, saved := db.ContextWithCommitHooks(db.ContextWithTx(context.Background(), &savepointsOnly{}))
	order, err := svc.Create(ctx, map[string]any{"quantity": 2.0})
	if err != nil {
		t.Fatal(err)
	}
	id, _ := order["id"].(string)
	if _, err := svc.Update(ctx, id, map[string]any{"quantity": 3.0}); err != nil {
		t.Fatal(err)
	}
	if len(rules.kept) != 0 {
		t.Fatalf("kept %v before anything is saved", rules.kept)
	}
	saved.Run()
	if row := stored(t, repo, id); row["note"] != "Call again" || !slices.Equal(rules.kept, []string{"create", "update"}) {
		t.Fatalf("kept %v of an order that reads %v", rules.kept, row)
	}
}

// The module prepares the record again with what the rule filled in, so what
// follows from a field follows from it here too.
func TestWhatARuleFillsInGoesThroughTheModule(t *testing.T) {
	for name, tc := range map[string]struct {
		set    map[string]any
		asked  []string
		status int
		says   string
		want   map[string]any
	}{
		"a quantity": {map[string]any{"quantity": 3.0}, []string{"create", "create again"}, 0, "", map[string]any{"quantity": 3.0, "total": 30.0}},
		"what is there already": {map[string]any{"quantity": 2.0, "status": "draft"}, []string{"create"}, 0, "",
			map[string]any{"quantity": 2.0, "total": 20.0}},
		"what the module refuses": {map[string]any{"priority": "rush"}, []string{"create"}, http.StatusServiceUnavailable,
			`"House rule" fills in something that cannot be saved here: day is required for a rush order.`, nil},
		"a closed field": {map[string]any{"balance": 5.0}, []string{"create"}, http.StatusServiceUnavailable, `"balance" is a field only its module writes`, nil},
	} {
		rules := &companyRules{fills: true, on: map[rulehooks.Moment]answer{rulehooks.Create: fillsIn(tc.set)}}
		svc, repo, _ := underTest(t, rules)
		row, err := svc.Create(context.Background(), map[string]any{"quantity": 2.0})
		if apperr.HTTPStatus(err) != tc.status && tc.status != 0 || (tc.status == 0) != (err == nil) || (err != nil && !strings.Contains(apperr.ClientMessage(err), tc.says)) {
			t.Errorf("%s: %v, want %d %q", name, err, tc.status, tc.says)
		}
		if !slices.Equal(rules.asked, tc.asked) {
			t.Errorf("%s: asked %v, want %v", name, rules.asked, tc.asked)
		}
		if err != nil {
			if n, _ := repo.Count(context.Background(), ruled, nil); n != 0 {
				t.Errorf("%s: the record was stored", name)
			}
			continue
		}
		for field, value := range tc.want {
			if saved := stored(t, repo, row["id"].(string)); saved[field] != value {
				t.Errorf("%s: saved %v, want %s %v", name, saved, field, value)
			}
		}
		if len(rules.ids) == 2 && (rules.ids[0] != rules.ids[1] || rules.ids[0] != row["id"]) {
			t.Errorf("%s: the decision is kept with %v, the record is %v", name, rules.ids, row["id"])
		}
	}
}

func TestARuleSeesAnEditBesideWhatWasThere(t *testing.T) {
	seed := map[string]any{"id": "o1", "status": "draft", "quantity": 2.0, "total": 20.0, "note": "call"}
	everything := func(answers answer) *companyRules {
		return &companyRules{on: map[rulehooks.Moment]answer{rulehooks.Update: answers, rulehooks.Status: answers, rulehooks.Void: answers}}
	}
	for name, tc := range map[string]struct {
		ctx   context.Context
		patch map[string]any
		asked []string
	}{
		"an edit":                            {context.Background(), map[string]any{"quantity": 3.0}, []string{"update"}},
		"a save that changes nothing":        {context.Background(), map[string]any{"quantity": 2.0, "note": "call"}, nil},
		"a move of the status":               {context.Background(), map[string]any{"status": "confirmed"}, []string{"status"}},
		"both":                               {context.Background(), map[string]any{"status": "confirmed", "note": "x"}, []string{"update", "status"}},
		"a void through a save":              {context.Background(), map[string]any{"status": "voided"}, []string{"void", "status"}},
		"what its module notes on it":        {WithModuleWrite(context.Background()), map[string]any{"note": "x"}, nil},
		"a status its module moves":          {WithModuleWrite(context.Background()), map[string]any{"status": "confirmed", "note": "x"}, []string{"status"}},
		"a change its caller announces":      {WithOwnRecordEvent(context.Background()), map[string]any{"status": "confirmed"}, nil},
		"a status in other letters is a new": {context.Background(), map[string]any{"status": "Voided"}, []string{"void", "status"}},
	} {
		rules := everything(fine)
		svc, _, _ := underTest(t, rules, seed)
		if _, err := svc.Update(tc.ctx, "o1", tc.patch); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if !slices.Equal(rules.asked, tc.asked) {
			t.Errorf("%s: asked %v, want %v", name, rules.asked, tc.asked)
		}
	}

	rules := everything(fine)
	svc, _, _ := underTest(t, rules, seed)
	if _, err := svc.Update(context.Background(), "o1", map[string]any{"quantity": 3.0, "status": "confirmed"}); err != nil {
		t.Fatal(err)
	}
	status := rules.facts[1]
	before, _ := status[rulehooks.FactBefore].(map[string]any)
	if status["total"] != 30.0 || before["total"] != 20.0 || status["note"] != "call" ||
		status[rulehooks.FactOldStatus] != "draft" || status[rulehooks.FactNewStatus] != "confirmed" ||
		!reflect.DeepEqual(status[rulehooks.FactChanged], []string{"quantity", "status", "total"}) {
		t.Errorf("the rule on the status is given %v", status)
	}

	rules = everything(refused)
	svc, repo, outbox := underTest(t, rules, seed)
	if _, err := svc.Update(context.Background(), "o1", map[string]any{"quantity": 3.0}); apperr.HTTPStatus(err) != http.StatusUnprocessableEntity {
		t.Errorf("a refused edit: %v", err)
	}
	if row := stored(t, repo, "o1"); row["quantity"] != 2.0 || len(outbox.events) != 0 {
		t.Errorf("a refused edit left %v and announced %v", row, outbox.events)
	}
}

// The rule on edits and the rule on the status may both fill something in; the
// later one wins, and an error names the one that filled in last.
func TestTwoRulesOnOneSaveBothFillIn(t *testing.T) {
	rules := &companyRules{fills: true, on: map[rulehooks.Moment]answer{
		rulehooks.Update: fillsIn(map[string]any{"note": "edited", "quantity": 4.0}),
		rulehooks.Status: fillsIn(map[string]any{"note": "confirmed"}),
	}}
	svc, repo, _ := underTest(t, rules, map[string]any{"id": "o1", "status": "draft", "quantity": 2.0, "total": 20.0, "note": "call"})
	if _, err := svc.Update(context.Background(), "o1", map[string]any{"status": "confirmed", "note": "x"}); err != nil {
		t.Fatal(err)
	}
	if row := stored(t, repo, "o1"); row["note"] != "confirmed" || row["quantity"] != 4.0 || row["total"] != 40.0 || row["status"] != "confirmed" {
		t.Errorf("saved %v", row)
	}
	if want := []string{"update", "status", "update again", "status again"}; !slices.Equal(rules.asked, want) {
		t.Errorf("asked %v, want %v", rules.asked, want)
	}
}

func TestARuleOnTheLifeOfARecord(t *testing.T) {
	act := map[string]func(*CRUDService) error{
		"archive": func(s *CRUDService) error { _, err := s.Archive(context.Background(), "o1"); return err },
		"restore": func(s *CRUDService) error { _, err := s.Restore(context.Background(), "o1"); return err },
		"void":    func(s *CRUDService) error { _, err := s.Void(context.Background(), "o1"); return err },
		"delete":  func(s *CRUDService) error { return s.Delete(context.Background(), "o1") },
	}
	seed := map[string]any{"id": "o1", "status": "confirmed", "total": 20.0}
	for action, do := range act {
		moment := rulehooks.Moment(action)
		rules := &companyRules{on: map[rulehooks.Moment]answer{moment: refused}}
		svc, repo, outbox := underTest(t, rules, seed)
		if err := do(svc); apperr.HTTPStatus(err) != http.StatusUnprocessableEntity {
			t.Errorf("a refused %s: %v", action, err)
		}
		if row := stored(t, repo, "o1"); !reflect.DeepEqual(row, seed) || len(outbox.events) != 0 {
			t.Errorf("a refused %s left %v and announced %v", action, row, outbox.events)
		}
		if got := rules.facts[0]; got["total"] != 20.0 || got["status"] != "confirmed" {
			t.Errorf("a rule on %s is given %v", action, got)
		}
		rules.on[moment] = fine
		if err := do(svc); err != nil || len(outbox.events) != 1 || len(rules.asked) != 2 {
			t.Errorf("an allowed %s: %v, announced %d, asked %v", action, err, len(outbox.events), rules.asked)
		}
	}

	rules := &companyRules{on: map[rulehooks.Moment]answer{rulehooks.Void: fine, rulehooks.Status: refused}}
	svc, repo, _ := underTest(t, rules, seed)
	if err := act["void"](svc); apperr.HTTPStatus(err) != http.StatusUnprocessableEntity || stored(t, repo, "o1")["status"] != "confirmed" {
		t.Errorf("a void the rule on the status refuses: %v", err)
	}
	if got := rules.facts[1]; got["status"] != "voided" || got[rulehooks.FactOldStatus] != "confirmed" || got[rulehooks.FactNewStatus] != "voided" {
		t.Errorf("the rule on the status sees a void as %v", got)
	}
}

// A delete whose caller announces it is judged at that announcement, once.
func TestADeleteIsAskedAboutOnce(t *testing.T) {
	rules := &companyRules{on: map[rulehooks.Moment]answer{rulehooks.Delete: fine}}
	svc, _, _ := underTest(t, rules, map[string]any{"id": "o1"})
	if err := svc.Delete(WithOwnRecordEvent(context.Background()), "o1"); err != nil || len(rules.asked) != 0 {
		t.Errorf("asked %v before its caller announced it (%v)", rules.asked, err)
	}
}

func TestNoWriteGoesAheadWhileTheRulesAreUnknown(t *testing.T) {
	rules := &companyRules{broken: errors.New("connection lost")}
	svc, repo, _ := underTest(t, rules, map[string]any{"id": "o1", "status": "draft"})
	_, created := svc.Create(context.Background(), map[string]any{"id": "o2"})
	_, updated := svc.Update(context.Background(), "o1", map[string]any{"note": "x"})
	_, voided := svc.Void(context.Background(), "o1")
	for name, err := range map[string]error{"create": created, "update": updated, "void": voided, "delete": svc.Delete(context.Background(), "o1")} {
		if apperr.HTTPStatus(err) != http.StatusServiceUnavailable {
			t.Errorf("%s: %v", name, err)
		}
	}
	if n, _ := repo.Count(context.Background(), ruled, nil); n != 1 || stored(t, repo, "o1")["status"] != "draft" {
		t.Error("a write went ahead")
	}
}

// Every write of every company passes here, and most companies have no rule on
// most records.
func TestAWriteWithoutARuleReadsNothingMore(t *testing.T) {
	reads := func(rules *companyRules, do func(*CRUDService) error) int {
		svc, repo, _ := underTest(t, rules, map[string]any{"id": "o1", "status": "draft"})
		if rules == nil {
			svc.WithRules(nil)
		}
		if err := do(svc); err != nil {
			t.Fatal(err)
		}
		return repo.reads
	}
	elsewhere := &companyRules{on: map[rulehooks.Moment]answer{}}
	for name, do := range map[string]func(*CRUDService) error{
		"create": func(s *CRUDService) error {
			_, err := s.Create(context.Background(), map[string]any{"note": "x"})
			return err
		},
		"update": func(s *CRUDService) error {
			_, err := s.Update(context.Background(), "o1", map[string]any{"note": "x"})
			return err
		},
		"archive": func(s *CRUDService) error { _, err := s.Archive(context.Background(), "o1"); return err },
		"delete":  func(s *CRUDService) error { return s.Delete(context.Background(), "o1") },
	} {
		if without, with := reads(nil, do), reads(elsewhere, do); with != without {
			t.Errorf("%s: %d reads of the record without a judge, %d with one that has no rule here", name, without, with)
		}
	}
}

// What a hook wants done after the commit belongs to the attempt that is kept.
func TestTheFirstAttemptLeavesNothingBehind(t *testing.T) {
	rules := &companyRules{fills: true, on: map[rulehooks.Moment]answer{rulehooks.Create: fillsIn(map[string]any{"note": "filled in"})}}
	svc, _, _ := underTest(t, rules)
	var told []any
	svc.cfg.BeforeCreate = func(ctx context.Context, data map[string]any) error {
		note := data["note"]
		db.AfterCommit(ctx, func() { told = append(told, note) })
		return nil
	}
	ctx, hooks := db.ContextWithCommitHooks(db.ContextWithTx(context.Background(), &savepointsOnly{}))
	if _, err := svc.Create(ctx, map[string]any{"note": "as sent"}); err != nil {
		t.Fatal(err)
	}
	hooks.Run()
	if !reflect.DeepEqual(told, []any{"filled in"}) {
		t.Errorf("after the commit %v was told, want only the note that was saved", told)
	}
}

func TestTheStatusOfARecordIsWhereItsModuleKeepsIt(t *testing.T) {
	Register("RuledStaff", NewCRUDService(EntityConfig{EntityName: "RuledStaff", StatusField: "employment_status"},
		NewCRUDPort(testutil.NewMockEntityRepository()), nil, nil, &lifecycleOutbox{}, testutil.NoOpTxManager{}))
	for name, tc := range map[string]struct {
		entity string
		row    map[string]any
		want   string
	}{
		"its own field":            {"RuledStaff", map[string]any{"employment_status": "on_leave", "status": "x", "is_active": true}, "on_leave"},
		"its own field, empty":     {"RuledStaff", map[string]any{"is_active": true}, ""},
		"the usual field":          {ruled, map[string]any{"status": "draft", "is_active": false}, "draft"},
		"switched off":             {ruled, map[string]any{"is_active": false}, "inactive"},
		"switched on, as text":     {ruled, map[string]any{"is_active": "true"}, "active"},
		"no status of any kind":    {ruled, map[string]any{"name": "x"}, ""},
		"a type without a service": {"NoSuchRecord", map[string]any{"status": "open"}, "open"},
	} {
		if got := StatusOf(tc.entity, tc.row); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
	for name, tc := range map[string]struct {
		entity string
		fields []string
		want   string
	}{
		"its own field":                {"RuledStaff", []string{"name", "employment_status", "is_active"}, "employment_status"},
		"its own field is not there":   {"RuledStaff", []string{"status", "is_active"}, ""},
		"the usual field":              {ruled, []string{"is_active", "status"}, "status"},
		"switched on and off":          {ruled, []string{"is_active"}, "is_active"},
		"no status of any kind":        {ruled, []string{"name"}, ""},
		"the usual one without module": {"NoSuchRecord", []string{"status"}, "status"},
	} {
		if got := StatusField(tc.entity, func(field string) bool { return slices.Contains(tc.fields, field) }); got != tc.want {
			t.Errorf("%s: the status is kept in %q, want %q", name, got, tc.want)
		}
	}
}

// A module that writes a record past the service announces it, and is judged
// there with the record as it was.
func TestARuleIsAskedAboutAnAnnouncedStatus(t *testing.T) {
	rules := &companyRules{on: map[rulehooks.Moment]answer{rulehooks.Status: refused}}
	svc, _, outbox := underTest(t, rules)
	registry := DefaultRegistry()
	SetDefaultRegistryForTest(nil)
	t.Cleanup(func() { SetDefaultRegistryForTest(registry) })
	Register(ruled, svc)
	ctx := db.ContextWithTx(context.Background(), &savepointsOnly{})
	before := map[string]any{"id": "o1", "status": "draft", "note": "call"}
	if err := PublishStatusChange(ctx, ruled, "o1", before, map[string]any{"status": "confirmed", "note": "x"}); apperr.HTTPStatus(err) != http.StatusUnprocessableEntity {
		t.Fatalf("a refused move: %v", err)
	}
	got := rules.facts[0]
	was, _ := got[rulehooks.FactBefore].(map[string]any)
	if len(outbox.events) != 0 || was["note"] != "call" || got["note"] != "x" || !reflect.DeepEqual(got[rulehooks.FactChanged], []string{"note", "status"}) {
		t.Errorf("the rule is given %v; announced %v", got, outbox.events)
	}
	if err := PublishCreated(ctx, ruled, "o2", map[string]any{"status": "draft"}); err != nil || len(outbox.events) != 1 {
		t.Errorf("a new record no rule stands before: %v", err)
	}
	if change, _ := events.RecordChangeOf(outbox.events[0]); change != events.RecordCreated {
		t.Errorf("announced as %q", change)
	}
}
