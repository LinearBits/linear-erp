package http

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// BWC-212: entity handler errors use RFC 7807 problem+json envelope.
func TestEntityHandler_InvalidEntityName_ReturnsRFC7807Problem(t *testing.T) {
	handler := entityHandlerWithAdminScope(newMockRepo())
	longName := strings.Repeat("a", 150)
	resp := doEntityGet(t, handler, "/"+longName+"/schema")
	if resp.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", resp.Code)
	}
	if ct := resp.Header().Get("Content-Type"); !strings.Contains(ct, "application/problem+json") {
		t.Fatalf("Content-Type = %q, want application/problem+json", ct)
	}
	var body struct {
		Error struct {
			Type   string `json:"type"`
			Title  string `json:"title"`
			Status int    `json:"status"`
			Code   string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v body=%s", err, resp.Body.String())
	}
	if body.Error.Status != http.StatusBadRequest {
		t.Fatalf("error.status = %d", body.Error.Status)
	}
	if body.Error.Code != string(apperr.CodeValidation) && body.Error.Code != string(apperr.CodeBadRequest) {
		t.Fatalf("unexpected error.code %q", body.Error.Code)
	}
	if body.Error.Type == "" || body.Error.Title == "" {
		t.Fatalf("missing RFC7807 type/title: %+v", body.Error)
	}
}
