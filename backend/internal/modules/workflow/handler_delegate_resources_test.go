package workflow

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestHandlerDelegate_ResourceHTTP(t *testing.T) {
	h := newDelegateTestHandler(t, &secretsPool{})
	if h.resourceHTTP() == nil {
		t.Fatal("expected resource HTTP")
	}
	r := chi.NewRouter()
	h.mountResourceRoutes(r)
	rec := httptest.NewRecorder()
	req := withDelegateParams(
		delegateAdminRequest(http.MethodGet, "/secrets", ""),
		"tenantId", "t1",
	)
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK && rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandlerDelegate_ResourceHTTP_Caches(t *testing.T) {
	h := newDelegateTestHandler(t, &secretsPool{})
	first := h.resourceHTTP()
	second := h.resourceHTTP()
	if first == nil || second == nil {
		t.Fatal("expected resource HTTP")
	}
	if first != second {
		t.Fatal("expected cached resource HTTP handler")
	}
}

func TestWireSliceAndConvertPtr(t *testing.T) {
	svc := newDelegateTestHandler(t, &secretsPool{}).svc()
	listFn := wireSlice[Secret, wireTestSecret](svc.ListSecrets)
	items, err := listFn(extendedDelegateCtx())
	if err != nil || len(items) != 1 {
		t.Fatalf("wireSlice: %+v err=%v", items, err)
	}
	sec := Secret{ID: "s1", Name: "n"}
	out, err := convertPtr[Secret, wireTestSecret](&sec, nil)
	if err != nil || out.ID != "s1" {
		t.Fatalf("convertPtr: %+v err=%v", out, err)
	}
}

type wireTestSecret struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func TestDecodeJSON_BadRequest(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{"))
	var body map[string]any
	err := decodeJSON(req, &body)
	if err == nil {
		t.Fatal("expected decode error")
	}
	if !strings.Contains(err.Error(), "malformed json body") {
		t.Fatalf("unexpected error: %v", err)
	}
}
