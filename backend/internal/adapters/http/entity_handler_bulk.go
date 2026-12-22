package http

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func logEntityInfraError(ctx context.Context, event, location, step, entity string, err error) {
	if err == nil || isEntityClientError(err) {
		return
	}
	level := slog.LevelError
	if logging.IsContextCanceled(err) {
		level = slog.LevelInfo
	}
	logging.InfraEvent(
		ctx, level, event,
		logging.ErrorAttr(err),
		slog.String(logging.FieldFailureLocation, location),
		slog.String(logging.FieldFailureStep, step),
		slog.String("entity", entity),
	)
}

func isEntityClientError(err error) bool {
	return apperr.IsBadRequest(err) ||
		apperr.IsNotFound(err) ||
		apperr.IsConflict(err) ||
		apperr.IsForbidden(err)
}

func (h *EntityHandler) handleBulkCreate(w http.ResponseWriter, r *http.Request) {
	entity := h.resolveEntity(r)
	svc := h.getService(entity)

	var body struct {
		Items []map[string]any `json:"items"`
	}
	if err := decodeJSONStrict(r, &body); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}

	if len(body.Items) == 0 {
		platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"created": 0, "results": []map[string]any{}})
		return
	}

	if len(body.Items) > bulkCreateLimit {
		platformhttp.RespondError(
			w,
			r,
			apperr.BadRequest(fmt.Sprintf("bulk_create limit exceeded: max %d items", bulkCreateLimit)),
		)
		return
	}

	var results []map[string]any
	execFn := func(ctx context.Context) error {
		// A serialization failure re-runs execFn (TxManager retry): start
		// each attempt with empty results so the response counts one run.
		results = nil
		for i, item := range body.Items {
			item = h.auth.StripUnpermittedFields(ctx, entity, item, plugincaps.ActionCreate)
			if err := entitypolicy.PrepareGenericCreate(entity, item); err != nil {
				return bulkItemError("bulk_create", i, "", err)
			}
			res, err := svc.Create(ctx, item)
			if err != nil {
				logEntityInfraError(
					ctx, "http.entity.bulk.create_failed",
					"http.EntityHandler.handleBulkCreate", "create", entity, err,
				)
				return bulkItemError("bulk_create", i, "", err)
			}
			if err := h.checkWrittenRow(ctx, entity, res, plugincaps.ActionCreate); err != nil {
				return bulkItemError("bulk_create", i, "", err)
			}
			results = append(results, h.readable(ctx, entity, res))
		}
		return nil
	}
	ctx, cancel := bulkOpContext(r)
	defer cancel()
	if err := h.runInTx(ctx, execFn); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}

	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{
		"created": len(results),
		"results": results,
	})
}

func (h *EntityHandler) handleBulkUpdate(w http.ResponseWriter, r *http.Request) {
	entity := h.resolveEntity(r)
	svc := h.getService(entity)

	var body struct {
		Items []map[string]any `json:"items"`
	}
	if err := decodeJSONStrict(r, &body); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}

	if len(body.Items) == 0 {
		platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"updated": 0, "results": []map[string]any{}})
		return
	}

	if len(body.Items) > bulkUpdateLimit {
		platformhttp.RespondError(
			w,
			r,
			apperr.BadRequest(fmt.Sprintf("bulk_update limit exceeded: max %d items", bulkUpdateLimit)),
		)
		return
	}

	updated := 0
	skipped := 0
	var results []map[string]any
	execFn := func(ctx context.Context) error {
		updated, skipped, results = 0, 0, nil
		ids := make([]string, 0, len(body.Items))
		seen := make(map[string]struct{}, len(body.Items))
		for _, item := range body.Items {
			id, _ := item["id"].(string)
			if id == "" {
				skipped++
				continue
			}
			// Each item is checked against the row as prefetched, so a second
			// patch of the same record would be checked against a stale row.
			if _, dup := seen[id]; dup {
				return apperr.BadRequest(fmt.Sprintf("bulk_update lists id %s more than once", id))
			}
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
		if err := h.lockForGenericWrite(ctx, entity, ids); err != nil {
			return apperr.Wrap("bulk_update lock", err)
		}
		existingByID, err := prefetchBulkEntities(ctx, svc, ids)
		if err != nil {
			logEntityInfraError(
				ctx, "http.entity.bulk.update_prefetch_failed",
				"http.EntityHandler.handleBulkUpdate", "prefetch", entity, err,
			)
			return apperr.Wrap("bulk_update prefetch", err)
		}
		for i, item := range body.Items {
			id, _ := item["id"].(string)
			if id == "" {
				continue
			}
			item = h.auth.StripUnpermittedFields(ctx, entity, item, plugincaps.ActionEdit)
			existing, ok := existingByID[id]
			if !ok {
				err := apperr.NotFound(entity, id)
				logEntityInfraError(
					ctx, "http.entity.bulk.update_get_failed",
					"http.EntityHandler.handleBulkUpdate", "get", entity, err,
				)
				return bulkItemError("bulk_update", i, id, err)
			}
			if !h.access().InScopeFor(ctx, entity, existing, plugincaps.ActionEdit) {
				return apperr.Forbidden("record outside data scope")
			}
			if err := entitypolicy.PrepareGenericUpdate(entity, existing, item); err != nil {
				return bulkItemError("bulk_update", i, id, err)
			}
			res, err := svc.Update(ctx, id, item)
			if err != nil {
				logEntityInfraError(
					ctx, "http.entity.bulk.update_failed",
					"http.EntityHandler.handleBulkUpdate", "update", entity, err,
				)
				return bulkItemError("bulk_update", i, id, err)
			}
			if err := h.checkWrittenRow(ctx, entity, res, plugincaps.ActionEdit); err != nil {
				return bulkItemError("bulk_update", i, id, err)
			}
			updated++
			results = append(results, h.readable(ctx, entity, res))
		}
		return nil
	}
	ctx, cancel := bulkOpContext(r)
	defer cancel()
	if err := h.runInTx(ctx, execFn); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}

	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{
		"updated": updated,
		"skipped": skipped,
		"results": results,
	})
}

func (h *EntityHandler) handleBulkDelete(w http.ResponseWriter, r *http.Request) {
	entity := h.resolveEntity(r)
	svc := h.getService(entity)

	var body struct {
		IDs []string `json:"ids"`
	}
	if err := decodeJSONStrict(r, &body); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}

	if len(body.IDs) == 0 {
		platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"deleted": 0})
		return
	}

	if len(body.IDs) > bulkDeleteLimit {
		platformhttp.RespondError(
			w,
			r,
			apperr.BadRequest(fmt.Sprintf("bulk_delete limit exceeded: max %d items", bulkDeleteLimit)),
		)
		return
	}

	deleted := 0
	execFn := func(ctx context.Context) error {
		deleted = 0
		if err := h.lockForGenericWrite(ctx, entity, body.IDs); err != nil {
			return apperr.Wrap("bulk_delete lock", err)
		}
		existingByID, err := prefetchBulkEntities(ctx, svc, body.IDs)
		if err != nil {
			logEntityInfraError(
				ctx, "http.entity.bulk.delete_prefetch_failed",
				"http.EntityHandler.handleBulkDelete", "prefetch", entity, err,
			)
			return apperr.Wrap("bulk_delete prefetch", err)
		}
		for i, id := range body.IDs {
			if err := h.guardImportBatchDelete(ctx, entity, id); err != nil {
				return bulkItemError("bulk_delete", i, id, err)
			}
			existing, ok := existingByID[id]
			if !ok {
				err := apperr.NotFound(entity, id)
				logEntityInfraError(
					ctx, "http.entity.bulk.delete_get_failed",
					"http.EntityHandler.handleBulkDelete", "get", entity, err,
				)
				return bulkItemError("bulk_delete", i, id, err)
			}
			if !h.access().InScopeFor(ctx, entity, existing, plugincaps.ActionDelete) {
				return apperr.Forbidden("record outside data scope")
			}
			if err := entitypolicy.CheckGenericDelete(entity, existing); err != nil {
				return bulkItemError("bulk_delete", i, id, err)
			}
			if err := svc.Delete(ctx, id); err != nil {
				logEntityInfraError(
					ctx, "http.entity.bulk.delete_failed",
					"http.EntityHandler.handleBulkDelete", "delete", entity, err,
				)
				return bulkItemError("bulk_delete", i, id, err)
			}
			deleted++
		}
		return nil
	}
	ctx, cancel := bulkOpContext(r)
	defer cancel()
	if err := h.runInTx(ctx, execFn); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}

	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{
		"deleted": deleted,
	})
}
