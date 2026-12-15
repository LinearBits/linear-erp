package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"go.opentelemetry.io/otel/attribute"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
)

// flexibleFilters is a map[string]any that also accepts an empty JSON array
// (which some frontend clients send for "no filters") and normalises it to an
// empty map so downstream code never has to handle that shape.
type flexibleFilters map[string]any

func (f *flexibleFilters) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		*f = nil
		return nil
	}
	if trimmed[0] == '[' {
		*f = make(map[string]any)
		return nil
	}

	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}
	*f = m
	return nil
}

type entityPageRequest struct {
	Filters      flexibleFilters `json:"filters"`
	Cursor       string          `json:"cursor"`
	Limit        int             `json:"limit"`
	Size         int             `json:"size"`
	Page         int             `json:"page"`
	Sort         string          `json:"sort"`
	CountMode    string          `json:"count_mode"`
	IncludeItems *bool           `json:"include_items"`
	Q            string          `json:"q"`
	SearchFields []string        `json:"search_fields"`
	GroupBy      string          `json:"group_by"`
	GroupValue   string          `json:"group_value"`
	GroupBuckets bool            `json:"group_buckets"`
	ResponseMode string          `json:"response_mode"`
	Query        map[string]any  `json:"query"`
	Fields       []string        `json:"fields"`
}

type listQueryOpts struct {
	spanName  string
	errPrefix string
	useCache  bool
}

type listExecutionKind string

const (
	listExecutionSimple   listExecutionKind = "simple"
	listExecutionCursor   listExecutionKind = "cursor"
	listExecutionAdvanced listExecutionKind = "advanced"
	listExecutionCount    listExecutionKind = "count_only"
	listExecutionCache    listExecutionKind = "cache"
)

type normalizedListRequest struct {
	entity                string
	filters               map[string]any
	request               entityPageRequest
	service               crud.Service
	page                  int
	size                  int
	limit                 int
	offset                int32
	countMode             string
	includeItems          bool
	responseModePaginated bool
	advancedRequested     bool
	groupedQuery          bool
	offsetWarning         bool
	// scopeOnlyColumns are selected for the data-scope check of the rows and
	// are not part of what the caller asked for (listProjection).
	scopeOnlyColumns []string
}

type listExecutionPlan struct {
	kind          listExecutionKind
	advancedCount bool
}

// boolFromQueryMap extracts a boolean value from a JSON query map by key.
func boolFromQueryMap(m map[string]any, key string) bool {
	if m == nil {
		return false
	}
	switch v := m[key].(type) {
	case bool:
		return v
	case string:
		return strings.EqualFold(strings.TrimSpace(v), "true")
	default:
		return false
	}
}

func (h *EntityHandler) cursorPageResponse(
	w http.ResponseWriter,
	items []map[string]any,
	total int64,
	remaining int64,
	totalPending bool,
	countMode string,
) {
	hasMore := remaining > 0
	resp := map[string]any{
		"items":      items,
		"remaining":  remaining,
		"has_more":   hasMore,
		"count_mode": countMode,
	}
	if totalPending {
		resp["total"] = nil
		resp["total_pending"] = true
	} else {
		resp["total"] = total
		resp["total_pending"] = false
	}
	if hasMore && len(items) > 0 {
		if lastID, ok := items[len(items)-1]["id"].(string); ok {
			resp["next_cursor"] = lastID
		}
	}
	resp["items"] = items
	platformhttp.RespondJSON(w, http.StatusOK, resp)
}

func (h *EntityHandler) listDataOnly(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, error) {
	svc := h.getService(entity)
	return svc.ListData(ctx, filters, limit, offset)
}

func (h *EntityHandler) listCountOnly(ctx context.Context, entity string, filters map[string]any) (int64, error) {
	svc := h.getService(entity)
	return svc.Count(ctx, filters)
}

func (h *EntityHandler) handleList(w http.ResponseWriter, r *http.Request) {
	req, err := readEntityPageRequest(r, true)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return
		}
		platformhttp.RespondError(w, r, err)
		return
	}
	h.executeListQuery(w, r, req, listQueryOpts{spanName: "entity.list", errPrefix: "list", useCache: true})
}

func (h *EntityHandler) handleFilter(w http.ResponseWriter, r *http.Request) {
	req, err := readEntityPageRequest(r, false)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return
		}
		platformhttp.RespondError(w, r, err)
		return
	}
	h.executeListQuery(w, r, req, listQueryOpts{spanName: "entity.filter", errPrefix: "filter", useCache: false})
}

func (h *EntityHandler) executeListQuery(
	w http.ResponseWriter,
	r *http.Request,
	req entityPageRequest,
	opts listQueryOpts,
) {
	entity := h.resolveEntity(r)

	ctx, span := observability.StartSpan(r.Context(), opts.spanName)
	defer span.End()
	span.SetAttributes(attribute.String("entity", entity))
	r = r.WithContext(ctx)

	normalized, err := h.normalizeListRequest(r, entity, req)
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if normalized.offsetWarning {
		platformhttp.RespondError(w, r, apperr.BadRequest(
			"pagination offset exceeds maximum depth; use cursor pagination for deep lists",
		))
		return
	}

	h.executeListPlan(w, r, normalized, selectListExecutionPlan(normalized, opts, h.cache != nil), opts)
}

func readEntityPageRequest(r *http.Request, allowQuery bool) (entityPageRequest, error) {
	var req entityPageRequest
	if allowQuery && r.Method != http.MethodPost {
		return parseEntityPageQueryRequest(r)
	}
	if err := decodeEntityPageRequest(r, &req); err != nil {
		return entityPageRequest{}, err
	}
	return req, nil
}

func parseEntityPageQueryRequest(r *http.Request) (entityPageRequest, error) {
	var req entityPageRequest
	req.Cursor = r.URL.Query().Get("cursor")
	if v := r.URL.Query().Get("page"); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			req.Page = parsed
		}
	}
	if v := r.URL.Query().Get("size"); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			req.Size = parsed
		}
	}
	if v := r.URL.Query().Get("limit"); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			req.Limit = parsed
		}
	}
	req.CountMode = r.URL.Query().Get("count_mode")
	req.Sort = strings.TrimSpace(r.URL.Query().Get("sort"))
	req.Q = r.URL.Query().Get("q")
	req.SearchFields = parseCSVFields(r.URL.Query().Get("search_fields"))
	req.GroupBy = strings.TrimSpace(r.URL.Query().Get("group_by"))
	req.GroupValue = strings.TrimSpace(r.URL.Query().Get("group_value"))
	if v := r.URL.Query().Get("group_buckets"); v != "" {
		if parsed, err := strconv.ParseBool(v); err == nil {
			req.GroupBuckets = parsed
		}
	}
	req.ResponseMode = strings.TrimSpace(r.URL.Query().Get("response_mode"))
	req.Fields = parseCSVFields(r.URL.Query().Get("fields"))
	if v := r.URL.Query().Get("include_items"); v != "" {
		if parsed, err := strconv.ParseBool(v); err == nil {
			req.IncludeItems = &parsed
		}
	}
	// The advanced query (custom rules, facets) travels as one JSON parameter
	// on a GET. Ignoring it returned the unfiltered list.
	if v := strings.TrimSpace(r.URL.Query().Get("query")); v != "" {
		if err := json.Unmarshal([]byte(v), &req.Query); err != nil {
			return entityPageRequest{}, apperr.BadRequest("invalid query parameter: expected a JSON object")
		}
	}
	return req, nil
}

func (h *EntityHandler) normalizeListRequest(
	r *http.Request,
	entity string,
	req entityPageRequest,
) (normalizedListRequest, error) {
	if err := validateSearchAndGroupParams(entity, req.GroupBy, req.GroupBuckets, req.SearchFields); err != nil {
		return normalizedListRequest{}, err
	}
	if err := validateSearchAndGroupParams(entity, "", false, req.Fields); err != nil {
		return normalizedListRequest{}, err
	}
	if err := h.restrictQueryToReadableFields(r.Context(), entity, &req); err != nil {
		return normalizedListRequest{}, err
	}
	filters, err := h.access().ScopeFilters(r.Context(), entity, req.Filters)
	if err != nil {
		return normalizedListRequest{}, err
	}
	projection, scopeOnlyColumns := listProjection(entity, req.Fields, h.access().ScopeColumns(r.Context(), entity))
	if len(projection) > 0 {
		filters["__fields"] = projection
	}
	if err := validateSortParam(entity, req.Sort); err != nil {
		return normalizedListRequest{}, err
	}
	// A cursor page lists by id only: it used to drop q, sort, group_by and
	// query silently and return a wider list than the caller asked for.
	if strings.TrimSpace(req.Cursor) != "" && listUsesAdvancedPath(req) {
		return normalizedListRequest{}, apperr.BadRequest(
			"cursor pagination cannot be combined with q, search_fields, sort, group_by or query; use page instead",
		)
	}

	size, page, err := resolveRequestedPage(req.Size, req.Limit, req.Page)
	if err != nil {
		return normalizedListRequest{}, err
	}

	pageReq := platformhttp.PageRequest{Page: page, Size: size}
	limit := clampEntityListSize(entity, pageReq.NormalizedSize())
	normalizedPage := pageReq.NormalizedPage()
	// Page from the entity-capped size: page 2 of a size-200 Sale request
	// (capped to 100) must start at row 100, not 200.
	offset := pagination.Int32Offset(normalizedPage, limit)
	if offset >= maxOffsetDepth {
		return normalizedListRequest{}, apperr.BadRequest(
			"pagination depth limit exceeded; use cursor pagination",
		)
	}

	return normalizedListRequest{
		entity:                entity,
		filters:               filters,
		request:               req,
		service:               h.getService(entity),
		page:                  normalizedPage,
		size:                  size,
		limit:                 limit,
		offset:                offset,
		countMode:             normalizeCountMode(req.CountMode),
		includeItems:          includeItemsOrDefault(req.IncludeItems),
		responseModePaginated: strings.EqualFold(strings.TrimSpace(req.ResponseMode), "paginated"),
		advancedRequested:     listUsesAdvancedPath(req),
		groupedQuery:          strings.TrimSpace(req.GroupBy) != "" || req.GroupBuckets,
		offsetWarning:         offset >= maxOffsetDepth,
		scopeOnlyColumns:      scopeOnlyColumns,
	}, nil
}

func listUsesAdvancedPath(req entityPageRequest) bool {
	return strings.TrimSpace(req.Q) != "" ||
		len(req.SearchFields) > 0 ||
		strings.TrimSpace(req.GroupBy) != "" ||
		req.GroupBuckets ||
		strings.TrimSpace(req.Sort) != "" ||
		len(req.Query) > 0
}
