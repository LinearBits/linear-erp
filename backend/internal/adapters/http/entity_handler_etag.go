package http

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// entityListPendingCacheControl lets the browser keep a list page but makes it
// ask before reusing it. The request's company and tenant travel in headers,
// not in the URL: a page that could be reused unasked for 30 seconds was shown
// again after a company switch, and after a write to the list.
const entityListPendingCacheControl = "private, no-cache"

// entityItemETag identifies a record as this caller reads it: a hash of the
// returned (field-redacted) body. An updated_at-based tag was the same for
// every caller, so after a role switch a conditional GET was answered 304 and
// the browser showed the previous role's unredacted copy. It is strong, so
// If-Match on an update can compare it.
func entityItemETag(ctx context.Context, entity, id string, item map[string]any) string {
	id = strings.TrimSpace(id)
	if id == "" || item == nil {
		return ""
	}
	encoded, err := json.Marshal(item)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "http.entity.etag.item_marshal_failed",
			slog.String("entity", entity),
			slog.String("entity_id", id),
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "http.entityItemETag"),
			slog.String(logging.FieldFailureStep, "marshal"),
		)
		return ""
	}
	sum := sha256.Sum256(encoded)
	return fmt.Sprintf(`"%s:%s:%s"`, entity, id, hex.EncodeToString(sum[:16]))
}

// entityListContentETag identifies a list page by the rows it returns to this
// caller. The newest updated_at, which it replaces, does not change when a row
// other than the newest is deleted or leaves the filter, nor with the company,
// so a conditional GET was answered 304 for a list that had changed.
func entityListContentETag(ctx context.Context, entity string, items []map[string]any) string {
	encoded, err := json.Marshal(items)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "http.entity.etag.list_marshal_failed",
			slog.String("entity", entity),
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "http.entityListContentETag"),
			slog.String(logging.FieldFailureStep, "marshal"),
		)
		return ""
	}
	sum := sha256.Sum256(encoded)
	return fmt.Sprintf(`W/"list:%s:%s"`, entity, hex.EncodeToString(sum[:16]))
}

// clientETagMatches reports whether If-None-Match matches the current ETag (strong or weak).
func clientETagMatches(ifNoneMatch, etag string) bool {
	ifNoneMatch = strings.TrimSpace(ifNoneMatch)
	etag = strings.TrimSpace(etag)
	if ifNoneMatch == "" || etag == "" {
		return false
	}
	if ifNoneMatch == "*" {
		return true
	}
	for _, part := range strings.Split(ifNoneMatch, ",") {
		candidate := strings.TrimSpace(part)
		if candidate == "" {
			continue
		}
		if strings.EqualFold(candidate, etag) {
			return true
		}
		if strings.HasPrefix(strings.ToLower(candidate), "w/") {
			candidate = "W/" + strings.TrimSpace(candidate[2:])
		}
		if strings.HasPrefix(strings.ToLower(etag), "w/") {
			normETag := "W/" + strings.TrimSpace(etag[2:])
			if strings.EqualFold(candidate, normETag) {
				return true
			}
		}
	}
	return false
}

func (h *EntityHandler) respondEntityNotModified(w http.ResponseWriter, etag string) {
	if etag != "" {
		w.Header().Set("ETag", etag)
	}
	w.WriteHeader(http.StatusNotModified)
}
