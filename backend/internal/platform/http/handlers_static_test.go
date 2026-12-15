package http

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenAPISpecHandler_ServesJSONFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "swagger.json")
	if err := os.WriteFile(path, []byte(`{"openapi":"3.1.0"}`), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/openapi.json", nil)
	rec := httptest.NewRecorder()
	OpenAPISpecHandler(path).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); !strings.Contains(got, "application/json") {
		t.Fatalf("content-type=%q, want application/json", got)
	}
	if body := strings.TrimSpace(rec.Body.String()); body != `{"openapi":"3.1.0"}` {
		t.Fatalf("body=%q", body)
	}
}

func TestOpenAPISpecHandler_DirectoryReturnsNotFound(t *testing.T) {
	dir := t.TempDir()

	req := httptest.NewRequest(http.MethodGet, "/openapi.json", nil)
	rec := httptest.NewRecorder()
	OpenAPISpecHandler(dir).ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d, want 404", rec.Code)
	}
}

func TestAPIDocsHandler_MethodNotAllowed(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "index.html")
	if err := os.WriteFile(path, []byte(`<html></html>`), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/docs", nil)
	rec := httptest.NewRecorder()
	APIDocsHandler(path).ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status=%d, want 405", rec.Code)
	}
}

func TestStaticDocsHandlersResolveBackendRootFromForeignWorkingDirectory(t *testing.T) {
	backendRoot := t.TempDir()
	openAPIPath := filepath.Join(backendRoot, "docs", "swagger", "swagger.json")
	docsPath := filepath.Join(backendRoot, "docs", "api", "index.html")
	for path, body := range map[string]string{
		openAPIPath: `{"openapi":"3.1.0"}`,
		docsPath:    `<html>API docs</html>`,
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("create parent directory: %v", err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatalf("write static asset: %v", err)
		}
	}

	t.Setenv("BACKEND_ROOT", backendRoot)
	t.Chdir(t.TempDir())

	tests := []struct {
		name        string
		requestPath string
		handler     http.Handler
		wantBody    string
	}{
		{
			name:        "OpenAPI",
			requestPath: "/openapi.json",
			handler:     OpenAPISpecHandler("docs/swagger/swagger.json"),
			wantBody:    `{"openapi":"3.1.0"}`,
		},
		{
			name:        "API docs",
			requestPath: "/docs",
			handler:     APIDocsHandler("docs/api/index.html"),
			wantBody:    `<html>API docs</html>`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, test.requestPath, nil)
			rec := httptest.NewRecorder()
			test.handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("status=%d, want 200; body=%s", rec.Code, rec.Body.String())
			}
			if body := strings.TrimSpace(rec.Body.String()); body != test.wantBody {
				t.Fatalf("body=%q, want %q", body, test.wantBody)
			}
		})
	}
}
