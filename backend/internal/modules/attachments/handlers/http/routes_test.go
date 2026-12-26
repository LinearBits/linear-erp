package attachmentshttp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/modules/attachments/service"
	"github.com/LinearBits/linear-erp/internal/modules/attachments/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/storage"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

type stubRepo struct {
	types.Repository
	file *types.Attachment
}

func (r stubRepo) Get(_ context.Context, tenantID, companyID, id string) (*types.Attachment, error) {
	if r.file != nil && r.file.TenantID == tenantID && r.file.CompanyID == companyID && r.file.ID == id {
		cp := *r.file
		return &cp, nil
	}
	return nil, nil
}

type stubStorage struct {
	storage.Storage
	data []byte
}

func (s stubStorage) Download(context.Context, string) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(s.data)), nil
}

type stubRecords struct {
	openErr error
}

func (r stubRecords) Open(context.Context, string, string) (map[string]any, error) {
	if r.openErr != nil {
		return nil, r.openErr
	}
	return map[string]any{"status": "draft"}, nil
}
func (stubRecords) ShowsAll(context.Context, string, map[string]any) bool           { return true }
func (stubRecords) InScopeFor(context.Context, string, map[string]any, string) bool { return false }

func TestHandleDownloadSetsSecurityHeaders(t *testing.T) {
	t.Parallel()
	content := []byte("<script>alert(1)</script>")
	sum := sha256.Sum256(content)
	svc := service.New(nil, nil, stubRepo{file: &types.Attachment{
		ID: "f1", TenantID: "t1", CompanyID: "c1", EntityType: "customer", EntityID: "cust-1",
		FileName: "page.html", ContentType: "text/html", SizeBytes: int64(len(content)),
		SHA256: hex.EncodeToString(sum[:]), StorageKey: "private/t1/c1/f1",
	}}, stubStorage{data: content}, stubRecords{}, nil, authztest.DenyAll{}, nil, 1024)

	r := chi.NewRouter()
	r.Get("/attachments/{id}", NewRoutes(svc).HandleDownload)

	req := httptest.NewRequest(http.MethodGet, "/attachments/f1", nil)
	req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"}))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Disposition"); got != `attachment; filename=page.html` {
		t.Errorf("Content-Disposition = %q", got)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q", got)
	}
	if got := rec.Header().Get("Content-Security-Policy"); got != "default-src 'none'; sandbox" {
		t.Errorf("Content-Security-Policy = %q", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Errorf("Cache-Control = %q", got)
	}
	if !bytes.Equal(rec.Body.Bytes(), content) {
		t.Errorf("body mismatch: got %q", rec.Body.String())
	}
}

func TestHandleUploadRefusesBeforeReadingBody(t *testing.T) {
	t.Parallel()
	svc := service.New(nil, nil, stubRepo{}, stubStorage{}, stubRecords{openErr: apperr.NotFoundMsg("missing")}, nil, authztest.DenyAll{}, nil, 1024)

	r := chi.NewRouter()
	r.Post("/attachments/{entityType}/{entityId}", NewRoutes(svc).HandleUpload)

	req := httptest.NewRequest(http.MethodPost, "/attachments/Customer/nope", bytes.NewBufferString("unused"))
	req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"}))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (body=%s)", rec.Code, rec.Body.String())
	}
}
