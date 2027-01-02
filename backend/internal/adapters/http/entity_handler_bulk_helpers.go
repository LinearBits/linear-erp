package http

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

const (
	bulkCreateLimit = 500
	bulkUpdateLimit = 100
	bulkDeleteLimit = 100
	bulkOpTimeout   = 120 * time.Second
)

func decodeJSONStrict(r *http.Request, out any) error {
	if err := platformhttp.DecodeJSONStrict(r, out); err != nil {
		if errors.Is(err, io.EOF) {
			return apperr.BadRequest("empty request body")
		}
		return err
	}
	return nil
}

func bulkOpContext(r *http.Request) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(r.Context(), bulkOpTimeout)
	return ctx, cancel
}

func (h *EntityHandler) runInTx(ctx context.Context, fn func(context.Context) error) error {
	return h.access().InTx(ctx, fn)
}

// lockForGenericWrite row-locks the records a generic write is about to
// change; see entityaccess.Service.LockForWrite. It must run inside the
// write's transaction.
func (h *EntityHandler) lockForGenericWrite(ctx context.Context, entity string, ids []string) error {
	return h.access().LockForWrite(ctx, entity, ids)
}

// prefetchBulkEntities loads rows for the given IDs via batched List(id $in)
// instead of N individual Gets.
func prefetchBulkEntities(ctx context.Context, svc crud.Service, ids []string) (map[string]map[string]any, error) {
	out := make(map[string]map[string]any, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	unique := make([]any, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	const batchSize = 100
	for start := 0; start < len(unique); start += batchSize {
		end := start + batchSize
		if end > len(unique) {
			end = len(unique)
		}
		batch := unique[start:end]
		rows, _, err := svc.List(ctx, map[string]any{
			"id":           map[string]any{"$in": batch},
			"__full_row":   true,
			"__skip_total": true,
		}, int32(len(batch)), 0)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			id, _ := row["id"].(string)
			if id == "" {
				continue
			}
			out[id] = row
		}
		// Fallback to Get for IDs missing from List (repos that ignore $in filters).
		for _, raw := range batch {
			id, _ := raw.(string)
			if id == "" {
				continue
			}
			if _, ok := out[id]; ok {
				continue
			}
			row, err := svc.Get(ctx, id)
			if err != nil {
				if apperr.IsNotFound(err) {
					continue
				}
				return nil, err
			}
			out[id] = row
		}
	}
	return out, nil
}

// bulkItemError is the error of item i (0-based) of a bulk request. A refusal
// the person reads names the item (1-based), since apperr.Wrap keeps only the
// cause's own words for it; anything else keeps op and the item for the log.
func bulkItemError(op string, i int, id string, err error) *apperr.AppError {
	where := fmt.Sprintf("%s item %d", op, i)
	if id != "" {
		where += " (id=" + id + ")"
	}
	wrapped := apperr.Wrap(where, err)
	if apperr.IsClientStatus(wrapped) {
		wrapped.Message = fmt.Sprintf("Item %d: %s", i+1, wrapped.Message)
	}
	return wrapped
}
