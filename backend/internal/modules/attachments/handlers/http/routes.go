// Package attachmentshttp serves the bytes of the files kept with records.
package attachmentshttp

import (
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/modules/attachments/service"
	"github.com/LinearBits/linear-erp/internal/modules/attachments/types"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// Routes serves uploads and downloads.
type Routes struct{ svc *service.Service }

// NewRoutes returns the handlers over svc.
func NewRoutes(svc *service.Service) *Routes { return &Routes{svc: svc} }

// HandleUpload keeps the multipart field "file" with the record in the path.
// ?upload_id names the upload, so a retry is the same file.
func (h *Routes) HandleUpload(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "attachments", "upload")
	entityType, entityID := chi.URLParam(r, "entityType"), chi.URLParam(r, "entityId")
	if err := h.svc.CheckAdd(r.Context(), entityType, entityID); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	up, err := platformhttp.ReadUpload(w, r, h.svc.MaxBytes())
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	defer up.Close()
	f, err := h.svc.Add(r.Context(), types.AddRequest{
		EntityType: entityType, EntityID: entityID, Kind: r.URL.Query().Get("kind"), UploadKey: r.URL.Query().Get("upload_id"),
		FileName: up.Name, ContentType: up.ContentType, SizeBytes: up.Size, SHA256: up.SHA256, Body: up.File,
	})
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, f)
}

// HandleDownload sends a file to be saved, never to be shown in the page: a
// stored file must not run as part of the app.
func (h *Routes) HandleDownload(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "attachments", "download")
	f, body, err := h.svc.Open(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	defer body.Close()
	hdr := w.Header()
	hdr.Set("Content-Type", f.ContentType)
	hdr.Set("Content-Length", strconv.FormatInt(f.SizeBytes, 10))
	hdr.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.FileName}))
	hdr.Set("X-Content-Type-Options", "nosniff")
	hdr.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	hdr.Set("Cache-Control", "private, no-store")
	if _, err := io.Copy(w, body); err != nil {
		logging.LogInfraFailure(r.Context(), "attachments.download_failed", "attachmentshttp.HandleDownload", "copy_body", err)
	}
}
