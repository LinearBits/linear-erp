package rulehooks

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"strings"
	"sync"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/recordfields"
)

// Rule is a rule a company has live on a hook.
type Rule struct {
	Key   string
	Title string
	// Reads are the names the rule reads: "total", "customer.tier". It is
	// given these and nothing else, so what is kept of its decision is what it
	// decided by. Open marks a rule that may read anything.
	Reads []string
	Open  bool
	// Sets are the fields its answers can fill in, without "set.".
	Sets []string
}

// Rules are the live rules of every company. The workflow module provides them.
type Rules interface {
	// Live lists the keys of the hook rules live for the company of ctx.
	Live(ctx context.Context) (map[string]struct{}, error)
	// Describe is the live rule of key, or ErrOff.
	Describe(ctx context.Context, key string) (Rule, error)
	// Run answers the question by the rule of key. An empty answer means that
	// nothing in the rule matched; ErrOff that there is no such rule any more.
	Run(ctx context.Context, key string, question Question) (map[string]any, error)
}

// ErrOff is the answer for a rule that was turned off since it was listed as
// live. It has no objection then, like any other rule that is not there.
var ErrOff = errors.New("rulehooks: the rule is turned off")

// Question is one change put to a rule.
type Question struct {
	Facts map[string]any
	// About is the record the decision is kept with.
	About RecordRef
	// Again is the second look at a change this rule filled fields in on. It
	// says whether the change may still go ahead, so it is a decision of its
	// own only when it may not.
	Again bool
}

// RecordRef names the record a decision is about, empty for an action that is
// about none.
type RecordRef struct {
	Entity string
	ID     string
}

// Records reads one record of the company of ctx, whoever asks.
type Records interface {
	Get(ctx context.Context, entity, id string) (map[string]any, error)
}

// Config is what a Judge works with.
type Config struct {
	Records Records
	// Fields lists the fields of a record type.
	Fields func(ctx context.Context, entity string) ([]recordfields.Field, error)
	// Custom lists the fields the company of ctx added to a record type, by
	// the names a rule reads them under ("custom_fields.delivery_area").
	Custom func(ctx context.Context, entity string) ([]recordfields.Field, error)
	// Zone is the time zone of the company of ctx.
	Zone func(ctx context.Context) *time.Location
	// Write fills fields in on a record a module has just made, as an edit of
	// it would, in the same transaction.
	Write func(ctx context.Context, entity, id string, fields map[string]any) error
	Now   func() time.Time
}

// Judge asks a company's live rules about a change before it is made. A nil
// Judge, or one without rules, has no objection to anything.
type Judge struct {
	cfg Config

	mu    sync.RWMutex
	rules Rules
}

// New returns a judge that has no rules until Use gives it some.
func New(cfg Config) *Judge { return &Judge{cfg: cfg} }

// Reading is the judge with records read through reader. The editor tries a
// rule on what its author may see, and never shows more.
func (j *Judge) Reading(reader Records) *Judge {
	if j == nil {
		return nil
	}
	cfg := j.cfg
	cfg.Records = reader
	return &Judge{cfg: cfg, rules: j.source()}
}

// Fields lists the fields of a record type with the ones the company added,
// under the names a rule reads them by.
func (j *Judge) Fields(ctx context.Context, entity string) ([]recordfields.Field, error) {
	return j.known(ctx, entity)
}

// Use sets where the live rules come from.
func (j *Judge) Use(rules Rules) {
	if j == nil {
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	j.rules = rules
}

func (j *Judge) source() Rules {
	if j == nil {
		return nil
	}
	j.mu.RLock()
	defer j.mu.RUnlock()
	return j.rules
}

// Live says which hooks of one record type have a live rule.
type Live map[Moment]struct{}

// Has reports a live rule on the moment.
func (l Live) Has(moment Moment) bool {
	_, ok := l[moment]
	return ok
}

// On lists the moments of a record type with a live rule.
func (j *Judge) On(ctx context.Context, entity string) (Live, error) {
	rules := j.source()
	if rules == nil {
		return nil, nil
	}
	keys, err := rules.Live(ctx)
	if err != nil || len(keys) == 0 {
		return nil, err
	}
	var live Live
	for _, moment := range Moments() {
		if _, ok := keys[Record(entity, moment).Key()]; ok {
			if live == nil {
				live = Live{}
			}
			live[moment] = struct{}{}
		}
	}
	return live, nil
}

// Has reports whether hook has a live rule.
func (j *Judge) Has(ctx context.Context, hook Hook) (bool, error) {
	rules := j.source()
	if rules == nil {
		return false, nil
	}
	keys, err := rules.Live(ctx)
	if err != nil {
		return false, err
	}
	_, ok := keys[hook.Key()]
	return ok, nil
}

// Describe is the live rule on hook. One that is off reads and fills in
// nothing.
func (j *Judge) Describe(ctx context.Context, hook Hook) (Rule, error) {
	rules := j.source()
	if rules == nil {
		return Rule{Key: hook.Key()}, nil
	}
	rule, err := rules.Describe(ctx, hook.Key())
	if errors.Is(err, ErrOff) {
		return Rule{Key: hook.Key()}, nil
	}
	return rule, err
}

// Ask puts the live rule on hook to the subject. An error is the refusal the
// caller reads, or says that the rule could not run; the change is not made in
// either case. The caller has checked that hook has a live rule.
func (j *Judge) Ask(ctx context.Context, hook Hook, subject Subject) (Verdict, error) {
	rules := j.source()
	if rules == nil {
		return Verdict{}, nil
	}
	rule, err := rules.Describe(ctx, hook.Key())
	if errors.Is(err, ErrOff) {
		return Verdict{}, nil
	}
	if err != nil {
		return Verdict{}, failed(Rule{Key: hook.Key(), Title: hook.Key()}, err)
	}
	facts, err := j.Facts(ctx, hook, rule, subject)
	if err != nil {
		return Verdict{}, failed(rule, err)
	}
	output, err := rules.Run(ctx, rule.Key, Question{Facts: facts, About: aboutOf(hook, subject), Again: subject.Again})
	if errors.Is(err, ErrOff) {
		return Verdict{}, nil
	}
	if err != nil {
		return Verdict{}, failed(rule, err)
	}
	return Weigh(ctx, rule, output)
}

func aboutOf(hook Hook, s Subject) RecordRef {
	entity := hook.Entity
	if hook.Function != "" {
		entity = s.Entity
	}
	id := conv.AsString(s.Record["id"])
	if entity == "" || strings.TrimSpace(id) == "" {
		return RecordRef{}
	}
	return RecordRef{Entity: canonicalName(entity), ID: id}
}

type settledKey struct{}

// Settled marks ctx for announcing a change that has been decided on: the
// entity service asked the rules before it wrote the record, and a posting
// follows from a document that was judged itself.
func Settled(ctx context.Context) context.Context {
	return context.WithValue(ctx, settledKey{}, true)
}

func settled(ctx context.Context) bool {
	done, _ := ctx.Value(settledKey{}).(bool)
	return done
}

// announced judges a record change a module wrote itself and now announces.
// The announcement is stored in the write's own transaction, so a refusal
// here undoes the write. One made after the write was committed comes too late
// to be refused.
func (j *Judge) announced(ctx context.Context, event *events.Event) error {
	change, newStatus := events.RecordChangeOf(*event)
	if change == "" || settled(ctx) || db.TxFromContext(ctx) == nil {
		return nil
	}
	entity := entitypolicy.NormalizeEntity(conv.CoalesceString(event.Payload["entity_type"], event.Payload["entity_name"]))
	if entity == "" || !Open(entity) {
		return nil
	}
	moment := Status
	if change == events.RecordCreated {
		moment = Create
	} else if newStatus == "" {
		return nil
	}
	live, err := j.On(ctx, entity)
	if err != nil || !live.Has(moment) {
		return err
	}
	subject := Subject{Record: maps.Clone(event.Payload)}
	if moment == Status {
		subject.NewStatus = newStatus
		subject.OldStatus = conv.AsString(event.Payload[events.PayloadOldStatus])
		subject.Before = map[string]any{"status": subject.OldStatus}
	}
	if err := j.complete(ctx, entity, event.EntityID, subject.Record); err != nil {
		return err
	}
	verdict, err := j.Ask(ctx, Record(entity, moment), subject)
	if err != nil || len(verdict.Set) == 0 || j.cfg.Write == nil {
		return err
	}
	if err := j.cfg.Write(Settled(ctx), entity, event.EntityID, verdict.Set); err != nil {
		return err
	}
	maps.Copy(event.Payload, verdict.Set)
	return nil
}

// complete adds the stored columns an announcement leaves out, so a rule sees
// the same record whoever made it.
func (j *Judge) complete(ctx context.Context, entity, id string, record map[string]any) error {
	if j.cfg.Records == nil || strings.TrimSpace(id) == "" {
		return nil
	}
	row, err := j.cfg.Records.Get(ctx, entity, id)
	if apperr.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for name, value := range row {
		if said, told := record[name]; !told || said == nil {
			record[name] = value
		}
	}
	return nil
}

// Outbox returns writer with every record change it is given put to the rules
// first. Every module writes its events through it.
func (j *Judge) Outbox(writer events.OutboxWriter) events.OutboxWriter {
	judged := judgedOutbox{next: writer, judge: j}
	if batch, ok := writer.(events.BatchOutboxWriter); ok {
		return &judgedBatchOutbox{judgedOutbox: judged, batch: batch}
	}
	return &judged
}

type judgedOutbox struct {
	next  events.OutboxWriter
	judge *Judge
}

func (o *judgedOutbox) Enqueue(ctx context.Context, event events.Event) error {
	if err := o.ask(ctx, &event); err != nil {
		return err
	}
	return o.next.Enqueue(ctx, event)
}

func (o *judgedOutbox) ask(ctx context.Context, event *events.Event) error {
	err := o.judge.announced(ctx, event)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelInfo, "rulehooks.change_refused",
			slog.String("event_type", string(event.Type)),
			slog.String("entity_id", event.EntityID),
			logging.ErrorAttr(err),
		)
	}
	return err
}

type judgedBatchOutbox struct {
	judgedOutbox
	batch events.BatchOutboxWriter
}

func (o *judgedBatchOutbox) EnqueueBatch(ctx context.Context, batch []events.Event) error {
	for i := range batch {
		if err := o.ask(ctx, &batch[i]); err != nil {
			return err
		}
	}
	return o.batch.EnqueueBatch(ctx, batch)
}
