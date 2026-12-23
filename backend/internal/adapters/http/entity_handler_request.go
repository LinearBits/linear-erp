package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// --- Utility functions ---

func normalizeCountMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case countModeExact:
		return countModeExact
	case "", countModePending:
		return countModePending
	default:
		return countModePending
	}
}

func includeItemsOrDefault(v *bool) bool {
	if v == nil {
		return true
	}
	return *v
}

func clampEntityListSize(entity string, requested int) int {
	return entityaccess.PageSize(entity, requested)
}

func int32Clamped(v int) int32 {
	if v <= 0 {
		return 0
	}
	const maxInt32 = int(^uint32(0) >> 1)
	if v > maxInt32 {
		v = maxInt32
	}
	//nolint:gosec // value is clamped to int32 max above.
	return int32(v)
}

const maxCSVFieldCount = 50

func parseCSVFields(v string) []string {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			continue
		}
		out = append(out, trimmed)
		if len(out) >= maxCSVFieldCount {
			break
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func isClientDisconnectedDecodeError(ctx context.Context, err error) bool {
	if err == nil {
		return false
	}
	if ctxErr := ctx.Err(); errors.Is(ctxErr, context.Canceled) || errors.Is(ctxErr, context.DeadlineExceeded) {
		return true
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "client disconnected") ||
		strings.Contains(msg, "stream error") ||
		strings.Contains(msg, "broken pipe") ||
		strings.Contains(msg, "connection reset by peer")
}

func decodeEntityPageRequest(r *http.Request, dst any) error {
	bodyBytes, err := platformhttp.DrainBody(r)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return apperr.PayloadTooLarge("request body too large")
		}
		if isClientDisconnectedDecodeError(r.Context(), err) {
			return context.Canceled
		}
		return apperr.BadRequest("failed to read request body")
	}

	if err := json.NewDecoder(bytes.NewReader(bodyBytes)).Decode(dst); err != nil {
		if isClientDisconnectedDecodeError(r.Context(), err) {
			return context.Canceled
		}
		if errors.Is(err, io.EOF) {
			return apperr.BadRequest("empty request body")
		}

		logging.L(r.Context()).Debug("http.decode_error", slog.String("error", err.Error()))
		return apperr.BadRequest("invalid JSON payload")
	}
	return nil
}

func validateSearchAndGroupParams(entity, groupBy string, groupBuckets bool, searchFields []string) error {
	if strings.TrimSpace(groupBy) != "" && !safeIdentifier.MatchString(strings.TrimSpace(groupBy)) {
		return apperr.BadRequest(fmt.Sprintf("invalid group_by field: %q", groupBy))
	}
	if err := entitypolicy.ValidateGroupByStability(groupBy, groupBuckets); err != nil {
		return err
	}
	for _, field := range searchFields {
		trimmed := strings.TrimSpace(field)
		if trimmed == "" {
			continue
		}
		if !safeIdentifier.MatchString(trimmed) {
			return apperr.BadRequest(fmt.Sprintf("invalid search_fields value: %q", trimmed))
		}
	}
	return nil
}

// unreadableFields returns the named fields the caller's role may not read
// (field permissions, employee pay), as the row redaction would drop them.
func (h *EntityHandler) unreadableFields(ctx context.Context, entity string, fields []string) map[string]bool {
	probe := make(map[string]any, len(fields))
	for _, field := range fields {
		if field = strings.TrimSpace(field); field != "" {
			probe[field] = true
		}
	}
	if len(probe) == 0 {
		return nil
	}
	readable := h.access().Readable(ctx, entity, probe)
	hidden := make(map[string]bool)
	for field := range probe {
		if _, ok := readable[field]; !ok {
			hidden[field] = true
		}
	}
	return hidden
}

// readableSearchFields keeps the named search fields the caller's role may
// read. When it may read none of them the search matches on id alone: an empty
// list would fall back to the default search fields.
func readableSearchFields(fields []string, hidden map[string]bool) []string {
	if len(hidden) == 0 {
		return fields
	}
	readable := slices.DeleteFunc(slices.Clone(fields), func(field string) bool {
		return hidden[strings.TrimSpace(field)]
	})
	if len(readable) == 0 && len(fields) > 0 {
		return []string{"id"}
	}
	return readable
}

// restrictQueryToReadableFields keeps a list from telling the caller what a
// field its role may not read holds: the rows come back without the field,
// but group keys are returned, which rows a filter, a search or a rule matches
// says as much, and so does the order a sort puts them in. Such a field is
// refused as the group key and as a filter key (a list without its filter is
// every row), and skipped as a sort key, as a search field or as the field of
// a custom rule, facet or autocomplete filter, as a stored secret is
// (entitypolicy.SecretFields).
func (h *EntityHandler) restrictQueryToReadableFields(ctx context.Context, entity string, req *entityPageRequest) error {
	filtered, sorted := clientFilterFields(ctx, req.Filters), sortParamFields(req.Sort)
	fields := append([]string{req.GroupBy}, req.SearchFields...)
	fields = append(fields, advancedQueryFields(req.Query)...)
	fields = append(fields, filtered...)
	if len(sorted) > 0 {
		// A sort left with no key falls back to fallbackSortField.
		fields = append(append(fields, sorted...), fallbackSortField)
	}
	hidden := h.unreadableFields(ctx, entity, fields)
	if len(hidden) == 0 {
		return nil
	}
	if hidden[strings.TrimSpace(req.GroupBy)] {
		return apperr.Forbidden(fmt.Sprintf("group_by field %q is not available to your role", strings.TrimSpace(req.GroupBy)))
	}
	for _, field := range filtered {
		if hidden[field] {
			return apperr.Forbidden(fmt.Sprintf("filter field %q is not available to your role", field))
		}
	}
	req.Sort = readableSort(req.Sort, hidden)
	req.SearchFields = readableSearchFields(req.SearchFields, hidden)
	req.Query = withoutAdvancedQueryFields(req.Query, hidden)
	return nil
}

// clientFilterFields lists, in a fixed order, the fields the client's filters
// test: the keys of the request, before the server adds its own (data scope,
// soft delete, projection). A JSON path key (metadata->>'sku') tests its
// column and the record field of that name. tenant_id and company_id are left out when the session carries one:
// the repository replaces what the client sent with the session's
// (tenant.EnforceTenantScope), so the key tests nothing.
func clientFilterFields(ctx context.Context, filters map[string]any) []string {
	scope := tenant.FromContext(ctx)
	fields := make([]string, 0, len(filters))
	for _, key := range slices.Sorted(maps.Keys(filters)) {
		field, jsonKey, isPath := strings.Cut(key, "->>")
		field = strings.TrimSpace(field)
		if (field == "tenant_id" && scope.TenantID != "") || (field == "company_id" && scope.CompanyID != "") {
			continue
		}
		fields = append(fields, field)
		// raw_payload->>'salary' tests the record's own salary field: a role
		// that may not read salary may not filter on its JSON copy either.
		if jsonKey = strings.Trim(strings.TrimSpace(jsonKey), "'"); isPath && jsonKey != "" {
			fields = append(fields, jsonKey)
			if field == customfields.Column {
				fields = append(fields, customfields.Prefix+jsonKey)
			}
		}
	}
	return fields
}

// sortKeyField is the field one key of a sort parameter ("-created_at") orders by.
func sortKeyField(key string) string {
	return strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(key), "+-"))
}

// sortParamFields lists the fields a sort parameter ("-created_at,name") orders by.
func sortParamFields(sort string) []string {
	var fields []string
	for _, key := range strings.Split(sort, ",") {
		if field := sortKeyField(key); field != "" {
			fields = append(fields, field)
		}
	}
	return fields
}

// fallbackSortField orders a list whose every sort key was dropped.
const fallbackSortField = "created_at"

// readableSort drops the sort keys on the fields the caller's role may not
// read; the keys it may read stay. A sort left with no key becomes newest
// first, so a page whose own default sort is hidden still lists in a known
// order; when the role may not read created_at either, the sort is empty and
// the list keeps its own order, by id.
func readableSort(sort string, hidden map[string]bool) string {
	keys := strings.Split(sort, ",")
	kept := slices.DeleteFunc(slices.Clone(keys), func(key string) bool { return hidden[sortKeyField(key)] })
	switch {
	case len(kept) == len(keys):
		return sort
	case len(sortParamFields(strings.Join(kept, ","))) > 0:
		return strings.Join(kept, ",")
	case hidden[fallbackSortField]:
		return ""
	default:
		return "-" + fallbackSortField
	}
}

// advancedQueryRuleLists are the query keys holding a list of {field, ...} rules.
var advancedQueryRuleLists = []string{"custom_rules", "autocomplete_filters"}

func advancedRuleField(rule any) string {
	m, _ := rule.(map[string]any)
	field, _ := m["field"].(string)
	return strings.TrimSpace(field)
}

// advancedQueryFields lists the fields the advanced query filters by.
func advancedQueryFields(query map[string]any) []string {
	var fields []string
	for _, key := range advancedQueryRuleLists {
		rules, _ := query[key].([]any)
		for _, rule := range rules {
			fields = append(fields, advancedRuleField(rule))
		}
	}
	facets, _ := query["facets"].(map[string]any)
	for field := range facets {
		fields = append(fields, field)
	}
	return fields
}

// withoutAdvancedQueryFields returns a copy of query without the rules and
// facets on the hidden fields.
func withoutAdvancedQueryFields(query map[string]any, hidden map[string]bool) map[string]any {
	if len(query) == 0 {
		return query
	}
	out := maps.Clone(query)
	for _, key := range advancedQueryRuleLists {
		if rules, ok := query[key].([]any); ok {
			out[key] = slices.DeleteFunc(slices.Clone(rules), func(rule any) bool {
				return hidden[advancedRuleField(rule)]
			})
		}
	}
	if facets, ok := query["facets"].(map[string]any); ok {
		kept := maps.Clone(facets)
		maps.DeleteFunc(kept, func(field string, _ any) bool { return hidden[strings.TrimSpace(field)] })
		out["facets"] = kept
	}
	return out
}

// validateSortParam ensures each sort token (e.g. "-created_at,name") is a
// safe identifier and appears on the entity sort allowlist.
func validateSortParam(entity, sort string) error {
	trimmed := strings.TrimSpace(sort)
	if trimmed == "" {
		return nil
	}
	for _, part := range strings.Split(trimmed, ",") {
		token := strings.TrimSpace(part)
		if token == "" {
			continue
		}
		// Strip leading +/- direction prefix before identifier check.
		token = strings.TrimLeft(token, "+-")
		token = strings.TrimSpace(token)
		if _, custom := customfields.KeyOf(token); custom {
			if _, takes := customfields.RecordName(entity); takes {
				continue
			}
		}
		if token == "" || !safeIdentifier.MatchString(token) {
			return apperr.BadRequest(fmt.Sprintf("invalid sort field: %q", part))
		}
		if !entitypolicy.IsAllowedSortField(entity, token) {
			return apperr.BadRequest(fmt.Sprintf("sort field %q is not allowed for entity %q", token, entity))
		}
	}
	return nil
}
