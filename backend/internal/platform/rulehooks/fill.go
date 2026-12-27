package rulehooks

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// WithFields is record with fields filled in. Custom values join the ones the
// record has.
func WithFields(record, fields map[string]any) map[string]any {
	out := maps.Clone(record)
	if out == nil {
		out = make(map[string]any, len(fields))
	}
	for name, value := range fields {
		if name == customfields.Column {
			if own, ok := value.(map[string]any); ok {
				have, _ := customfields.Values(out[name])
				value = WithFields(have, own)
			}
		}
		out[name] = value
	}
	return out
}

// News are the fields of filled the record does not hold already.
func News(record, filled map[string]any) map[string]any {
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

// Fit holds what a rule filled in to the policy of the save it goes into. A
// field the policy drops without a word is an error here: the rule would do
// nothing, and nobody would know why.
func Fit(filled map[string]any, policy func(fields map[string]any) error) error {
	given := slices.Sorted(maps.Keys(filled))
	if err := policy(filled); err != nil {
		return err
	}
	for _, name := range given {
		if _, kept := filled[name]; !kept {
			return apperr.Validation(fmt.Sprintf("%q is a field only its module writes", name))
		}
	}
	return nil
}

// Unfit is the answer to a change that is not possible with what the rule on
// hook filled in: a value the record does not take, a field that is closed. The
// person did not enter it, so cause alone would not tell them what is wrong. A
// refusal of the rule itself, and a cause that is no answer to the change, are
// returned as they are.
func (j *Judge) Unfit(ctx context.Context, hook Hook, cause error) error {
	if cause == nil || namesRule(cause) || !apperr.IsClientStatus(cause) {
		return cause
	}
	rule, err := j.describe(ctx, hook)
	if err != nil {
		rule = Rule{Key: hook.Key(), Title: hook.When("")}
	}
	unfit := apperr.ServiceUnavailable(fmt.Sprintf(
		"Your company's rule %q fills in something that cannot be saved here: %s. Correct the rule or turn it off, then try again.",
		rule.Title, strings.TrimSuffix(apperr.ClientMessage(cause), ".")))
	unfit.Err = fmt.Errorf("rule %s: %w", rule.Key, cause)
	return unfit.WithDetails(details(rule))
}

// IsRefusal reports whether a rule of the company refused a change. A job then
// leaves the record as it is and goes on; it did not fail.
func IsRefusal(err error) bool { return apperr.IsClientStatus(err) && namesRule(err) }

// namesRule reports whether an error says already which rule is behind it.
func namesRule(err error) bool {
	var app *apperr.AppError
	if !errors.As(err, &app) {
		return false
	}
	named, _ := app.Details.(map[string]any)
	return named[RefusedBy] != nil
}
