package openapicontract

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/google/uuid"
)

// SynthesizeOperationBody builds a request body with operation context. Entity
// PATCH/PUT probes select one writable field instead of sending an empty object,
// and generated strings carry an operation/scope-specific uniqueness token.
func SynthesizeOperationBody(schema *openapi3.Schema, reg *Registry, op Operation) map[string]any {
	tokenSeed := op.Method + "|" + op.PathTemplate + "|" + op.EntityName + "|" + op.FunctionName
	sum := sha256.Sum256([]byte(tokenSeed))
	token := hex.EncodeToString(sum[:4]) + "-" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	return synthesizeBody(schema, reg, op, token)
}

func synthesizeBody(schema *openapi3.Schema, reg *Registry, op Operation, token string) map[string]any {
	if schema == nil {
		return nil
	}
	if op.Kind == KindEntity && (op.Method == http.MethodPatch || op.Method == http.MethodPut) {
		return synthesizeMutableBody(schema, reg, token)
	}
	if len(schema.Required) == 0 {
		return nil
	}
	var createTime time.Time
	if isEntityCollectionCreate(op) {
		createTime = time.Now().UTC()
	}
	out := make(map[string]any, len(schema.Required))
	for _, name := range schema.Required {
		// "id" is the one field nearly every Entity_* schema requires, and it
		// must be a fresh, unique value each call so repeated runs against a
		// persistent (non-throwaway) database don't collide on unique
		// constraints from a previous run.
		if strings.EqualFold(name, "id") {
			if isGenericTenantCreate(op) {
				if id, ok := reg.ResolveReferenceID("tenant"); ok {
					out[name] = id
					continue
				}
			}
			out[name] = uuid.NewString()
			continue
		}
		propRef, ok := schema.Properties[name]
		if !ok || propRef == nil || propRef.Value == nil {
			out[name] = synthesizeFallback(name, reg, token)
			continue
		}
		out[name] = synthesizeValue(name, propRef.Value, reg, token, createTime)
	}
	return out
}

func synthesizeMutableBody(schema *openapi3.Schema, reg *Registry, token string) map[string]any {
	type candidate struct {
		name   string
		schema *openapi3.Schema
		score  int
	}
	candidates := make([]candidate, 0, len(schema.Properties))
	for name, ref := range schema.Properties {
		if ref == nil || ref.Value == nil || !isMutableProbeField(name, ref.Value) {
			continue
		}
		candidates = append(candidates, candidate{name: name, schema: ref.Value, score: mutableProbeScore(name, ref.Value)})
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].score != candidates[j].score {
			return candidates[i].score < candidates[j].score
		}
		return candidates[i].name < candidates[j].name
	})
	if len(candidates) == 0 {
		return nil
	}
	chosen := candidates[0]
	return map[string]any{chosen.name: synthesizeValue(chosen.name, chosen.schema, reg, token, time.Time{})}
}

func isMutableProbeField(name string, schema *openapi3.Schema) bool {
	if schema.ReadOnly {
		return false
	}
	switch strings.ToLower(name) {
	case "id", "tenant_id", "company_id", "created_at", "created_by", "created_by_id",
		"updated_at", "updated_by", "updated_by_id", "deleted_at", "deleted_by_id",
		"archived", "archived_at", "archived_by_id", "archive_reason", "version":
		return false
	default:
		return true
	}
}

func mutableProbeScore(name string, schema *openapi3.Schema) int {
	switch strings.ToLower(name) {
	case "description", "notes", "memo", "title", "display_name", "full_name", "name":
		return 0
	}
	if _, ok := schema.Extensions["x-ref-entity"].(string); ok {
		return 3
	}
	if len(schema.Enum) > 0 {
		return 2
	}
	typ := ""
	if schema.Type != nil && schema.Type.IsSingle() {
		typ = (*schema.Type)[0]
	}
	if typ == "string" {
		return 1
	}
	return 2
}

// SynthesizeQuery builds a "?key=value&..." suffix from the operation's
// query-in parameters using simple defaults (string→"test", integer→"1",
// boolean→"true", uuid-looking names→registry UUID). Returns "" when there
// are no query parameters.
func SynthesizeQuery(op *openapi3.Operation, reg *Registry) string {
	if op == nil || len(op.Parameters) == 0 {
		return ""
	}
	values := url.Values{}
	for _, pref := range op.Parameters {
		if pref == nil || pref.Value == nil {
			continue
		}
		p := pref.Value
		if !strings.EqualFold(p.In, openapi3.ParameterInQuery) || p.Name == "" {
			continue
		}
		values.Set(p.Name, synthesizeQueryValue(p.Name, p, reg))
	}
	encoded := values.Encode()
	if encoded == "" {
		return ""
	}
	return "?" + encoded
}

func synthesizeQueryValue(name string, p *openapi3.Parameter, reg *Registry) string {
	if fieldLooksLikeID.MatchString(name) {
		return reg.ResolvePathParam(name, "")
	}
	if p.Schema != nil && p.Schema.Value != nil {
		s := p.Schema.Value
		if strings.EqualFold(s.Format, "uuid") {
			return reg.ResolvePathParam(name, "")
		}
		typ := ""
		if s.Type != nil && s.Type.IsSingle() {
			typ = (*s.Type)[0]
		}
		switch typ {
		case "boolean":
			return "true"
		case "integer", "number":
			return "1"
		}
	}
	return "test"
}

var (
	fieldLooksLikeID    = regexp.MustCompile(`(?i)(^id$|_id$|Id$|ID$)`)
	fieldLooksLikeEmail = regexp.MustCompile(`(?i)email`)
)

func synthesizeValue(fieldName string, s *openapi3.Schema, reg *Registry, token string, createTime time.Time) any {
	if refEntity, ok := s.Extensions["x-ref-entity"].(string); ok {
		if id, found := reg.ResolveReferenceID(refEntity); found {
			return id
		}
	}
	if s.Type == nil && len(s.OneOf) == 0 && len(s.AnyOf) == 0 && len(s.AllOf) == 0 && s.Not == nil &&
		len(s.Properties) == 0 && s.Items == nil && len(s.Enum) == 0 {
		return map[string]any{}
	}
	if len(s.Enum) > 0 {
		return s.Enum[0]
	}
	typ := ""
	if s.Type != nil && s.Type.IsSingle() {
		typ = (*s.Type)[0]
	}
	switch typ {
	case "boolean":
		return false
	case "integer":
		return 1
	case "number":
		return 1.0
	case "array":
		if s.Items != nil && s.Items.Value != nil {
			return []any{synthesizeValue(fieldName, s.Items.Value, reg, token, createTime)}
		}
		return []any{}
	case "object":
		return map[string]any{}
	default:
		return synthesizeString(fieldName, s, reg, token, createTime)
	}
}

func synthesizeString(fieldName string, s *openapi3.Schema, reg *Registry, token string, createTime time.Time) string {
	if !createTime.IsZero() {
		if value, ok := synthesizeEntityCreateString(fieldName, s, createTime); ok {
			return value
		}
	}
	switch strings.ToLower(s.Format) {
	case "uuid":
		return reg.ResolvePathParam(fieldName, "")
	case "date-time":
		return "2026-01-01T00:00:00Z"
	case "date":
		return "2026-01-01"
	case "email":
		return fitSynthesizedString("contract-"+token+"@example.test", s)
	}
	switch {
	case fieldLooksLikeID.MatchString(fieldName):
		return reg.ResolvePathParam(fieldName, "")
	case fieldLooksLikeEmail.MatchString(fieldName):
		return fitSynthesizedString("contract-"+token+"@example.test", s)
	default:
		value := "openapi-contract-test-" + strings.ToLower(fieldName)
		if token != "" {
			value += "-" + token
		}
		return fitSynthesizedString(value, s)
	}
}

func synthesizeEntityCreateString(fieldName string, schema *openapi3.Schema, now time.Time) (string, bool) {
	switch strings.ToLower(schema.Format) {
	case "date-time":
		return synthesizeDate(fieldName, now).Format(time.RFC3339), true
	case "date":
		return synthesizeDate(fieldName, now).Format(time.DateOnly), true
	}
	switch {
	case fieldName == "to_currency":
		return "EUR", true
	case fieldName == "currency" || fieldName == "currency_code" || strings.HasSuffix(fieldName, "_currency"):
		return "USD", true
	case fieldName == "timezone" || fieldName == "time_zone":
		return "UTC", true
	case fieldName == "fiscal_year":
		return now.Format("2006"), true
	default:
		value, ok := schema.Default.(string)
		return value, ok && value != ""
	}
}

func synthesizeDate(fieldName string, now time.Time) time.Time {
	now = now.Truncate(time.Hour)
	switch {
	case fieldName == "appointment_start":
		return now.Add(2 * time.Hour)
	case fieldName == "appointment_end":
		return now.Add(3 * time.Hour)
	case fieldName == "end_date" || strings.HasSuffix(fieldName, "_end"):
		return now.AddDate(0, 0, 1)
	default:
		return now
	}
}

func fitSynthesizedString(value string, schema *openapi3.Schema) string {
	if schema.MaxLength != nil && uint64(len(value)) > *schema.MaxLength {
		value = value[:*schema.MaxLength]
	}
	if uint64(len(value)) < schema.MinLength {
		value += strings.Repeat("x", int(schema.MinLength)-len(value))
	}
	return value
}

func synthesizeFallback(fieldName string, reg *Registry, token string) string {
	if fieldLooksLikeID.MatchString(fieldName) {
		return reg.ResolvePathParam(fieldName, "")
	}
	value := "openapi-contract-test-" + strings.ToLower(fieldName)
	if token != "" {
		value += "-" + token
	}
	return value
}

var pathParamPattern = regexp.MustCompile(`\{[^{}]+\}`)
