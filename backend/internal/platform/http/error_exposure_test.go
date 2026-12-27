package http

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func TestRespondErrorHidesInternalDetailUnlessEnabled(t *testing.T) {
	leaky := errors.New(`dial tcp 10.0.0.5:5432: connection refused; SELECT * FROM "users"`)
	cases := []struct {
		name        string
		expose      bool
		err         error
		wantStatus  int
		wantMessage string
		wantReason  string
		wantDetails bool
	}{
		{
			name:        "wrapped driver error hidden",
			err:         apperr.Wrap("load customer", leaky),
			wantStatus:  http.StatusInternalServerError,
			wantMessage: internalErrorClientMessage,
		},
		{
			name:        "plain error hidden",
			err:         leaky,
			wantStatus:  http.StatusInternalServerError,
			wantMessage: internalErrorClientMessage,
		},
		{
			name:        "internal details hidden",
			err:         apperr.Internal("boom", leaky).WithDetails(map[string]any{"sqlstate": "42P01"}),
			wantStatus:  http.StatusInternalServerError,
			wantMessage: internalErrorClientMessage,
		},
		{
			name:        "wrapped driver error exposed in development",
			expose:      true,
			err:         apperr.Wrap("load customer", leaky),
			wantStatus:  http.StatusInternalServerError,
			wantMessage: "load customer: dial tcp",
		},
		{
			name:        "client error untouched",
			err:         apperr.Validation("name is required").WithDetails(map[string]any{"field": "name"}),
			wantStatus:  http.StatusUnprocessableEntity,
			wantMessage: "name is required",
			wantReason:  "name_is_required",
			wantDetails: true,
		},
		{
			name:        "service unavailable untouched",
			err:         apperr.ServiceUnavailable("redis required for idempotency"),
			wantStatus:  http.StatusServiceUnavailable,
			wantMessage: "redis required for idempotency",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ConfigureInternalErrorDetail(tc.expose)
			t.Cleanup(func() { ConfigureInternalErrorDetail(false) })

			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/x", nil)
			req = req.WithContext(logging.WithRequestID(req.Context(), "req-123"))
			RespondError(rec, req, tc.err)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			var body ErrorResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if !strings.HasPrefix(body.Error.Message, tc.wantMessage) || body.Error.Detail != body.Error.Message {
				t.Fatalf("message = %q / detail = %q, want prefix %q", body.Error.Message, body.Error.Detail, tc.wantMessage)
			}
			if body.Error.Reason != tc.wantReason {
				t.Fatalf("reason = %q, want %q", body.Error.Reason, tc.wantReason)
			}
			if (body.Error.Details != nil) != tc.wantDetails {
				t.Fatalf("details = %v, want present=%t", body.Error.Details, tc.wantDetails)
			}
			if body.Error.RequestID != "req-123" {
				t.Fatal("request_id missing")
			}
			if !tc.expose && strings.Contains(rec.Body.String(), "10.0.0.5") {
				t.Fatalf("response leaked internal detail: %s", rec.Body.String())
			}
		})
	}
}
