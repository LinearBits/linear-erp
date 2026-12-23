package http

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// A request that found no turn among others changing the same records says so,
// however the services wrapped the database's answer.
func TestRespondErrorAsksToTryAgainWhenRecordsAreBusy(t *testing.T) {
	for name, err := range map[string]error{
		"deadlock":              &pgconn.PgError{Code: "40P01"},
		"serialization failure": fmt.Errorf("transaction failed: %w", apperr.Internal("sales_order_hold.lock", &pgconn.PgError{Code: "40001"})),
		"lock timeout":          apperr.Wrap("lock customer", &pgconn.PgError{Code: "55P03"}),
		"stale snapshot":        fmt.Errorf("payment: %w", db.ErrStaleSnapshot),
	} {
		t.Run(name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			RespondError(rec, httptest.NewRequest(http.MethodPost, "/", nil), err)
			var body ErrorResponse
			if decodeErr := json.Unmarshal(rec.Body.Bytes(), &body); decodeErr != nil {
				t.Fatal(decodeErr)
			}
			// A till keeps an offline sale waiting on this status and sends it again.
			if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" || body.Error.Message != busyClientMessage {
				t.Fatalf("answer = %d %q %+v", rec.Code, rec.Header().Get("Retry-After"), body.Error)
			}
		})
	}
	rec := httptest.NewRecorder()
	RespondError(rec, httptest.NewRequest(http.MethodPost, "/", nil), &pgconn.PgError{Code: "42P01"})
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("a missing table = %d", rec.Code)
	}
}
