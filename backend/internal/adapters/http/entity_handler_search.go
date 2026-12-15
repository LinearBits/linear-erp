package http

import (
	"net/http"

	"go.opentelemetry.io/otel/attribute"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

type entitySearchRequest struct {
	Q            string   `json:"q"`
	Limit        int      `json:"limit"`
	Size         int      `json:"size"`
	Page         int      `json:"page"`
	SearchFields []string `json:"search_fields"`
	CountMode    string   `json:"count_mode"`
	IncludeItems *bool    `json:"include_items"`
}

func (h *EntityHandler) handleSearch(w http.ResponseWriter, r *http.Request) {
	entity := h.resolveEntity(r)

	ctx, span := observability.StartSpan(r.Context(), "entity.search")
	defer span.End()
	span.SetAttributes(attribute.String("entity", entity))
	r = r.WithContext(ctx)

	if !h.checkPermission(r, entity, "view") {
		platformhttp.RespondError(w, r, apperr.Forbidden("permission denied"))
		return
	}

	var req entitySearchRequest
	if err := platformhttp.DecodeJSON(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if err := validateSearchAndGroupParams(entity, "", false, req.SearchFields); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}

	size, normalizedPage, err := resolveRequestedPage(req.Size, req.Limit, req.Page)
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	pageReq := platformhttp.PageRequest{
		Page: normalizedPage,
		Size: size,
	}
	limit, off := pageReq.Normalize()
	page := pageReq.NormalizedPage()
	size = pageReq.NormalizedSize()

	searchFields := readableSearchFields(req.SearchFields, h.unreadableFields(r.Context(), entity, req.SearchFields))
	searchCtx := crud.WithSearchFields(r.Context(), searchFields)
	svc := h.getService(entity)
	items, total, err := svc.SearchPage(searchCtx, req.Q, int(limit), int(off))
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}

	if items == nil {
		items = []map[string]any{}
	}

	// Defense in depth: apply row/data scope and field redaction even when the
	// repository SearchPage path does not inject scope filters.
	originalCount := len(items)
	scoped := make([]map[string]any, 0, len(items))
	for _, item := range items {
		if h.access().InScope(r.Context(), entity, item) {
			scoped = append(scoped, item)
		}
	}
	items = h.stripReadRestrictedFieldsBatch(r.Context(), entity, scoped)

	totalExact := true
	if len(scoped) != originalCount {
		// Post-filter removed rows outside data scope; DB total would leak counts.
		total = int64(len(scoped))
		totalExact = false
	}

	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{
		"items":         items,
		"total":         total,
		"total_exact":   totalExact,
		"total_pending": false,
		"count_mode":    countModeExact,
		"page":          page,
		"size":          size,
	})
}
