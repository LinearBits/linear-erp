package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestListMetaForItems(t *testing.T) {
	meta := ListMetaForItems(3)
	if meta.Total != 3 || meta.Page != 1 || meta.Size != 3 || meta.HasMore {
		t.Fatalf("got %+v", meta)
	}
	neg := ListMetaForItems(-5)
	if neg.Total != 0 || neg.Size != 0 {
		t.Fatalf("negative count clamped: %+v", neg)
	}
}

func TestVersionHandler(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/version", nil)
	rec := httptest.NewRecorder()
	VersionHandler()(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
}
