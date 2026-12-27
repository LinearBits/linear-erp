// Package actionrules puts a company's own rules (platform/rulehooks) before
// every function call that changes something, whichever module the function
// belongs to and whoever calls it: a screen, the till, the API, a workflow.
package actionrules

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/callscope"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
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
			return nil, err
		}
		call.Payload = payload
		_, err = ask(ctx, judge, records, registry, hook, call, true)
		return payload, err
	}
}

// ask puts the call to the rule and returns the fields it fills in.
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
	request, err := requestOf(call.Payload, declared)
	if err != nil {
		return nil, err
	}
	subject := rulehooks.Subject{Request: request, Again: again}
	if subject.Entity, subject.Record, err = recordOf(ctx, records, call, request); err != nil {
		return nil, err
	}
	verdict, err := judge.Ask(ctx, hook, subject)
	if err != nil {
		return nil, err
	}
	for name := range verdict.Set {
		if closed && !slices.ContainsFunc(declared, func(field functions.PayloadField) bool { return field.Name == name }) {
			return nil, apperr.ServiceUnavailable(fmt.Sprintf(
				"Your company's rule on this action fills in %q, which the action does not take. Correct the rule or turn it off, then try again.", name))
		}
	}
	return verdict.Set, nil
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

// recordOf is the stored record the call is about: the one a lifecycle
// function moves, or the one of the permission's own kind that "id" names. A
// record that is not there is left to the function to report.
func recordOf(ctx context.Context, records rulehooks.Records, call functions.Call, request map[string]any) (entity string, row map[string]any, err error) {
	entity, key := kindOf(call)
	id, _ := request[key].(string)
	if entity == "" || strings.TrimSpace(id) == "" {
		return entity, nil, nil
	}
	row, err = records.Get(ctx, entity, id)
	if apperr.IsNotFound(err) {
		return entity, nil, nil
	}
	return entity, row, err
}

// kindOf is the type of the record a call is about, and the field that names
// the record.
func kindOf(call functions.Call) (entity, key string) {
	if call.Record != nil {
		return call.Record.Entity, call.Record.IDKey
	}
	if def, ok := entityregistry.Get(call.Permission.Resource); ok && !def.Internal {
		return def.CanonicalName, "id"
	}
	return "", "id"
}
