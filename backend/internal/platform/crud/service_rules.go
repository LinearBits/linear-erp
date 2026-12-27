package crud

import (
	"context"
	"errors"
	"maps"
	"slices"

	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

// The company's own rules (platform/rulehooks) stand between what a module
// prepared and the write: they see the record as it is about to be saved, with
// the totals and statuses the module worked out, and the module's checks have
// passed. A rule may refuse the write or fill in fields. It never writes them
// past the module: the write is prepared again from the caller's input with
// those fields in it, so everything that follows from them follows here too.

// errFilledIn undoes a prepared write whose fields a rule filled in.
var errFilledIn = errors.New("crud: a rule filled in fields")

// attempt prepares a write from input and puts it to the rules. It returns the
// fields they fill in that the prepared record does not have already. again
// says that input holds what they filled in before.
type attempt func(ctx context.Context, input map[string]any, again bool) (filled map[string]any, err error)

// underRules runs try, and once more with what the rules filled in. The second
// outcome is only held to what they allow. fills says whether a live rule can
// fill in anything; without it nothing has to be undone.
func (s *CRUDService) underRules(
	ctx context.Context,
	input map[string]any,
	fills bool,
	allow func(filled map[string]any) error,
	try attempt,
) error {
	if !fills {
		_, err := try(ctx, input, false)
		return err
	}
	var filled map[string]any
	err := db.WithSavepoint(ctx, func(ctx context.Context) (err error) {
		filled, err = try(ctx, input, false)
		if err == nil && len(filled) > 0 {
			return errFilledIn
		}
		return err
	})
	if !errors.Is(err, errFilledIn) {
		return err
	}
	delete(filled, "id")
	if err := allow(filled); err != nil {
		return err
	}
	_, err = try(ctx, withFields(input, filled), true)
	return err
}

// withFields is input with fields filled in. Custom values join the ones the
// input has.
func withFields(input, fields map[string]any) map[string]any {
	out := maps.Clone(input)
	if out == nil {
		out = make(map[string]any, len(fields))
	}
	for name, value := range fields {
		if name == customfields.Column {
			if own, ok := value.(map[string]any); ok {
				have, _ := customfields.Values(out[name])
				value = withFields(have, own)
			}
		}
		out[name] = value
	}
	return out
}

// news are the fields of filled the record does not hold already.
func news(record, filled map[string]any) map[string]any {
	out := map[string]any{}
	for _, name := range entitypolicy.ChangedFields(record, filled, slices.Sorted(maps.Keys(filled))) {
		out[name] = filled[name]
	}
	if own, ok := out[customfields.Column].(map[string]any); ok {
		have, _ := customfields.Values(record[customfields.Column])
		if len(entitypolicy.ChangedFields(have, own, slices.Sorted(maps.Keys(own)))) == 0 {
			delete(out, customfields.Column)
		}
	}
	return out
}

// fills reports whether a live rule on one of moments can fill in a field.
func (s *CRUDService) fills(ctx context.Context, live rulehooks.Live, moments ...rulehooks.Moment) (bool, error) {
	for _, moment := range moments {
		if !live.Has(moment) {
			continue
		}
		rule, err := s.rules.Describe(ctx, rulehooks.Record(s.cfg.EntityName, moment))
		if err != nil {
			return false, err
		}
		if len(rule.Sets) > 0 {
			return true, nil
		}
	}
	return false, nil
}

func (s *CRUDService) ask(ctx context.Context, moment rulehooks.Moment, subject rulehooks.Subject) (map[string]any, error) {
	verdict, err := s.rules.Ask(ctx, rulehooks.Record(s.cfg.EntityName, moment), subject)
	return verdict.Set, err
}

type moduleWriteKey struct{}

// WithModuleWrite marks what a module writes on a record as part of an action
// of its own: opening a till sets its register to open. That is not an edit,
// so no rule on edits is asked about it. A status it moves is judged like any
// other.
func WithModuleWrite(ctx context.Context) context.Context {
	return context.WithValue(ctx, moduleWriteKey{}, true)
}

func isModuleWrite(ctx context.Context) bool {
	own, _ := ctx.Value(moduleWriteKey{}).(bool)
	return own || IsLifecyclePersist(ctx)
}

// liveRules are the company's rules on this record type. A write whose caller
// announces the record change itself is judged at that announcement
// (rulehooks.Judge.Outbox), once.
func (s *CRUDService) liveRules(ctx context.Context) (rulehooks.Live, error) {
	if ownRecordEvent(ctx) {
		return nil, nil
	}
	return s.rules.On(ctx, s.cfg.EntityName)
}

func (s *CRUDService) createUnderRules(ctx context.Context, input map[string]any) (data, ephemeral map[string]any, err error) {
	live, err := s.liveRules(ctx)
	if err != nil {
		return nil, nil, err
	}
	if !live.Has(rulehooks.Create) {
		return s.prepareCreate(ctx, input)
	}
	fills, err := s.fills(ctx, live, rulehooks.Create)
	if err != nil {
		return nil, nil, err
	}
	allow := func(filled map[string]any) error {
		return entitypolicy.PrepareGenericCreate(s.cfg.EntityName, filled)
	}
	err = s.underRules(ctx, input, fills, allow, func(ctx context.Context, input map[string]any, again bool) (map[string]any, error) {
		if again {
			// The decision was kept with the record under its first id.
			input["id"] = data["id"]
		}
		var err error
		if data, ephemeral, err = s.prepareCreate(ctx, input); err != nil {
			return nil, err
		}
		filled, err := s.ask(ctx, rulehooks.Create, rulehooks.Subject{Record: data, Again: again})
		return news(data, filled), err
	})
	return data, ephemeral, err
}

func (s *CRUDService) updateUnderRules(
	ctx context.Context,
	id string,
	input map[string]any,
	isRollback bool,
) (data, stored map[string]any, err error) {
	live, err := s.liveRules(ctx)
	if err != nil {
		return nil, nil, err
	}
	if !live.Has(rulehooks.Update) && !live.Has(rulehooks.Status) {
		return s.prepareUpdate(ctx, id, input, isRollback, false)
	}
	fills, err := s.fills(ctx, live, rulehooks.Update, rulehooks.Status)
	if err != nil {
		return nil, nil, err
	}
	allow := func(filled map[string]any) error {
		return entitypolicy.PrepareGenericUpdate(s.cfg.EntityName, stored, filled)
	}
	err = s.underRules(ctx, input, fills, allow, func(ctx context.Context, input map[string]any, again bool) (map[string]any, error) {
		var err error
		if data, stored, err = s.prepareUpdate(ctx, id, input, isRollback, true); err != nil {
			return nil, err
		}
		return s.askUpdate(ctx, live, data, stored, again)
	})
	return data, stored, err
}

// askUpdate puts an edit to the rule on edits and, when it moves the status,
// to the rule on that. A save that changes nothing is nothing to decide, and
// one that moves the status alone is no edit.
func (s *CRUDService) askUpdate(ctx context.Context, live rulehooks.Live, data, stored map[string]any, again bool) (map[string]any, error) {
	edited := maps.Clone(data)
	delete(edited, "updated_at")
	changed := entitypolicy.ChangedFields(stored, edited, slices.Sorted(maps.Keys(edited)))
	if len(changed) == 0 {
		return nil, nil
	}
	subject := rulehooks.Subject{Record: withFields(stored, data), Before: stored, Changed: changed, Again: again}
	filled := map[string]any{}
	if live.Has(rulehooks.Update) && !isModuleWrite(ctx) && !s.statusAlone(changed) {
		set, err := s.ask(ctx, rulehooks.Update, subject)
		if err != nil {
			return nil, err
		}
		maps.Copy(filled, set)
	}
	before, after := s.recordStatus(stored), s.recordStatus(subject.Record)
	if live.Has(rulehooks.Status) && after != "" && after != before {
		subject.OldStatus, subject.NewStatus = before, after
		set, err := s.ask(ctx, rulehooks.Status, subject)
		if err != nil {
			return nil, err
		}
		maps.Copy(filled, set)
	}
	return news(subject.Record, filled), nil
}

// statusAlone reports a change of nothing but the status.
func (s *CRUDService) statusAlone(changed []string) bool {
	return !slices.ContainsFunc(changed, func(field string) bool {
		return !s.writesStatus(map[string]any{field: true})
	})
}

// lifecycleMoments are the moments the lifecycle actions and a delete are.
var lifecycleMoments = map[string]rulehooks.Moment{
	LifecycleArchive: rulehooks.Archive,
	LifecycleRestore: rulehooks.Restore,
	LifecycleVoid:    rulehooks.Void,
	lifecycleDelete:  rulehooks.Delete,
}

const lifecycleDelete = "delete"

// askLifecycle puts an archive, restore, void or delete of a stored record to
// the rules. A void is also a move of the status. The stored row is returned
// for a void, and for the others when a rule needed it.
func (s *CRUDService) askLifecycle(ctx context.Context, id, action string) (map[string]any, error) {
	live, err := s.rules.On(ctx, s.cfg.EntityName)
	if err != nil {
		return nil, err
	}
	moment := lifecycleMoments[action]
	voids := action == LifecycleVoid
	if !live.Has(moment) && !voids {
		return nil, nil
	}
	row, err := s.repo.Get(ctx, s.cfg.EntityName, id)
	if err != nil {
		return nil, err
	}
	subject := rulehooks.Subject{Record: row}
	if live.Has(moment) {
		if _, err := s.ask(ctx, moment, subject); err != nil {
			return nil, err
		}
	}
	if voids && live.Has(rulehooks.Status) {
		subject.Before = row
		subject.OldStatus, subject.NewStatus = s.recordStatus(row), statusVoided
		if _, err := s.ask(ctx, rulehooks.Status, subject); err != nil {
			return nil, err
		}
	}
	return row, nil
}

const statusVoided = "voided"
