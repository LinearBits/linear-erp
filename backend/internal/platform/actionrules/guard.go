// Package actionrules puts a company's own rules (platform/rulehooks) before
// every function call that changes something, whichever module the function
// belongs to and whoever calls it: a screen, the till, the API, a workflow.
package actionrules

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/callscope"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

// Functions says what the registry knows of a function.
type Functions interface {
	IsReadOnly(name string) bool
	Describe(name string) (functions.Call, bool)
	Payload(name string) ([]functions.PayloadField, bool)
}

// Guard is scope, which holds a call to the caller's roles, followed by the
// company's rule on the action. What a rule fills in is held to the caller's
// roles as well: a rule decides what happens, it does not widen what somebody
// may do.
func Guard(scope functions.CallGuard, judge *rulehooks.Judge, records rulehooks.Records, registry Functions) functions.CallGuard {
	return func(ctx context.Context, call functions.Call) (json.RawMessage, error) {
		payload, err := scope(ctx, call)
		if err != nil || registry.IsReadOnly(call.Name) {
			return payload, err
		}
		hook := rulehooks.Action(call.Name)
		live, err := judge.Has(ctx, hook)
		if err != nil || !live {
			return payload, err
		}
		call.Payload = payload
		filled, err := ask(ctx, judge, records, registry, hook, call, false)
		if err != nil || len(filled) == 0 {
			return payload, err
		}
		if call.Payload, err = callscope.Fill(payload, filled); err != nil {
			return nil, err
		}
		if payload, err = scope(ctx, call); err != nil {
			return nil, judge.Unfit(ctx, hook, err)
		}
		call.Payload = payload
		_, err = ask(ctx, judge, records, registry, hook, call, true)
		return payload, err
	}
}

// ask puts the call to the rule and returns the fields it fills in that the
// request does not hold already.
func ask(
	ctx context.Context,
	judge *rulehooks.Judge,
	records rulehooks.Records,
	registry Functions,
	hook rulehooks.Hook,
	call functions.Call,
	again bool,
) (map[string]any, error) {
	declared, closed := registry.Payload(call.Name)
	about := aboutOf(call, entityOf(call), declared, closed)
	request, err := requestOf(call.Payload, declared)
	if err != nil {
		return nil, err
	}
	row, err := recordOf(ctx, records, about, request)
	if err != nil {
		return nil, err
	}
	verdict, err := judge.Ask(ctx, hook, rulehooks.Subject{
		Entity: about.Entity, Record: row, Request: request, Asked: about.Request, Again: again,
	})
	if err != nil {
		return nil, err
	}
	filled := rulehooks.News(request, verdict.Set)
	for name, value := range filled {
		if err := takes(about, declared, name, value); err != nil {
			return nil, judge.Unfit(ctx, hook, err)
		}
	}
	return filled, nil
}

// takes reports why a rule cannot fill a field in, nil when it can.
func takes(about rulehooks.About, declared []functions.PayloadField, name string, value any) error {
	if !about.Takes(name) {
		return apperr.Validation(fmt.Sprintf("%q is nothing a rule fills in on this action", name))
	}
	i := slices.IndexFunc(declared, func(field functions.PayloadField) bool { return field.Name == name })
	if i < 0 {
		return nil
	}
	raw, err := json.Marshal(value)
	if err == nil {
		err = json.Unmarshal(raw, reflect.New(declared[i].Type).Interface())
	}
	if err != nil {
		return apperr.Validation(fmt.Sprintf("%v is no value for %q", value, name))
	}
	return nil
}

// requestOf is the payload under the names the function declares, or in lower
// case for one that declares none.
func requestOf(raw json.RawMessage, declared []functions.PayloadField) (map[string]any, error) {
	payload, err := callscope.Decode(raw)
	if err != nil {
		return nil, err
	}
	request := maps.Clone(payload)
	for _, field := range declared {
		plain := callscope.PlainName(field.Name)
		if value, given := payload[plain]; given && plain != field.Name {
			delete(request, plain)
			request[field.Name] = value
		}
	}
	return request, nil
}

// recordOf is the stored record the call is about, nil for a call that names
// none. A record that is not there is left to the function to report.
func recordOf(ctx context.Context, records rulehooks.Records, about rulehooks.About, request map[string]any) (map[string]any, error) {
	id, _ := request[about.ID].(string)
	if about.Entity == "" || about.ID == "" || strings.TrimSpace(id) == "" {
		return nil, nil
	}
	row, err := records.Get(ctx, about.Entity, id)
	if apperr.IsNotFound(err) {
		return nil, nil
	}
	return row, err
}
