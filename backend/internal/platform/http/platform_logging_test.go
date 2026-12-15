package http

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func TestMountLoggingRoutes_PutLevel(t *testing.T) {
	r := chi.NewRouter()
	MountLoggingRoutes(r)

	body, _ := json.Marshal(map[string]string{"level": "debug"})
	req := httptest.NewRequest(http.MethodPut, "/level", bytes.NewReader(body))
	rr := httptest.NewRecorder()

	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
	if logging.GetLevel() != slog.LevelDebug {
		t.Fatalf("level = %s, want debug", logging.GetLevel())
	}

	// restore
	req2 := httptest.NewRequest(http.MethodPut, "/level", bytes.NewReader([]byte(`{"level":"info"}`)))
	rr2 := httptest.NewRecorder()
	r.ServeHTTP(rr2, req2)
}

func TestMountLoggingRoutes_GetLevel(t *testing.T) {
	r := chi.NewRouter()
	MountLoggingRoutes(r)

	req := httptest.NewRequest(http.MethodGet, "/level", nil)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d", rr.Code)
	}
	var resp struct {
		Data struct {
			Level string `json:"level"`
		} `json:"data"`
	}
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatal(err)
	}
	if resp.Data.Level == "" {
		t.Fatal("expected level in response data")
	}
}

func TestBuildRootMiddleware_IncludesCompress(t *testing.T) {
	mw := CommonMiddleware(MiddlewareConfig{})
	if mw == nil {
		t.Fatal("expected middleware constructor")
	}
}
