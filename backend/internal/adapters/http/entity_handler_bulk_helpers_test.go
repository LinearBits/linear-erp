package http

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestDecodeJSONStrict(t *testing.T) {
	t.Run("valid single object", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"a":1}`))
		var out map[string]any
		if err := decodeJSONStrict(r, &out); err != nil {
			t.Fatal(err)
		}
		if out["a"] != float64(1) {
			t.Fatalf("%v", out["a"])
		}
	})

	t.Run("invalid JSON", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{`))
		var out map[string]any
		if err := decodeJSONStrict(r, &out); err == nil {
			t.Fatal("expected error")
		}
	})

	t.Run("rejects trailing JSON", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"a":1}{"b":2}`))
		var out map[string]any
		if err := decodeJSONStrict(r, &out); err == nil {
			t.Fatal("expected error for trailing tokens")
		}
	})
}

// A bulk refusal says which item it is about; a server failure keeps the
// operation for the log.
func TestBulkItemErrorNamesTheItem(t *testing.T) {
	refused := bulkItemError("bulk_delete", 2, "p-9", apperr.Conflict("this product is still used by invoices"))
	if refused.Message != "Item 3: this product is still used by invoices" || refused.Status != http.StatusConflict {
		t.Fatalf("refusal = %d %q", refused.Status, refused.Message)
	}
	failed := bulkItemError("bulk_create", 0, "", errors.New("connection reset"))
	if !strings.HasPrefix(failed.Message, "bulk_create item 0") || failed.Status != http.StatusInternalServerError {
		t.Fatalf("server failure = %d %q", failed.Status, failed.Message)
	}
}
