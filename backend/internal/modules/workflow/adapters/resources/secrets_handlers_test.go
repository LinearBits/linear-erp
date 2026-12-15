package resources

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

func testSecretsHTTP() *HTTP {
	return NewHTTP(HTTPDeps{
		AuthView:   func(*http.Request) error { return nil },
		AuthEdit:   func(*http.Request) error { return nil },
		DecodeJSON: platformhttp.DecodeJSON,
		RespondErr: platformhttp.RespondError,
		ListSecrets: func(context.Context) ([]Secret, error) {
			return []Secret{{ID: "sec-1", Name: "API_KEY"}}, nil
		},
		CreateSecret: func(_ context.Context, name, _ string) (*Secret, error) {
			return &Secret{ID: "sec-new", Name: name}, nil
		},
		GetSecret: func(_ context.Context, id string) (*Secret, error) {
			return &Secret{ID: id, Name: "API_KEY"}, nil
		},
	})
}

func TestListSecrets_HTTP(t *testing.T) {
	h := testSecretsHTTP()
	r := chi.NewRouter()
	h.MountRoutes(r)

	req := httptest.NewRequest(http.MethodGet, "/tenants/tenant-1/secrets", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var env struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode: %v", err)
	}
	secrets, ok := env.Data["secrets"].([]any)
	if !ok || len(secrets) != 1 {
		t.Fatalf("unexpected secrets: %#v", env.Data)
	}
}

func TestCreateSecret_HTTP(t *testing.T) {
	h := testSecretsHTTP()
	r := chi.NewRouter()
	h.MountRoutes(r)

	body := bytes.NewBufferString(`{"name":"WEBHOOK","value":"secret"}`)
	req := httptest.NewRequest(http.MethodPost, "/tenants/tenant-1/secrets", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestGetSecret_HTTP(t *testing.T) {
	h := testSecretsHTTP()
	r := chi.NewRouter()
	h.MountRoutes(r)

	req := httptest.NewRequest(http.MethodGet, "/tenants/tenant-1/secrets/sec-1", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
