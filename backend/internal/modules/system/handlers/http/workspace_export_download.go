package systemhttp

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/workspacedata"
)

// exportDownloadLimit replaces the server's write timeout for a copy, which can
// be large and go to a slow line.
const exportDownloadLimit = 2 * time.Hour

// MountWorkspaceExportDownload serves a finished copy to whoever holds a link
// for it. The browser starts the download itself, so it carries no session: the
// signature in the link is the whole check, and it lasts minutes.
func MountWorkspaceExportDownload(r chi.Router, workspaces *workspacedata.Service) {
	r.Get("/system/workspace-exports/{id}", func(w http.ResponseWriter, req *http.Request) {
		logging.SetRequestLogTarget(req.Context(), "system", "workspace_export_download")
		query := req.URL.Query()
		// The request's own time limit is meant for pages, and the store reads the
		// file under this context. A browser that leaves ends the copy below.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(req.Context()), exportDownloadLimit)
		defer cancel()
		file, size, name, err := workspaces.OpenExport(ctx, chi.URLParam(req, "id"), query.Get("expires"), query.Get("sig"))
		if err != nil {
			platformhttp.RespondError(w, req, err)
			return
		}
		defer func() { _ = file.Close() }()
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(exportDownloadLimit))
		header := w.Header()
		header.Set("Content-Type", "application/zip")
		header.Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
		header.Set("Cache-Control", "no-store")
		header.Set("X-Content-Type-Options", "nosniff")
		if size > 0 {
			header.Set("Content-Length", strconv.FormatInt(size, 10))
		}
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, file)
	})
}
