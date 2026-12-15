package http

import (
	"context"
	"net/http"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func selectListExecutionPlan(
	req normalizedListRequest,
	opts listQueryOpts,
	cacheAvailable bool,
) listExecutionPlan {
	switch {
	case req.request.Cursor != "":
		return listExecutionPlan{kind: listExecutionCursor}
	case req.advancedRequested && !req.includeItems && !req.groupedQuery:
		return listExecutionPlan{kind: listExecutionCount, advancedCount: true}
	case req.advancedRequested:
		return listExecutionPlan{kind: listExecutionAdvanced}
	case !req.includeItems && req.countMode != countModePending:
		return listExecutionPlan{kind: listExecutionCount}
	case opts.useCache && cacheAvailable && cachePlanAllowed(req):
		return listExecutionPlan{kind: listExecutionCache}
	default:
		return listExecutionPlan{kind: listExecutionSimple}
	}
}

func cachePlanAllowed(req normalizedListRequest) bool {
	// Allow up to page 10 so commonly-browsed deep list pages also benefit from
	// the entity list cache. Version-based invalidation on writes still evicts all pages.
	const maxCachePage = 10
	return req.page <= maxCachePage && req.countMode != countModePending
}

func (h *EntityHandler) executeListPlan(
	w http.ResponseWriter,
	r *http.Request,
	req normalizedListRequest,
	plan listExecutionPlan,
	opts listQueryOpts,
) {
	switch plan.kind {
	case listExecutionCursor:
		h.executeCursorListPlan(w, r, req, opts)
	case listExecutionAdvanced:
		h.executeAdvancedListPlan(w, r, req, opts)
	case listExecutionCount:
		h.executeCountListPlan(w, r, req, plan, opts)
	case listExecutionCache:
		h.executeCachedListPlan(w, r, req, opts)
	default:
		h.executeSimpleListPlan(w, r, req)
	}
}

func (h *EntityHandler) executeSimpleListPlan(
	w http.ResponseWriter,
	r *http.Request,
	req normalizedListRequest,
) {
	var (
		items []map[string]any
		total int64
		err   error
	)

	if req.countMode == countModePending {
		if req.includeItems {
			items, err = h.listDataOnly(r.Context(), req.entity, req.filters, int32Clamped(req.limit), req.offset)
		} else {
			items = []map[string]any{}
		}
	} else if req.includeItems {
		// A list counts its rows only when asked; this branch owes the client a total.
		items, total, err = req.service.List(r.Context(), pagination.IncludeTotal(req.filters), int32Clamped(req.limit), req.offset)
	} else {
		total, err = req.service.Count(r.Context(), req.filters)
		items = []map[string]any{}
	}
	if err != nil {
		logEntityInfraError(
			r.Context(), "http.entity.list.simple_failed",
			"http.EntityHandler.executeSimpleListPlan", "list", req.entity, err,
		)
		platformhttp.RespondError(w, r, err)
		return
	}

	// B-A2: strip fields the role cannot read per field_permissions policy.
	items = h.secureListItems(r.Context(), req, items)

	if req.countMode == countModePending {
		w.Header().Set("Cache-Control", entityListPendingCacheControl)
		if listETag := entityListContentETag(r.Context(), req.entity, items); listETag != "" {
			w.Header().Set("ETag", listETag)
			if clientETagMatches(r.Header.Get("If-None-Match"), listETag) {
				h.respondEntityNotModified(w, listETag)
				return
			}
		}
	}

	totalVal := any(total)
	totalPending := false
	if req.countMode == countModePending {
		totalVal = nil
		totalPending = true
	}

	h.writeListResponse(
		w,
		req.responseModePaginated,
		items,
		totalVal,
		totalPending,
		req.includeItems && req.limit > 0 && len(items) == req.limit,
		req.page,
		req.responseSize(),
		req.countMode,
	)
}

func (h *EntityHandler) executeCursorListPlan(
	w http.ResponseWriter,
	r *http.Request,
	req normalizedListRequest,
	opts listQueryOpts,
) {
	items, _, remaining, err := req.service.ListWithCursor(r.Context(), req.filters, int32Clamped(req.limit), req.request.Cursor)
	if err != nil {
		logEntityInfraError(
			r.Context(), "http.entity.list.cursor_failed",
			"http.EntityHandler.executeCursorListPlan", "list_cursor", req.entity, err,
		)
		platformhttp.RespondError(w, r, apperr.Wrap(opts.errPrefix+" failed", err))
		return
	}
	if items == nil {
		items = []map[string]any{}
	}
	items = h.secureListItems(r.Context(), req, items)

	var total int64
	totalPending := req.countMode == countModePending
	if req.countMode == countModeExact {
		total, err = req.service.Count(r.Context(), req.filters)
		if err != nil {
			logEntityInfraError(
				r.Context(), "http.entity.list.cursor_count_failed",
				"http.EntityHandler.executeCursorListPlan", "count", req.entity, err,
			)
			platformhttp.RespondError(w, r, apperr.Wrap(opts.errPrefix+" count failed", err))
			return
		}
	}

	h.cursorPageResponse(w, items, total, remaining, totalPending, req.countMode)
}

func (h *EntityHandler) executeAdvancedListPlan(
	w http.ResponseWriter,
	r *http.Request,
	req normalizedListRequest,
	opts listQueryOpts,
) {
	params := buildAdvancedQueryPageParams(req)
	res, err := req.service.QueryPage(r.Context(), params)
	if err != nil {
		h.respondAdvancedListError(w, r, req.entity, opts.errPrefix, err)
		return
	}
	if res.Items == nil {
		res.Items = []map[string]any{}
	}
	res.Items = h.secureListItems(r.Context(), req, res.Items)
	if params.AllowFirstPageTotal && res.Total == nil &&
		res.FirstPageTotal != nil && *res.FirstPageTotal == int64(len(res.Items)) {
		res.Total = res.FirstPageTotal
	}
	// Grouped pages return the same rows again per group: redact them too.
	for key, rows := range res.Groups {
		res.Groups[key] = h.secureListItems(r.Context(), req, rows)
	}
	if req.responseModePaginated || req.groupedQuery {
		h.writeAdvancedListPayload(w, req, res)
		return
	}

	total := int64(len(res.Items))
	if res.Total != nil {
		total = *res.Total
	}
	h.writeListResponse(
		w,
		false,
		res.Items,
		total,
		res.Total == nil,
		req.limit > 0 && len(res.Items) == req.limit,
		req.page,
		req.limit,
		req.countMode,
	)
}

func (h *EntityHandler) executeCountListPlan(
	w http.ResponseWriter,
	r *http.Request,
	req normalizedListRequest,
	plan listExecutionPlan,
	opts listQueryOpts,
) {
	if plan.advancedCount {
		total, err := req.service.CountAdvanced(r.Context(), buildAdvancedQueryPageParams(req))
		if err != nil {
			logEntityInfraError(
				r.Context(), "http.entity.list.count_advanced_failed",
				"http.EntityHandler.executeCountListPlan", "count_advanced", req.entity, err,
			)
			platformhttp.RespondError(w, r, apperr.Wrap(opts.errPrefix+" count "+req.entity, err))
			return
		}
		h.writeListResponse(w, false, []map[string]any{}, total, false, false, req.page, req.limit, countModeExact)
		return
	}

	total, err := h.listCountOnly(r.Context(), req.entity, req.filters)
	if err != nil {
		logEntityInfraError(
			r.Context(), "http.entity.list.count_failed",
			"http.EntityHandler.executeCountListPlan", "count", req.entity, err,
		)
		platformhttp.RespondError(w, r, err)
		return
	}
	h.writeListResponse(
		w,
		req.responseModePaginated,
		[]map[string]any{},
		total,
		false,
		false,
		req.page,
		req.responseSize(),
		req.countMode,
	)
}

func (h *EntityHandler) executeCachedListPlan(
	w http.ResponseWriter,
	r *http.Request,
	req normalizedListRequest,
	opts listQueryOpts,
) {
	if h.cache == nil {
		h.executeSimpleListPlan(w, r, req)
		return
	}

	scope := tenant.FromContext(r.Context())
	items, total, err := h.cache.GetEntityListOrFetch(
		r.Context(),
		req.entity,
		scope.TenantID,
		scope.CompanyID,
		req.filters,
		req.limit,
		int(req.offset),
		func(ctx context.Context, _ int64) ([]map[string]any, int64, error) {
			return req.service.List(ctx, pagination.IncludeTotal(req.filters), int32Clamped(req.limit), req.offset)
		},
	)
	if err != nil {
		logEntityInfraError(
			r.Context(), "http.entity.list.cache_failed",
			"http.EntityHandler.executeCachedListPlan", "cache_fetch", req.entity, err,
		)
		platformhttp.RespondError(w, r, apperr.Wrap(opts.errPrefix+" "+req.entity, err))
		return
	}
	if items == nil {
		items = []map[string]any{}
	}
	items = h.secureListItems(r.Context(), req, items)
	out := items
	if req.limit > 0 && len(out) > req.limit {
		out = out[:req.limit]
	}

	h.writeListResponse(
		w,
		req.responseModePaginated,
		out,
		total,
		false,
		req.limit > 0 && len(out) == req.limit,
		req.page,
		req.responseSize(),
		req.countMode,
	)
}
