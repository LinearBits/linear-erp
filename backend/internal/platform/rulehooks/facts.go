package rulehooks

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/recordfields"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// The names a rule reads besides the fields of the record itself.
const (
	// FactBefore holds the record as it was: before.status.
	FactBefore = "before"
	// FactChanged lists the fields an update changes.
	FactChanged = "changed_fields"
	// FactOldStatus and FactNewStatus are the two ends of a status move.
	FactOldStatus = "old_status"
	FactNewStatus = "new_status"
	// FactRequest holds what an action was asked with: request.reason.
	FactRequest = "request"
	// FactUser is who makes the change: user.role, user.roles, user.via.
	FactUser = "user"
	// FactNow is the company's own clock: now.weekday, now.hour.
	FactNow = "now"
)

// reserved reports a name that never means a connected record: the user of
// user.role makes the change, whatever user_id the record has.
func reserved(name string) bool {
	return slices.Contains([]string{FactBefore, FactRequest, FactUser, FactNow}, name)
}

// How a change came about (user.via).
const (
	ViaScreen   = "screen"
	ViaTill     = "till"
	ViaOnline   = "online"
	ViaImport   = "import"
	ViaWorkflow = "workflow"
	ViaAPI      = "api"
	ViaJob      = "job"
)

// Vias lists the values of user.via.
func Vias() []string {
	return []string{ViaScreen, ViaTill, ViaOnline, ViaImport, ViaWorkflow, ViaAPI, ViaJob}
}

type viaKey struct{}

// WithVia marks the changes made under ctx as made by via, for work whose own
// context does not show it: an import, a customer on a public page.
func WithVia(ctx context.Context, via string) context.Context {
	return context.WithValue(ctx, viaKey{}, via)
}

func via(ctx context.Context, scope tenant.Scope) string {
	if marked, _ := ctx.Value(viaKey{}).(string); marked != "" {
		return marked
	}
	if _, ok := events.WorkflowOriginFromContext(ctx); ok {
		return ViaWorkflow
	}
	switch {
	case unattended(scope):
		return ViaJob
	case acts(scope, "api_key"):
		return ViaAPI
	case acts(scope, "customer"):
		return ViaOnline
	case scope.TillRegisterID != "", strings.HasPrefix(strings.ToLower(scope.Role), "pos_"):
		return ViaTill
	}
	return ViaScreen
}

func acts(scope tenant.Scope, role string) bool {
	return strings.EqualFold(scope.BaseRoleType, role) || strings.EqualFold(scope.Role, role)
}

// Subject is what a rule is asked about.
type Subject struct {
	// Entity is the record type of the record an action is about, "" for none.
	// A record hook has its own.
	Entity string
	// Record is the record as it will be, or as it is stored for a change that
	// rewrites nothing. An action that is about no record leaves it out.
	Record map[string]any
	// Before is the stored record a change replaces.
	Before map[string]any
	// Changed names the fields an update writes.
	Changed []string
	// OldStatus and NewStatus are the ends of a status move.
	OldStatus, NewStatus string
	// Request is what an action was asked with, and Asked describes it for an
	// action that says what it takes.
	Request map[string]any
	Asked   []recordfields.Field
	// Again is the second look at a change a rule filled fields in on (see
	// Question).
	Again bool
}

// Facts is the subject as the rule reads it: Ask gives a rule these.
func (j *Judge) Facts(ctx context.Context, hook Hook, rule Rule, s Subject) (map[string]any, error) {
	entity := hook.Entity
	if hook.Function != "" {
		entity = s.Entity
	}
	fields, err := j.fields(ctx, entity)
	if err != nil {
		return nil, err
	}
	out := typed(fields, s.Record)
	if err := j.stored(ctx, entity, rule, out); err != nil {
		return nil, err
	}
	if hook.Function != "" {
		request := typed(slices.Concat(s.Asked, fields), s.Request)
		entitypolicy.StripSecretInput(request)
		for name, value := range request {
			if _, taken := out[name]; !taken {
				out[name] = value
			}
		}
		out[FactRequest] = request
	}
	if s.Before != nil {
		out[FactBefore] = typed(fields, s.Before)
	}
	if s.Changed != nil {
		out[FactChanged] = s.Changed
	}
	if s.NewStatus != "" {
		out[FactOldStatus], out[FactNewStatus] = s.OldStatus, s.NewStatus
	}
	out[FactUser] = userFacts(ctx)
	if rule.reads(FactNow) {
		out[FactNow] = j.nowFacts(ctx)
	}
	looked := map[string]bool{}
	for _, name := range rule.Reads {
		root, _, _ := strings.Cut(name, ".")
		if reserved(root) || looked[root] {
			continue
		}
		looked[root] = true
		if err := j.connect(ctx, out, fields, root); err != nil {
			return nil, err
		}
	}
	if rule.Open {
		return out, nil
	}
	return only(out, rule.Reads), nil
}

// reads reports whether the rule reads name or anything inside it.
func (r Rule) reads(name string) bool {
	return r.Open || slices.ContainsFunc(r.Reads, func(read string) bool {
		root, _, _ := strings.Cut(read, ".")
		return root == name
	})
}

// stored puts the custom values of a record a rule reads into the form they
// are kept in: a number sent as text is a number, a choice is spelled as the
// company spells it.
func (j *Judge) stored(ctx context.Context, entity string, rule Rule, record map[string]any) error {
	values, ok := record[customfields.Column].(map[string]any)
	if !ok || len(values) == 0 || j == nil || j.cfg.Stored == nil || !rule.reads(customfields.Column) {
		return nil
	}
	kept, err := j.cfg.Stored(ctx, entity, values)
	if err != nil {
		return err
	}
	record[customfields.Column] = kept
	return nil
}

// only is the part of facts that names say: the branch of each dotted name.
func only(facts map[string]any, names []string) map[string]any {
	out := map[string]any{}
	for _, name := range names {
		from, to := facts, out
		for {
			root, rest, inside := strings.Cut(name, ".")
			value, there := from[root]
			if !there {
				break
			}
			deeper, branch := value.(map[string]any)
			if !inside || !branch {
				to[root] = value
				break
			}
			kept, begun := to[root].(map[string]any)
			if !begun {
				kept = map[string]any{}
				to[root] = kept
			}
			from, to, name = deeper, kept, rest
		}
	}
	return out
}

func (j *Judge) fields(ctx context.Context, entity string) ([]recordfields.Field, error) {
	if j == nil || j.cfg.Fields == nil || entity == "" {
		return nil, nil
	}
	return j.cfg.Fields(ctx, entity)
}

// connect adds the record the rule reads fields of by name ("customer" of
// customer.tier), found through the id field of that name. Where the record
// has such a field, it stands in for what an event says about that record. A
// name that is no such field, or a record that has none, adds nothing: a row
// that asks about it does not match.
func (j *Judge) connect(ctx context.Context, facts map[string]any, fields []recordfields.Field, name string) error {
	if j == nil || j.cfg.Records == nil {
		return nil
	}
	column := name + "_id"
	field, points := recordfields.Find(fields, column)
	_, own := recordfields.Find(fields, name)
	if _, said := facts[name]; own || (said && !points) {
		return nil
	}
	id := conv.AsString(facts[column])
	if strings.TrimSpace(id) == "" {
		return nil
	}
	entity := field.Record
	if entity == "" {
		entity = recordfields.ConnectedRecord(column)
	}
	if entity == "" {
		return nil
	}
	row, err := j.cfg.Records.Get(ctx, entity, id)
	if apperr.IsNotFound(err) || (err == nil && row == nil) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the %s of %s: %w", name, column, err)
	}
	connected, err := j.fields(ctx, entity)
	if err != nil {
		return err
	}
	facts[name] = typed(connected, row)
	return nil
}

func userFacts(ctx context.Context) map[string]any {
	scope := tenant.FromContext(ctx)
	roles := callerRoles(scope)
	role := ""
	if len(roles) > 0 {
		role = roles[0]
	}
	return map[string]any{
		"id":          scope.UserID,
		"employee_id": scope.EmployeeID,
		"role":        role,
		"roles":       roles,
		"via":         via(ctx, scope),
	}
}

func (j *Judge) nowFacts(ctx context.Context) map[string]any {
	now := time.Now
	if j.cfg.Now != nil {
		now = j.cfg.Now
	}
	at := now().UTC()
	if j.cfg.Zone != nil {
		at = at.In(j.cfg.Zone(ctx))
	}
	return map[string]any{
		"date":    at.Format(time.DateOnly),
		"time":    at.Format("15:04"),
		"hour":    at.Hour(),
		"weekday": strings.ToLower(at.Weekday().String()),
	}
}

// typed is a row as a rule reads it: a number column is a number even where a
// caller sent it as text, a day is YYYY-MM-DD, and a secret is not there. The
// engine compares by type, so "120" would never be more than 100.
func typed(fields []recordfields.Field, row map[string]any) map[string]any {
	out := make(map[string]any, len(row)+4)
	for name, value := range row {
		if entitypolicy.IsSecretField(name) {
			continue
		}
		kind := recordfields.Kind("")
		if field, ok := recordfields.Find(fields, name); ok {
			kind = field.Kind
		}
		out[name] = typedValue(kind, value)
	}
	return out
}

func typedValue(kind recordfields.Kind, value any) any {
	value = plain(value)
	switch kind {
	case recordfields.Number:
		if number, ok := conv.AsFloat64(value); ok {
			return number
		}
	case recordfields.YesNo:
		if yes, ok := yesNo(value); ok {
			return yes
		}
	case recordfields.Date:
		if day := conv.ToTime(value); !day.IsZero() {
			return day.Format(time.DateOnly)
		}
	case recordfields.Data:
		if raw, ok := value.(string); ok {
			var decoded any
			if json.Unmarshal([]byte(raw), &decoded) == nil {
				return decoded
			}
		}
	}
	return value
}

// plain is a Go value as JSON has it, with every decimal a number.
func plain(value any) any {
	switch v := value.(type) {
	case nil, bool, string, float64, int, int32, int64:
		return v
	case json.Number:
		if number, err := v.Float64(); err == nil {
			return number
		}
		return v.String()
	case time.Time:
		if v.IsZero() {
			return nil
		}
		return v.Format(time.RFC3339)
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, item := range v {
			out[key] = plain(item)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = plain(item)
		}
		return out
	case []map[string]any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = plain(item)
		}
		return out
	case json.RawMessage:
		return decoded([]byte(v))
	case []byte:
		return decoded(v)
	}
	if held := reflect.ValueOf(value); held.Kind() == reflect.Pointer {
		if held.IsNil() {
			return nil
		}
		return plain(held.Elem().Interface())
	}
	if number, ok := value.(interface{ InexactFloat64() float64 }); ok {
		return number.InexactFloat64()
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprint(value)
	}
	return decoded(raw)
}

func decoded(raw []byte) any {
	var out any
	if json.Unmarshal(raw, &out) != nil {
		return string(raw)
	}
	return out
}
