package http

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func (h *EntityHandler) writeListResponse(
	w http.ResponseWriter,
	paginated bool,
	items []map[string]any,
	total any,
	totalPending bool,
	hasMore bool,
	page, size int,
	countMode string,
) {
	standardized := items
	if paginated {
		platformhttp.RespondJSON(w, http.StatusOK, map[string]any{
			"items":         standardized,
			"total":         total,
			"total_pending": totalPending,
			"has_more":      hasMore,
			"page":          page,
			"size":          size,
			"count_mode":    countMode,
		})
		return
	}
	platformhttp.RespondJSONWithMeta(w, http.StatusOK, standardized, map[string]any{
		"total":         total,
		"total_pending": totalPending,
		"has_more":      hasMore,
		"page":          page,
		"size":          size,
		"count_mode":    countMode,
	})
}

func (h *EntityHandler) writeAdvancedListPayload(
	w http.ResponseWriter,
	req normalizedListRequest,
	res plugincaps.QueryPageResult,
) {
	payload := map[string]any{
		"items":      res.Items,
		"has_more":   req.limit > 0 && len(res.Items) == req.limit,
		"page":       req.page,
		"size":       req.limit,
		"count_mode": req.countMode,
	}
	if res.Total != nil {
		payload["total"] = *res.Total
		payload["total_pending"] = false
	} else {
		payload["total"] = 0
		payload["total_pending"] = true
	}
	if strings.TrimSpace(res.GroupBy) != "" {
		payload["groups"] = res.Groups
		payload["group_counts"] = res.GroupCounts
		payload["group_order"] = res.GroupOrder
		payload["group_by"] = res.GroupBy
		if res.TotalGroups != nil {
			payload["total_groups"] = *res.TotalGroups
		} else {
			payload["total_groups"] = 0
		}
	}
	platformhttp.RespondJSON(w, http.StatusOK, payload)
}

func (h *EntityHandler) respondAdvancedListError(
	w http.ResponseWriter,
	r *http.Request,
	entity, errPrefix string,
	err error,
) {
	if errors.Is(err, context.Canceled) {
		logging.InfraEvent(
			r.Context(), slog.LevelInfo, "http.entity.list.query_page_canceled",
			slog.String("entity", entity),
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "http.EntityHandler.respondAdvancedListError"),
			slog.String(logging.FieldFailureStep, "query_page"),
		)
	} else if !isEntityClientError(err) {
		logging.InfraEvent(
			r.Context(), slog.LevelError, "http.entity.list.query_page_failed",
			slog.String("entity", entity),
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "http.EntityHandler.respondAdvancedListError"),
			slog.String(logging.FieldFailureStep, "query_page"),
		)
	}
	platformhttp.RespondError(w, r, apperr.Wrap(errPrefix+" "+entity, err))
}
