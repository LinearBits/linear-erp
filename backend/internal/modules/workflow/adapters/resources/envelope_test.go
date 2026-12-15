package resources

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

func serve(t *testing.T, h *HTTP, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := chi.NewRouter()
	h.MountRoutes(r)
	req := httptest.NewRequest(method, "/tenants/tenant-1"+path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func openHTTP(deps HTTPDeps) *HTTP {
	deps.AuthView = func(*http.Request) error { return nil }
	deps.AuthEdit = func(*http.Request) error { return nil }
	deps.DecodeJSON = platformhttp.DecodeJSON
	deps.RespondErr = platformhttp.RespondError
	return NewHTTP(deps)
}

// dataOf decodes the {"data": ...} envelope of a success response.
func dataOf(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var env struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	return env.Data
}

func TestSecretResponses_ShareOneEnvelope(t *testing.T) {
	h := openHTTP(HTTPDeps{
		CreateSecret: func(_ context.Context, name, _ string) (*Secret, error) {
			return &Secret{ID: "sec-1", Name: name}, nil
		},
		GetSecret:    func(_ context.Context, id string) (*Secret, error) { return &Secret{ID: id, Name: "API_KEY"}, nil },
		DeleteSecret: func(context.Context, string) error { return nil },
		ListSecrets:  func(context.Context) ([]Secret, error) { return nil, nil },
	})
	rec := serve(t, h, http.MethodPost, "/secrets", `{"name":"API_KEY","value":"s3cr3t-value"}`)
	if rec.Code != http.StatusCreated || dataOf(t, rec)["id"] != "sec-1" {
		t.Fatalf("POST /secrets: status=%d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "s3cr3t-value") {
		t.Fatalf("the secret value came back: %s", rec.Body.String())
	}
	if rec := serve(t, h, http.MethodDelete, "/secrets/x1", ""); rec.Code != http.StatusOK || dataOf(t, rec)["id"] != "x1" {
		t.Errorf("DELETE /secrets/x1 must answer {id}, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := serve(t, h, http.MethodGet, "/secrets", ""); !strings.Contains(rec.Body.String(), `"secrets":[]`) {
		t.Errorf("an empty list is an array: %s", rec.Body.String())
	}
}

// The response type has no member for the secret value, so whatever the
// service hands back, the API cannot serialise one.
func TestSecretView_HasNoSecretMembers(t *testing.T) {
	typ := reflect.TypeOf(Secret{})
	for i := 0; i < typ.NumField(); i++ {
		if name := typ.Field(i).Name; name == "Value" || name == "Data" || name == "Token" {
			t.Errorf("Secret.%s can carry a secret to the client", name)
		}
	}
}

func TestSecretErrors_KeepTheirStatus(t *testing.T) {
	h := openHTTP(HTTPDeps{
		UpdateSecret: func(context.Context, string, string, string) (*Secret, error) {
			return nil, apperr.Conflict(`a secret named "API_KEY" already exists`)
		},
		CreateSecret: func(context.Context, string, string) (*Secret, error) {
			return nil, apperr.Validation("name is required")
		},
	})
	if rec := serve(t, h, http.MethodPut, "/secrets/s1", `{"name":"API_KEY","value":"v"}`); rec.Code != http.StatusConflict {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := serve(t, h, http.MethodPost, "/secrets", `{}`); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := serve(t, h, http.MethodPost, "/secrets", `{`); rec.Code != http.StatusBadRequest {
		t.Fatalf("malformed JSON must be 400, got %d", rec.Code)
	}
}
