package rulehooks

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/recordfields"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// rulebook is the live rules of a company. A rule answers from what it is
// given.
type rulebook struct {
	rules map[Hook]func(facts map[string]any) (map[string]any, error)
	reads []string
	sets  []string
	// broken is the answer to who asks which rules are live.
	broken error
	// off are the rules turned off since they were listed.
	off   map[Hook]bool
	asked []question
}

type question struct {
	hook  Hook
	ctx   context.Context
	facts map[string]any
	about RecordRef
	again bool
}

func (b *rulebook) Live(context.Context) (map[string]struct{}, error) {
	live := map[string]struct{}{}
	for hook := range b.rules {
		live[hook.Key()] = struct{}{}
	}
	return live, b.broken
}

func (b *rulebook) Describe(_ context.Context, key string) (Rule, error) {
	hook, _ := Parse(key)
	if b.rules[hook] == nil || b.off[hook] {
		return Rule{}, ErrOff
	}
	return Rule{Key: key, Title: "Rule on " + key, Reads: b.reads, Open: b.reads == nil, Sets: b.sets}, nil
}

func (b *rulebook) Run(ctx context.Context, key string, q Question) (map[string]any, error) {
	hook, _ := Parse(key)
	b.asked = append(b.asked, question{hook, ctx, q.Facts, q.About, q.Again})
	return b.rules[hook](q.Facts)
}

func (b *rulebook) moments() []string {
	var out []string
	for _, q := range b.asked {
		name := string(q.hook.Moment)
		if q.again {
			name += " again"
		}
		out = append(out, name)
	}
	return out
}

func says(output map[string]any) func(map[string]any) (map[string]any, error) {
	return func(map[string]any) (map[string]any, error) { return output, nil }
}

var (
	yes = says(map[string]any{})
	no  = says(map[string]any{"allowed": false, "message": "Not today."})
)

// judging is a judge with rules, and what it writes on a record.
func judging(records Records, rules *rulebook, writes *[]map[string]any) *Judge {
	cfg := judgeOf(records).cfg
	cfg.Write = func(ctx context.Context, entity, id string, fields map[string]any) (map[string]any, error) {
		if !settled(ctx) {
			return nil, errors.New("the write of what a rule filled in would be judged as a change of its own")
		}
		if fields["priority"] == "impossible" {
			return nil, apperr.Validation("priority must be low, normal or high")
		}
		*writes = append(*writes, fields)
		row, err := records.Get(ctx, entity, id)
		maps.Copy(row, fields)
		return row, err
	}
	j := New(cfg)
	j.Use(rules)
	return j
}

type openTx struct{ pgx.Tx }

func inTx(ctx context.Context) context.Context { return db.ContextWithTx(ctx, openTx{}) }

// letters is an outbox that keeps what it is given.
type letters struct{ kept []events.Event }

func (l *letters) Enqueue(_ context.Context, event events.Event) error {
	l.kept = append(l.kept, event)
	return nil
}

func (l *letters) EnqueueBatch(_ context.Context, batch []events.Event) error {
	l.kept = append(l.kept, batch...)
	return nil
}

// payload is what an event says of a record: its type and its row.
func payload(entity string, row map[string]any) map[string]any {
	out := map[string]any{"entity_type": entity}
	maps.Copy(out, row)
	return out
}

func orderEvent(change, oldStatus, newStatus string, row map[string]any) events.Event {
	return events.Event{
		Type: "order.changed", TenantID: "t1", CompanyID: "c1", EntityID: "o1",
		Payload: events.MarkRecordChange(payload("SalesOrder", row), change, oldStatus, newStatus),
	}
}

func orders() *shelf {
	records := stored()
	records.rows["salesorder/o1"] = map[string]any{"id": "o1", "status": "draft", "total": 80, "priority": "normal", "customer_id": "c1", "version": 3}
	return records
}

func TestAJudgeWithoutRulesObjectsToNothing(t *testing.T) {
	ctx := inTx(caller("cashier"))
	for name, j := range map[string]*Judge{"none": nil, "without rules": judgeOf(nil), "nothing live": judging(orders(), &rulebook{}, nil)} {
		if live, err := j.On(ctx, "SalesOrder"); err != nil || live.Has(Create) {
			t.Errorf("%s: live %v, %v", name, live, err)
		}
		if live, err := j.Has(ctx, Action("approveSalesOrder")); err != nil || live {
			t.Errorf("%s: an action has a rule: %v, %v", name, live, err)
		}
		out := &letters{}
		if err := j.Outbox(out).Enqueue(ctx, orderEvent(events.RecordCreated, "", "draft", nil)); err != nil || len(out.kept) != 1 {
			t.Errorf("%s: the event was not kept: %v", name, err)
		}
	}
}

// Nobody knows then what the company's rules say, so nothing is let through.
func TestNoChangeGoesAheadWhileTheRulesCannotBeRead(t *testing.T) {
	rules := &rulebook{broken: errors.New("connection lost")}
	j := judging(orders(), rules, nil)
	ctx, out := inTx(caller("cashier")), &letters{}
	_, on := j.On(ctx, "SalesOrder")
	_, has := j.Has(ctx, Action("approveSalesOrder"))
	for name, err := range map[string]error{
		"a write": on, "an action": has, "a change a module announces": j.Outbox(out).Enqueue(ctx, orderEvent(events.RecordCreated, "", "draft", nil)),
	} {
		if apperr.HTTPStatus(err) != http.StatusServiceUnavailable || strings.Contains(apperr.ClientMessage(err), "connection") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(out.kept) != 0 {
		t.Error("the event was kept although the change could not be judged")
	}
}

func TestARuleTurnedOffMeanwhileHasNoObjection(t *testing.T) {
	hook := Record("SalesOrder", Create)
	for name, rules := range map[string]*rulebook{
		"before it is read": {rules: map[Hook]func(map[string]any) (map[string]any, error){hook: no}, off: map[Hook]bool{hook: true}},
		"before it runs": {rules: map[Hook]func(map[string]any) (map[string]any, error){
			hook: func(map[string]any) (map[string]any, error) { return nil, ErrOff },
		}},
	} {
		verdict, err := judging(orders(), rules, nil).Ask(caller("cashier"), hook, Subject{Record: map[string]any{"total": 5}})
		if err != nil || verdict.Set != nil {
			t.Errorf("turned off %s: %v, %v", name, verdict, err)
		}
		if fills, err := judging(orders(), &rulebook{}, nil).Fills(caller("cashier"), hook); fills || err != nil {
			t.Errorf("turned off %s: fills in fields: %v, %v", name, fills, err)
		}
	}
}

func TestADecisionIsKeptWithItsRecord(t *testing.T) {
	create, approve := Record("SalesOrder", Create), Action("approveSalesOrder")
	rules := &rulebook{rules: map[Hook]func(map[string]any) (map[string]any, error){create: yes, approve: yes}}
	j := judging(orders(), rules, nil)
	row := map[string]any{"id": "o1"}
	for _, ask := range []struct {
		hook    Hook
		subject Subject
		want    RecordRef
	}{
		{create, Subject{Record: row}, RecordRef{"salesorder", "o1"}},
		{approve, Subject{Entity: "SalesOrder", Record: row}, RecordRef{"salesorder", "o1"}},
		{approve, Subject{Entity: "SalesOrder", Request: map[string]any{"id": "o1"}}, RecordRef{}},
		{approve, Subject{Record: row}, RecordRef{}},
	} {
		if _, err := j.Ask(caller("cashier"), ask.hook, ask.subject); err != nil {
			t.Fatal(err)
		}
		if got := rules.asked[len(rules.asked)-1].about; got != ask.want {
			t.Errorf("%s about %+v is kept with %+v, want %+v", ask.hook.Key(), ask.subject, got, ask.want)
		}
	}
}

func TestARuleThatBreaksStopsTheChange(t *testing.T) {
	hook := Record("SalesOrder", Create)
	rules := &rulebook{reads: []string{"customer.tier"}, rules: map[Hook]func(map[string]any) (map[string]any, error){
		hook: func(map[string]any) (map[string]any, error) { return nil, errors.New("engine: opcode compare") },
	}}
	j := judging(orders(), rules, nil)
	for name, record := range map[string]map[string]any{
		"while it runs":                  {"customer_id": "c1"},
		"while its customer is read for": {"customer_id": "unreachable"},
	} {
		_, err := j.Ask(caller("cashier"), hook, Subject{Record: record})
		if apperr.HTTPStatus(err) != http.StatusServiceUnavailable || !strings.Contains(apperr.ClientMessage(err), `"Rule on record.salesorder.create"`) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A module that writes a record itself announces it. The announcement is part
// of the write's transaction, so a refusal there undoes the write.
func TestAChangeAModuleAnnouncesIsJudged(t *testing.T) {
	refuse := func(moments ...Moment) *rulebook {
		rules := &rulebook{rules: map[Hook]func(map[string]any) (map[string]any, error){}}
		for _, moment := range Moments() {
			rules.rules[Record("SalesOrder", moment)] = yes
			if slices.Contains(moments, moment) {
				rules.rules[Record("SalesOrder", moment)] = no
			}
		}
		return rules
	}
	ctx := inTx(caller("cashier"))
	row := map[string]any{"id": "o1", "total": 80}
	for name, tc := range map[string]struct {
		ctx     context.Context
		event   events.Event
		refuses []Moment
		asked   []string
		refused bool
	}{
		"a new record":                 {ctx, orderEvent(events.RecordCreated, "", "draft", row), []Moment{Create}, []string{"create"}, true},
		"a new record that may be":     {ctx, orderEvent(events.RecordCreated, "", "draft", row), []Moment{Status}, []string{"create"}, false},
		"a move of the status":         {ctx, orderEvent(events.RecordUpdated, "draft", "confirmed", row), []Moment{Status}, []string{"status"}, true},
		"a void":                       {ctx, orderEvent(events.RecordUpdated, "confirmed", "voided", row), []Moment{Void, Status}, []string{"void"}, true},
		"a void, and its status":       {ctx, orderEvent(events.RecordUpdated, "confirmed", "voided", row), []Moment{Status}, []string{"void", "status"}, true},
		"a record that goes":           {ctx, orderEvent(events.RecordDeleted, "", "", row), []Moment{Delete}, []string{"delete"}, true},
		"what a module writes itself":  {ctx, orderEvent(events.RecordUpdated, "", "", row), []Moment{Update}, nil, false},
		"a change decided on already":  {Settled(ctx), orderEvent(events.RecordCreated, "", "draft", row), []Moment{Create}, nil, false},
		"a change made for good":       {caller("cashier"), orderEvent(events.RecordCreated, "", "draft", row), []Moment{Create}, nil, false},
		"news that is no change":       {ctx, events.Event{Type: "order.reminder", EntityID: "o1", Payload: payload("SalesOrder", row)}, []Moment{Create}, nil, false},
		"a record no rule stands with": {ctx, events.Event{EntityID: "a1", Payload: events.MarkRecordChange(payload("AuditLog", row), events.RecordCreated, "", "")}, []Moment{Create}, nil, false},
	} {
		out := &letters{}
		for kind, writer := range map[string]events.OutboxWriter{"one": struct{ events.OutboxWriter }{out}, "batch": out} {
			rules := refuse(tc.refuses...)
			outbox := judging(orders(), rules, nil).Outbox(writer)
			out.kept = nil
			var err error
			if batch, ok := outbox.(events.BatchOutboxWriter); ok {
				err = batch.EnqueueBatch(tc.ctx, []events.Event{{Type: "first"}, tc.event})
			} else {
				err = outbox.Enqueue(tc.ctx, tc.event)
			}
			if err != nil && len(out.kept) != 0 {
				t.Errorf("%s (%s): an event of a refused change was kept", name, kind)
			}
			if (err != nil) != tc.refused || (err != nil && apperr.HTTPStatus(err) != http.StatusUnprocessableEntity) {
				t.Errorf("%s (%s): %v, want it refused: %v", name, kind, err, tc.refused)
			}
			if got := rules.moments(); !slices.Equal(got, tc.asked) {
				t.Errorf("%s (%s): asked on %v, want %v", name, kind, got, tc.asked)
			}
		}
	}
}

// An event says what its module chose to say. The rule reads the whole record,
// as it is and as it was.
func TestARuleSeesTheWholeAnnouncedRecord(t *testing.T) {
	status := Record("SalesOrder", Status)
	rules := &rulebook{
		reads: []string{"id", "status", "total", "priority", "customer.tier", "old_status", "new_status", "before.status", "before.priority", "changed_fields", "entity_type"},
		rules: map[Hook]func(map[string]any) (map[string]any, error){status: yes},
	}
	records := orders()
	out := judging(records, rules, nil).Outbox(&letters{})
	before := maps.Clone(records.rows["salesorder/o1"])
	event := orderEvent(events.RecordUpdated, "draft", "confirmed", map[string]any{"status": "confirmed", "total": nil})
	records.rows["salesorder/o1"]["status"], records.rows["salesorder/o1"]["priority"] = "confirmed", "high"

	if err := out.Enqueue(inTx(caller("cashier")), event); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"id": "o1", "status": "confirmed", "total": 80.0, "priority": "high", "customer": map[string]any{"tier": "gold"},
		"old_status": "draft", "new_status": "confirmed", "before": map[string]any{"status": "draft"}, "changed_fields": []string{"status"},
	}
	if got := rules.asked[0].facts; !reflect.DeepEqual(got, want) {
		t.Errorf("the rule is given\n%v, want\n%v", got, want)
	}

	if err := out.Enqueue(WithBefore(inTx(caller("cashier")), before), event); err != nil {
		t.Fatal(err)
	}
	want["before"], want["changed_fields"] = map[string]any{"status": "draft", "priority": "normal"}, []string{"priority", "status"}
	if got := rules.asked[1].facts; !reflect.DeepEqual(got, want) {
		t.Errorf("with the record as it was, the rule is given\n%v, want\n%v", got, want)
	}
}

// A record that is deleted for good is gone by the time its module says so.
func TestARuleReadsADeletedRecordInItsAnnouncement(t *testing.T) {
	deleted := Record("SalesOrder", Delete)
	rules := &rulebook{reads: []string{"status", "total"}, rules: map[Hook]func(map[string]any) (map[string]any, error){deleted: no}}
	records := orders()
	delete(records.rows, "salesorder/o1")
	out := judging(records, rules, nil).Outbox(&letters{})
	event := orderEvent(events.RecordDeleted, "", "", map[string]any{"status": "draft", "total": "80"})

	if err := out.Enqueue(inTx(caller("cashier")), event); apperr.HTTPStatus(err) != http.StatusUnprocessableEntity {
		t.Fatalf("err = %v, want the rule to refuse", err)
	}
	if got, want := rules.asked[0].facts, (map[string]any{"status": "draft", "total": 80.0}); !reflect.DeepEqual(got, want) {
		t.Errorf("the rule is given %v, want %v", got, want)
	}
	event.EntityID = "unreachable"
	if err := out.Enqueue(inTx(caller("cashier")), event); err == nil || len(rules.asked) != 1 {
		t.Errorf("a record that could not be read went without its rule: %v", err)
	}
}

// A rule on a new record or a void compares nothing: the names of a move of
// the status mean nothing to it.
func TestOnlyAMoveOfTheStatusComparesTwoStates(t *testing.T) {
	rules := &rulebook{rules: map[Hook]func(map[string]any) (map[string]any, error){Record("SalesOrder", Create): yes, Record("SalesOrder", Void): yes}}
	out := judging(orders(), rules, nil).Outbox(&letters{})
	ctx := inTx(caller("cashier"))
	for _, event := range []events.Event{
		orderEvent(events.RecordCreated, "", "draft", map[string]any{"status": "draft"}),
		orderEvent(events.RecordUpdated, "confirmed", "voided", map[string]any{"status": "voided"}),
	} {
		if err := out.Enqueue(ctx, event); err != nil {
			t.Fatal(err)
		}
	}
	for _, q := range rules.asked {
		for _, name := range []string{FactBefore, FactChanged, FactOldStatus, FactNewStatus} {
			if _, told := q.facts[name]; told {
				t.Errorf("a rule on %s is given %q", q.hook.Moment, name)
			}
		}
	}
	if got := rules.asked[1].facts["status"]; got != "confirmed" {
		t.Errorf("a rule on a void sees the status %q, want the record as it was before it", got)
	}
}

// A job for a whole workspace announces changes in one company after another.
func TestAChangeIsJudgedByTheCompanyOfItsRecord(t *testing.T) {
	rules := &rulebook{rules: map[Hook]func(map[string]any) (map[string]any, error){Record("SalesOrder", Create): yes}}
	out := judging(orders(), rules, nil).Outbox(&letters{})
	for _, tc := range []struct {
		scope tenant.Scope
		want  string
	}{
		{tenant.Scope{TenantID: "t1"}, "c1"},
		{tenant.Scope{}, "c1"},
		{tenant.Scope{TenantID: "t1", CompanyID: "c2"}, "c2"},
		{tenant.Scope{TenantID: "t2"}, ""},
	} {
		if err := out.Enqueue(inTx(tenant.WithScope(context.Background(), tc.scope)), orderEvent(events.RecordCreated, "", "draft", nil)); err != nil {
			t.Fatal(err)
		}
		if got := tenant.FromContext(rules.asked[len(rules.asked)-1].ctx).CompanyID; got != tc.want {
			t.Errorf("work of %+v asks the rules of company %q, want %q", tc.scope, got, tc.want)
		}
	}
}

func TestARuleFillsInAnAnnouncedRecord(t *testing.T) {
	create := Record("SalesOrder", Create)
	fill := func(fields map[string]any) *rulebook {
		return &rulebook{rules: map[Hook]func(map[string]any) (map[string]any, error){
			create: func(facts map[string]any) (map[string]any, error) {
				if facts["priority"] == "forbidden" {
					return map[string]any{"allowed": false}, nil
				}
				return map[string]any{"set": fields}, nil
			},
			Record("SalesOrder", Void): says(map[string]any{"set": fields}),
		}}
	}
	event := func() events.Event {
		return orderEvent(events.RecordCreated, "", "draft", map[string]any{"id": "o1", "total": 80, "priority": "normal"})
	}
	ctx := inTx(caller("cashier"))
	for name, tc := range map[string]struct {
		fields  map[string]any
		written []map[string]any
		asked   []string
		status  int
		says    string
	}{
		"a field":            {map[string]any{"priority": "high"}, []map[string]any{{"priority": "high"}}, []string{"create", "create again"}, 0, ""},
		"what is there":      {map[string]any{"priority": "normal"}, nil, []string{"create"}, 0, ""},
		"the id":             {map[string]any{"id": "o2"}, nil, []string{"create"}, 0, ""},
		"a closed field":     {map[string]any{"total": 5.0}, nil, []string{"create"}, http.StatusServiceUnavailable, `"Rule on record.salesorder.create" fills in something that cannot be saved here`},
		"what is no value":   {map[string]any{"priority": "impossible"}, nil, []string{"create"}, http.StatusServiceUnavailable, "priority must be low, normal or high"},
		"what it then stops": {map[string]any{"priority": "forbidden"}, []map[string]any{{"priority": "forbidden"}}, []string{"create", "create again"}, http.StatusUnprocessableEntity, "does not allow this"},
	} {
		rules, out := fill(tc.fields), &letters{}
		var written []map[string]any
		err := judging(orders(), rules, &written).Outbox(out).Enqueue(ctx, event())
		if (tc.status == 0) != (err == nil) || (err != nil && (apperr.HTTPStatus(err) != tc.status || !strings.Contains(apperr.ClientMessage(err), tc.says))) {
			t.Errorf("%s: %v, want %d %q", name, err, tc.status, tc.says)
		}
		if !reflect.DeepEqual(written, tc.written) || !slices.Equal(rules.moments(), tc.asked) {
			t.Errorf("%s: wrote %v after asking %v, want %v after %v", name, written, rules.moments(), tc.written, tc.asked)
		}
	}

	rules, out := fill(map[string]any{"priority": "high"}), &letters{}
	var written []map[string]any
	if err := judging(orders(), rules, &written).Outbox(out).Enqueue(ctx, event()); err != nil {
		t.Fatal(err)
	}
	if got := out.kept[0].Payload; got["priority"] != "high" || got["total"] != 80 || got["version"] != nil {
		t.Errorf("the event goes out as %v, want it with the priority the record has now and no more fields than it had", got)
	}

	written = nil
	rules, out = fill(map[string]any{"priority": "high"}), &letters{}
	void := orderEvent(events.RecordUpdated, "draft", "voided", map[string]any{"id": "o1"})
	if err := judging(orders(), rules, &written).Outbox(out).Enqueue(ctx, void); err != nil || written != nil {
		t.Errorf("a rule on a void wrote %v (%v)", written, err)
	}
}

// The person did not enter what the rule filled in, so a plain "not valid"
// would be no help. What says already which rule it is stays as it is, and so
// does a fault of the server.
func TestAnErrorAboutWhatARuleFilledInNamesTheRule(t *testing.T) {
	hook := Record("SalesOrder", Create)
	j := judging(orders(), &rulebook{rules: map[Hook]func(map[string]any) (map[string]any, error){hook: yes}}, nil)
	ctx := caller("cashier")
	if err := j.Unfit(ctx, hook, nil); err != nil {
		t.Errorf("nothing wrong became %v", err)
	}
	fault := errors.New("connection lost")
	if err := j.Unfit(ctx, hook, fault); !errors.Is(err, fault) {
		t.Errorf("a fault of the server became %v", err)
	}
	refused := refusal(Rule{Key: "record.salesorder.status", Title: "Other"}, "No.")
	if err := j.Unfit(ctx, hook, refused); !errors.Is(err, refused) {
		t.Errorf("a refusal became %v", err)
	}
	err := j.Unfit(ctx, hook, apperr.Validation("priority is not valid."))
	want := `Your company's rule "Rule on record.salesorder.create" fills in something that cannot be saved here: priority is not valid. Correct the rule or turn it off, then try again.`
	if apperr.ClientMessage(err) != want {
		t.Errorf("reads %q, want %q", apperr.ClientMessage(err), want)
	}
	if err := j.Unfit(ctx, Record("SalesOrder", Update), apperr.Validation("no")); !strings.Contains(apperr.ClientMessage(err), `"When a sales order is changed"`) {
		t.Errorf("a rule turned off meanwhile is called %q", apperr.ClientMessage(err))
	}
}

func TestCustomValuesJoinTheOnesARecordHas(t *testing.T) {
	record := map[string]any{"total": 5, "custom_fields": map[string]any{"area": "north", "stops": 2}}
	filled := map[string]any{"priority": "high", "custom_fields": map[string]any{"stops": 3}}
	want := map[string]any{"total": 5, "priority": "high", "custom_fields": map[string]any{"area": "north", "stops": 3}}
	if got := WithFields(record, filled); !reflect.DeepEqual(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
	if len(record) != 2 || record["custom_fields"].(map[string]any)["stops"] != 2 {
		t.Errorf("the record itself was changed: %v", record)
	}
	if got := News(want, filled); len(got) != 0 {
		t.Errorf("a record that has everything already is given %v", got)
	}
	if got := News(record, filled); len(got) != 2 {
		t.Errorf("the news for %v is %v", record, got)
	}
	if got := WithFields(nil, filled); !reflect.DeepEqual(got, filled) {
		t.Errorf("no record with %v is %v", filled, got)
	}
}

func TestAReaderOfItsOwnChangesNothingForTheRest(t *testing.T) {
	rules := &rulebook{reads: []string{"customer.tier"}, rules: map[Hook]func(map[string]any) (map[string]any, error){Record("SalesOrder", Create): yes}}
	j := judging(orders(), rules, nil)
	empty := &shelf{}
	facts, err := j.Reading(empty).Facts(caller("cashier"), Record("SalesOrder", Create), Rule{Reads: rules.reads}, Subject{Record: map[string]any{"customer_id": "c1"}})
	if err != nil || len(facts) != 0 || len(empty.read) != 1 {
		t.Errorf("through its own reader the rule is given %v, %v", facts, err)
	}
	if fields, err := j.Fields(caller("cashier"), "Customer"); err != nil || len(fields) != 3 || fields[1].Kind != recordfields.Text {
		t.Errorf("fields %v, %v", fields, err)
	}
	if (*Judge)(nil).Reading(empty) != nil {
		t.Error("no judge became one")
	}
}
