package expressions

import (
	"strings"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	plogic "github.com/LinearBits/linear-erp/internal/platform/logic"
)

// studioAliases are the names the workflow studio inserts into templates
// ({{entity.status}}, {{user.id}}, {{tenant.id}}, {{timestamp}}, {{date}}, {{time}}).
type studioAliases struct {
	entity    map[string]any
	user      map[string]any
	tenant    map[string]any
	timestamp string
	date      string
	timeOfDay string
}

// recordAliases builds the studio template aliases from a trigger's outputs
// (or, in a preview, from the flat sample context). The triggering record is
// the payload map; id is filled from entityId when the payload has none, and
// is an empty string when the run has no record at all (a scheduled or webhook
// run, or one started by hand for no record: see WithRecord). user describes the person who caused the event, never the
// record: user.id is actorId, and user.email and user.name are filled only
// from the explicit actorEmail and actorName outputs. Every advertised key
// (entity.id, user.*, tenant.*) is always present, so a picker chip resolves
// to an empty string without a warning; only the record's own fields can be
// missing.
func recordAliases(flat map[string]any) studioAliases {
	payload, _ := flat["payload"].(map[string]any)
	entity := map[string]any{}
	for k, v := range payload {
		entity[k] = plogic.NormalizeJSONNumbers(v)
	}
	if aliasBlank(entity["id"]) {
		entity["id"] = aliasString(flat["entityId"])
	}
	// {{entity.name}} is the record's display name: its name, else its number
	// (an order, invoice or quotation has no name field).
	if aliasBlank(entity["name"]) {
		if name, ok := payloadValue(payload, wftypes.RecordNameKeys...); ok {
			entity["name"] = name
		}
	}

	user := map[string]any{
		"id":    aliasString(flat["actorId"]),
		"email": aliasString(flat["actorEmail"]),
		"name":  aliasString(flat["actorName"]),
	}

	tenant := map[string]any{"id": aliasString(flat["tenantId"]), "name": ""}
	if name, ok := payloadValue(payload, "tenantName", "tenant_name"); ok {
		tenant["name"] = name
	} else if name, ok := payloadValue(flat, "tenantName", "tenant_name"); ok {
		tenant["name"] = name
	}

	timestamp := aliasString(flat["timestamp"])
	date, clock := splitAliasTimestamp(timestamp)
	return studioAliases{
		entity:    entity,
		user:      user,
		tenant:    tenant,
		timestamp: timestamp,
		date:      date,
		timeOfDay: clock,
	}
}

func (ctx *EvalContext) applyAliases(aliases studioAliases) {
	ctx.Entity = aliases.entity
	ctx.User = aliases.user
	ctx.Tenant = aliases.tenant
	ctx.Timestamp = aliases.timestamp
	ctx.Date = aliases.date
	ctx.Time = aliases.timeOfDay
}

func payloadValue(m map[string]any, keys ...string) (any, bool) {
	if m == nil {
		return nil, false
	}
	for _, key := range keys {
		v, ok := m[key]
		if !ok || v == nil {
			continue
		}
		if s, isString := v.(string); isString && strings.TrimSpace(s) == "" {
			continue
		}
		return v, true
	}
	return nil, false
}

func aliasString(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}

func aliasBlank(v any) bool {
	if v == nil {
		return true
	}
	s, ok := v.(string)
	return ok && strings.TrimSpace(s) == ""
}

func splitAliasTimestamp(raw string) (date, clock string) {
	return splitAliasTimestampIn(raw, time.UTC)
}

func splitAliasTimestampIn(raw string, loc *time.Location) (date, clock string) {
	if raw == "" {
		return "", ""
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		parsed, err := time.Parse(layout, raw)
		if err != nil {
			continue
		}
		local := parsed.In(loc)
		return local.Format("2006-01-02"), local.Format("15:04:05")
	}
	return "", ""
}

// InZone returns ctx with date and time read in the IANA zone: the company's
// calendar day and wall clock, which is what a person reading a message
// expects. A blank or unknown zone leaves them in UTC.
func (ctx EvalContext) InZone(zone string) EvalContext {
	zone = strings.TrimSpace(zone)
	if zone == "" {
		return ctx
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return ctx
	}
	ctx.Date, ctx.Time = splitAliasTimestampIn(ctx.Timestamp, loc)
	return ctx
}
