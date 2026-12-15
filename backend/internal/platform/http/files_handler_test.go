package http

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/platform/storage"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var pngBytes = append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0}, 64)...)

func newTestFilesHandler(t *testing.T, maxBytes int64) (*FilesHandler, http.Handler) {
	t.Helper()
	h := NewFilesHandler(storage.NewLocalStorage(t.TempDir()), maxBytes)
	r := chi.NewRouter()
	r.Post("/files", h.HandleUpload)
	r.Get("/public/files/*", h.HandlePublicFile)
	return h, r
}

func uploadRequest(t *testing.T, ctx context.Context, filename string, content []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write(content)
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/files", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return req.WithContext(ctx)
}

func companyCtx() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1", CompanyID: "c-1", UserID: "u-1"})
}

func TestFiles_UploadAndServe(t *testing.T) {
	_, router := newTestFilesHandler(t, 1<<20)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, uploadRequest(t, companyCtx(), "Photo.PNG", pngBytes))
	if rec.Code != http.StatusOK {
		t.Fatalf("upload status %d: %s", rec.Code, rec.Body.String())
	}
	var env struct {
		Data struct {
			Key  string `json:"key"`
			URL  string `json:"url"`
			Size int64  `json:"size"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	out := env.Data
	if !strings.HasPrefix(out.Key, "t-1/c-1/") || !strings.HasSuffix(out.Key, ".png") || out.Size != int64(len(pngBytes)) {
		t.Fatalf("upload response %+v", out)
	}
	if out.URL != PublicFilesPath+out.Key {
		t.Fatalf("url %q", out.URL)
	}

	// Served without credentials, with the allowlisted type.
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/public/files/"+out.Key, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("serve status %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "image/png" {
		t.Fatalf("content type %q", got)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.HasPrefix(rec.Header().Get("Content-Disposition"), "inline") {
		t.Fatalf("headers %v", rec.Header())
	}
	if body, _ := io.ReadAll(rec.Body); !bytes.Equal(body, pngBytes) {
		t.Fatal("served bytes differ")
	}
}

func TestFiles_UploadRefusals(t *testing.T) {
	_, router := newTestFilesHandler(t, 1024)
	cases := []struct {
		name     string
		ctx      context.Context
		filename string
		content  []byte
		want     int
	}{
		{"anonymous", context.Background(), "a.png", pngBytes, http.StatusUnauthorized},
		{"no company", tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1", UserID: "u-1"}), "a.png", pngBytes, http.StatusForbidden},
		{"svg", companyCtx(), "a.svg", []byte("<svg xmlns='http://www.w3.org/2000/svg'/>"), http.StatusUnprocessableEntity},
		{"no extension", companyCtx(), "noext", pngBytes, http.StatusUnprocessableEntity},
		{"html as txt", companyCtx(), "a.txt", []byte("<html><script>alert(1)</script></html>"), http.StatusUnprocessableEntity},
		{"html as png", companyCtx(), "a.png", []byte("<html></html>"), http.StatusUnprocessableEntity},
		{"xls without magic", companyCtx(), "a.xls", []byte("not-an-ole-doc"), http.StatusUnprocessableEntity},
		{"too large", companyCtx(), "a.txt", bytes.Repeat([]byte("a"), 4096), http.StatusRequestEntityTooLarge},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, uploadRequest(t, tc.ctx, tc.filename, tc.content))
		if rec.Code != tc.want {
			t.Errorf("%s: status %d, want %d (%s)", tc.name, rec.Code, tc.want, rec.Body.String())
		}
	}
}

func TestFiles_PublicFileRefusesBadKeys(t *testing.T) {
	_, router := newTestFilesHandler(t, 1<<20)
	for _, key := range []string{
		"t-1/c-1/../../etc/passwd",
		"t-1/c-1/not-a-uuid.png",
		"t-1/c-1/0b7d1f7e-8a8b-4c1c-9d59-7a8c5f1e2d3a.svg",
		"t-1/0b7d1f7e-8a8b-4c1c-9d59-7a8c5f1e2d3a.png",
		"t-1/c-1/0b7d1f7e-8a8b-4c1c-9d59-7a8c5f1e2d3a.png",
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/public/files/"+key, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", key, rec.Code)
		}
	}
}

func TestFiles_SignedURLRequiredWhenKeySet(t *testing.T) {
	h := NewFilesHandler(storage.NewLocalStorage(t.TempDir()), 1<<20).WithSigningKey([]byte("test-signing-secret-32-bytes-ok"))
	r := chi.NewRouter()
	r.Post("/files", h.HandleUpload)
	r.Get("/public/files/*", h.HandlePublicFile)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, uploadRequest(t, companyCtx(), "Photo.PNG", pngBytes))
	if rec.Code != http.StatusOK {
		t.Fatalf("upload status %d: %s", rec.Code, rec.Body.String())
	}
	var env struct {
		Data struct {
			Key string `json:"key"`
			URL string `json:"url"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	prefix := PublicFilesPath + env.Data.Key + "?sig="
	if !strings.HasPrefix(env.Data.URL, prefix) || strings.Contains(env.Data.URL, "exp=") {
		t.Fatalf("stored url %q, want a permanent signed url", env.Data.URL)
	}
	sig := strings.TrimPrefix(env.Data.URL, prefix)

	get := func(target string, scope *tenant.Scope) int {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		if scope != nil {
			req = req.WithContext(tenant.WithScope(req.Context(), *scope))
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Code
	}
	// The stored url works from any host, with no tenant in scope.
	if code := get("/public/files/"+strings.TrimPrefix(env.Data.URL, PublicFilesPath), nil); code != http.StatusOK {
		t.Fatalf("signed GET status %d", code)
	}
	// Without the signature even the owning tenant's host is refused.
	if code := get("/public/files/"+env.Data.Key, &tenant.Scope{TenantID: "t-1"}); code != http.StatusNotFound {
		t.Fatalf("unsigned GET status %d, want 404", code)
	}
	// A signature is bound to its key: it opens no other object.
	other := "t-2/c-1/0b7d1f7e-8a8b-4c1c-9d59-7a8c5f1e2d3a.png"
	if code := get("/public/files/"+other+"?sig="+sig, nil); code != http.StatusNotFound {
		t.Fatalf("reused signature status %d, want 404", code)
	}
	if code := get("/public/files/"+env.Data.Key+"?sig="+strings.Repeat("0", len(sig)), nil); code != http.StatusNotFound {
		t.Fatalf("forged signature status %d, want 404", code)
	}
}

func TestAllowedUpload_rejectsXls(t *testing.T) {
	if err := AllowedUpload("sheet.xls", []byte("not ole")); err == nil {
		t.Fatal("expected xls rejection")
	}
}

// A dedicated files key signs new URLs while URLs signed with an earlier key
// (the JWT secret, before FILES_SIGNING_KEY or a rotation) keep opening.
func TestFiles_EarlierSigningKeyStillOpens(t *testing.T) {
	store := storage.NewLocalStorage(t.TempDir())
	old := NewFilesHandler(store, 1<<20).WithSigningKey([]byte("old-jwt-secret-old-jwt-secret-00"))
	cur := NewFilesHandler(store, 1<<20).WithSigningKey([]byte("dedicated-files-key-dedicated-00"), []byte("old-jwt-secret-old-jwt-secret-00"))
	stranger := NewFilesHandler(store, 1<<20).WithSigningKey([]byte("dedicated-files-key-dedicated-00"))

	up := chi.NewRouter()
	up.Post("/files", old.HandleUpload)
	rec := httptest.NewRecorder()
	up.ServeHTTP(rec, uploadRequest(t, companyCtx(), "Photo.PNG", pngBytes))
	if rec.Code != http.StatusOK {
		t.Fatalf("upload status %d: %s", rec.Code, rec.Body.String())
	}
	var env struct {
		Data struct {
			Key string `json:"key"`
			URL string `json:"url"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	get := func(h *FilesHandler, target string) int {
		r := chi.NewRouter()
		r.Get(PublicFilesPath+"*", h.HandlePublicFile)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		return rec.Code
	}
	if code := get(cur, env.Data.URL); code != http.StatusOK {
		t.Fatalf("url signed with the earlier key: status %d, want 200", code)
	}
	if code := get(stranger, env.Data.URL); code != http.StatusNotFound {
		t.Fatalf("url signed with a dropped key: status %d, want 404", code)
	}
	if code := get(cur, cur.PublicURL(env.Data.Key)); code != http.StatusOK {
		t.Fatalf("url signed with the current key: status %d, want 200", code)
	}
	if cur.PublicURL(env.Data.Key) == env.Data.URL {
		t.Fatal("new urls must be signed with the dedicated key")
	}
}
