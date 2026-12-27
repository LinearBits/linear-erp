package rulehooks

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/recordfields"
)

// About is what an action is about, for the guide of its hook.
type About struct {
	// Entity is the type of the record the action is about, "" for none.
	Entity string
	// Request lists what the action is asked with. Loose marks an action that
	// does not say.
	Request []recordfields.Field
	Loose   bool
	// ID is the field of the request that names the record, "" for an action
	// whose request names none.
	ID string
}

// Takes reports whether a rule can fill in a field of the request. It never
// changes which record the action is about, for which company, or which call
// this is, and it knows no secrets.
func (a About) Takes(name string) bool {
	if name == a.ID || slices.Contains([]string{"id", "tenant_id", "company_id", "idempotency_key"}, name) || entitypolicy.IsSecretInput(name) {
		return false
	}
	_, declared := recordfields.Find(a.Request, name)
	return declared || a.Loose
}

// Group is a set of names a rule reads together: the fields of the record
// itself, of a record it points at, of the person who makes the change.
type Group struct {
	// Name starts the names of the group ("customer" of customer.tier), ""
	// for the fields of the record itself.
	Name  string `json:"name"`
	Label string `json:"label"`
	// Record is the type of record the group is about.
	Record string               `json:"record,omitempty"`
	Fields []recordfields.Field `json:"fields"`
}

// Guide lists what a rule on a hook can read and answer. The screens build
// rules from it, and a rule that names anything else is not published.
type Guide struct {
	Reads   []Group              `json:"reads"`
	Answers []recordfields.Field `json:"answers"`
	// Loose marks an action that does not say what it is asked with: a name
	// under request that is not listed here may still be right.
	Loose bool `json:"loose,omitempty"`
	// StatusField is the field the record keeps its status in: a trial of a
	// rule on the status changes this one.
	StatusField string `json:"statusField,omitempty"`

	// takes says what else than Answers a loose action can be given.
	takes func(name string) bool
	// secret are the names left out for the person the guide is for.
	secret map[string]bool
}

// Guide lists the names of a hook. about describes the action of an action
// hook and is left out for a record hook.
func (j *Judge) Guide(ctx context.Context, hook Hook, about About) (Guide, error) {
	entity := hook.Entity
	if hook.Function != "" {
		entity = about.Entity
	}
	guide := Guide{Loose: about.Loose, takes: about.Takes}
	own, err := j.known(ctx, entity)
	if err != nil {
		return Guide{}, err
	}
	if hook.Function != "" && about.ID == "" {
		own = nil
	}
	if len(own) > 0 {
		spelled := recordfields.Spelled(entity)
		guide.Reads = append(guide.Reads, Group{Label: recordfields.Phrase(spelled), Record: spelled, Fields: own})
	}
	if hook.Function != "" {
		asked := Group{Name: FactRequest, Label: "What was asked", Fields: orNone(about.Request)}
		if entity != "" {
			asked.Record = recordfields.Spelled(entity)
		}
		guide.Reads = append(guide.Reads, asked)
	} else {
		guide.Reads = append(guide.Reads, changeGroups(hook, own)...)
	}
	for _, field := range connections(own, about) {
		connected, err := j.known(ctx, field.Record)
		if err != nil {
			return Guide{}, err
		}
		if len(connected) > 0 {
			guide.Reads = append(guide.Reads, Group{
				Name: field.Connection(), Label: recordfields.Label(field.Connection()), Record: field.Record, Fields: connected,
			})
		}
	}
	guide.Reads = append(guide.Reads, userGroup, nowGroup)
	guide.Answers = append(slices.Clone(plainAnswers), settable(hook, about, own)...)
	return guide, nil
}

// connections are the id fields whose record a rule can read by name: those of
// the record itself, and those an action is asked with.
func connections(own []recordfields.Field, about About) []recordfields.Field {
	named := slices.Concat(own, about.Request)
	var out []recordfields.Field
	for i, field := range named {
		name := field.Connection()
		if name == "" || reserved(name) || name == "tenant" || (i >= len(own) && field.Name == about.ID) {
			continue
		}
		_, taken := recordfields.Find(named, name)
		if _, twice := recordfields.Find(out, field.Name); taken || twice {
			continue
		}
		out = append(out, field)
	}
	return out
}

// known are the fields of a record type with the ones the company added.
func (j *Judge) known(ctx context.Context, entity string) ([]recordfields.Field, error) {
	fields, err := j.fields(ctx, entity)
	if err != nil || j == nil || j.cfg.Custom == nil || len(fields) == 0 {
		return fields, err
	}
	custom, err := j.cfg.Custom(ctx, entity)
	if err != nil {
		return nil, err
	}
	return slices.Concat(fields, custom), nil
}

func orNone(fields []recordfields.Field) []recordfields.Field {
	if fields == nil {
		return []recordfields.Field{}
	}
	return fields
}

// RecordName is a record type in the spelling decisions are kept under.
func RecordName(entity string) string { return canonicalName(entity) }

func canonicalName(entity string) string {
	if def, ok := entityregistry.Get(entity); ok && def.CanonicalName != "" {
		return def.CanonicalName
	}
	return entity
}

// changeGroups are the names that tell a change from the record it leaves.
func changeGroups(hook Hook, own []recordfields.Field) []Group {
	status, ok := recordfields.Find(own, "status")
	if _, switched := recordfields.Find(own, "is_active"); !ok && switched {
		status.Options = []string{"active", "inactive"}
	}
	moves := []recordfields.Field{
		{Name: FactOldStatus, Label: "Status before", Kind: recordfields.Text, Options: status.Options},
		{Name: FactNewStatus, Label: "Status after", Kind: recordfields.Text, Options: status.Options},
	}
	changed := recordfields.Field{Name: FactChanged, Label: "Fields that change", Kind: recordfields.Data}
	before := Group{Name: FactBefore, Label: "Before the change", Record: recordfields.Spelled(hook.Entity), Fields: own}
	switch hook.Moment {
	case Update:
		return []Group{{Label: "The change", Fields: []recordfields.Field{changed}}, before}
	case Status:
		return []Group{{Label: "The change", Fields: append(moves, changed)}, before}
	}
	return nil
}

var (
	userGroup = Group{Name: FactUser, Label: "Who makes the change", Fields: []recordfields.Field{
		{Name: "role", Label: "Role", Kind: recordfields.Text},
		{Name: "roles", Label: "All roles", Kind: recordfields.Data},
		{Name: "via", Label: "Where it comes from", Kind: recordfields.Text, Options: Vias()},
		{Name: "id", Label: "User", Kind: recordfields.Record, Record: "User"},
		{Name: "employee_id", Label: "Employee", Kind: recordfields.Record, Record: "Employee"},
	}}
	nowGroup = Group{Name: FactNow, Label: "Date and time", Fields: []recordfields.Field{
		{Name: "date", Label: "Today", Kind: recordfields.Date},
		{Name: "weekday", Label: "Day of the week", Kind: recordfields.Text, Options: []string{
			"monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday",
		}},
		{Name: "hour", Label: "Hour", Kind: recordfields.Number},
		{Name: "time", Label: "Time", Kind: recordfields.Text},
	}}
	plainAnswers = []recordfields.Field{
		{Name: OutputAllowed, Label: "Allow it", Kind: recordfields.YesNo},
		{Name: OutputMessage, Label: "Message when it is refused", Kind: recordfields.Text},
		{Name: OutputRole, Label: "Only with the role", Kind: recordfields.Text},
	}
)

// settable are the fields an answer of the hook can fill in: what the caller
// could have sent as well.
func settable(hook Hook, about About, own []recordfields.Field) []recordfields.Field {
	var out []recordfields.Field
	add := func(field recordfields.Field) {
		field.Name = OutputSet + field.Name
		out = append(out, field)
	}
	if hook.Function != "" {
		for _, field := range about.Request {
			if about.Takes(field.Name) {
				add(field)
			}
		}
		return out
	}
	def, ok := entityregistry.Get(hook.Entity)
	if !ok || def.ReadOnly || !slices.Contains([]Moment{Create, Update, Status}, hook.Moment) {
		return nil
	}
	for _, field := range own {
		if field.Name != "id" && field.Name != "status" && field.Name != customfields.Column && writable(def, hook.Moment, field.Name) {
			add(field)
		}
	}
	return out
}

// writable reports whether an ordinary save may write the field in some status
// of the record. The write itself is checked against the record it is for.
func writable(def entityregistry.EntityDefinition, moment Moment, name string) bool {
	column, _, _ := strings.Cut(name, ".")
	if moment == Create {
		payload := map[string]any{column: "x"}
		return entitypolicy.PrepareGenericCreate(def.Name, payload) == nil && len(payload) > 0
	}
	for _, status := range append([]string{""}, def.AllowedStatuses...) {
		patch := map[string]any{column: "x"}
		if entitypolicy.PrepareGenericUpdate(def.Name, map[string]any{"status": status}, patch) == nil && len(patch) > 0 {
			return true
		}
	}
	return false
}

// Readable is the guide without the fields somebody may not see. A rule its
// author could not check, and that would tell them what they may not know, is
// not written. Neither is one that fills such a field in.
func (g Guide) Readable(hidden func(record string, fields []string) map[string]bool) Guide {
	reads := make([]Group, 0, len(g.Reads))
	g.secret = map[string]bool{}
	for _, group := range g.Reads {
		if group.Record == "" || len(group.Fields) == 0 {
			reads = append(reads, group)
			continue
		}
		names := make([]string, len(group.Fields))
		for i, field := range group.Fields {
			names[i] = field.Name
		}
		secret := hidden(group.Record, names)
		shown := make([]recordfields.Field, 0, len(group.Fields))
		for _, field := range group.Fields {
			switch {
			case !secret[field.Name]:
				shown = append(shown, field)
			case group.Name == "":
				g.secret[field.Name] = true
				g.secret[OutputSet+field.Name] = true
			default:
				g.secret[group.Name+"."+field.Name] = true
				if group.Name == FactRequest {
					g.secret[OutputSet+field.Name] = true
				}
			}
		}
		if group.Fields = shown; len(shown) > 0 {
			reads = append(reads, group)
		}
	}
	g.Reads = reads
	g.Answers = slices.DeleteFunc(slices.Clone(g.Answers), func(field recordfields.Field) bool { return g.secret[field.Name] })
	return g
}

// Show is facts without what the guide does not list: a decision kept earlier,
// for somebody who may see less than the rule does.
func (g Guide) Show(facts map[string]any) map[string]any {
	out := make(map[string]any, len(facts))
	for name, value := range facts {
		inside, branch := value.(map[string]any)
		switch {
		case branch && g.isRecord(name):
			shown := make(map[string]any, len(inside))
			for field, held := range inside {
				if g.CanRead(name + "." + field) {
					shown[field] = held
				}
			}
			out[name] = shown
		case g.CanRead(name):
			out[name] = value
		}
	}
	return out
}

// isRecord reports whether name is a group that shows a whole record.
func (g Guide) isRecord(name string) bool {
	return slices.ContainsFunc(g.Reads, func(group Group) bool { return group.Name == name && group.Record != "" })
}

// CanRead reports whether name (customer.tier) is a name of the guide. What
// lies inside a list or a document kept in one field is not known here.
func (g Guide) CanRead(name string) bool {
	return !g.secret[name] && slices.ContainsFunc(g.Reads, func(group Group) bool {
		rest := name
		if group.Name != "" {
			if name == group.Name {
				return true
			}
			var inside bool
			if rest, inside = strings.CutPrefix(name, group.Name+"."); !inside {
				// The request of an action can be read without its name too.
				if group.Name != FactRequest {
					return false
				}
				rest = name
			}
			if group.Name == FactRequest && inside && g.Loose {
				return true
			}
		}
		return slices.ContainsFunc(group.Fields, func(field recordfields.Field) bool {
			return field.Name == rest || (field.Kind == recordfields.Data && field.Name != customfields.Column && strings.HasPrefix(rest, field.Name+"."))
		})
	})
}

// Field is the field of that name, false for a name that is none.
func (g Guide) Field(name string) (recordfields.Field, bool) {
	for _, group := range g.Reads {
		rest := name
		if group.Name != "" {
			var inside bool
			if rest, inside = strings.CutPrefix(name, group.Name+"."); !inside {
				continue
			}
		}
		if field, ok := recordfields.Find(group.Fields, rest); ok {
			return field, true
		}
	}
	return recordfields.Field{}, false
}

// CanAnswer reports whether a rule can answer with name (set.priority).
func (g Guide) CanAnswer(name string) bool {
	if g.secret[name] {
		return false
	}
	if field, fills := strings.CutPrefix(name, OutputSet); fills && g.Loose {
		column, _, _ := strings.Cut(field, ".")
		return column != "" && (g.takes == nil || g.takes(column))
	}
	return slices.ContainsFunc(g.Answers, func(field recordfields.Field) bool { return field.Name == name })
}

// Suggest is the known name closest to one that is not, "" when none is near.
func Suggest(name string, known []string) string {
	best, near := "", len(name)/3+1
	for _, candidate := range known {
		if distance := edits(name, candidate, near); distance < near || (distance == near && best == "") {
			best, near = candidate, distance
		}
	}
	return best
}

// edits is the number of letters to change between a and b, more than most
// when it is larger.
func edits(a, b string, most int) int {
	if len(a)-len(b) > most || len(b)-len(a) > most {
		return most + 1
	}
	row := make([]int, len(b)+1)
	for i := range row {
		row[i] = i
	}
	for i := 1; i <= len(a); i++ {
		diagonal := row[0]
		row[0] = i
		for k := 1; k <= len(b); k++ {
			cost := diagonal
			if a[i-1] != b[k-1] {
				cost = min(diagonal, row[k], row[k-1]) + 1
			}
			diagonal, row[k] = row[k], cost
		}
	}
	return row[len(b)]
}

// Names lists every name of the guide a rule can read.
func (g Guide) Names() []string {
	var out []string
	for _, group := range g.Reads {
		for _, field := range group.Fields {
			if group.Name == "" {
				out = append(out, field.Name)
				continue
			}
			out = append(out, group.Name+"."+field.Name)
		}
	}
	return out
}

// Schemas is the guide as the two JSON Schemas the editors read.
func (g Guide) Schemas() (input, output json.RawMessage, err error) {
	reads := map[string]any{}
	for _, group := range g.Reads {
		into := reads
		if group.Name != "" {
			into = map[string]any{}
			reads[group.Name] = map[string]any{"type": "object", "title": group.Label, "properties": into}
		}
		for _, field := range group.Fields {
			if _, taken := into[field.Name]; !taken {
				into[field.Name] = property(field)
			}
		}
	}
	answers := map[string]any{}
	for _, field := range g.Answers {
		answers[field.Name] = property(field)
	}
	if input, err = json.Marshal(map[string]any{"type": "object", "properties": reads}); err != nil {
		return nil, nil, err
	}
	output, err = json.Marshal(map[string]any{"type": "object", "properties": answers})
	return input, output, err
}

func property(field recordfields.Field) map[string]any {
	out := map[string]any{"title": field.Label}
	switch field.Kind {
	case recordfields.Number:
		out["type"] = "number"
	case recordfields.YesNo:
		out["type"] = "boolean"
	case recordfields.Date:
		out["type"], out["format"] = "string", "date"
	case recordfields.DateTime:
		out["type"], out["format"] = "string", "date-time"
	case recordfields.Data:
	default:
		out["type"] = "string"
	}
	if len(field.Options) > 0 {
		out["enum"] = field.Options
	}
	return out
}
