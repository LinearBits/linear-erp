package systemhttp

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/personaldata"
)

const privacyCopyLimit = 10 * time.Minute

// MountPrivacyCopyDownload serves one person's copy to whoever holds a link for
// it. Like the workspace copy it carries no session: the signature in the link
// is the whole check, and it lasts minutes. The copy is written when it is
// asked for and kept nowhere.
func MountPrivacyCopyDownload(r chi.Router, privacy *personaldata.Service) {
	r.Get("/system/privacy-copies/{tenant}/{company}/{id}", func(w http.ResponseWriter, req *http.Request) {
		logging.SetRequestLogTarget(req.Context(), "system", "privacy_copy_download")
		query := req.URL.Query()
		ctx, cancel := context.WithTimeout(context.WithoutCancel(req.Context()), privacyCopyLimit)
		defer cancel()
		ctx, request, name, err := privacy.OpenCopy(ctx, chi.URLParam(req, "tenant"), chi.URLParam(req, "company"), chi.URLParam(req, "id"),
			query.Get("expires"), query.Get("sig"))
		if err != nil {
			platformhttp.RespondError(w, req, err)
			return
		}
		// Written in full before the first byte is sent, so a failure is an error
		// page and never half a file.
		file, err := os.CreateTemp("", "privacy-copy-*.zip")
		if err != nil {
			platformhttp.RespondError(w, req, err)
			return
		}
		defer func() { _ = file.Close(); _ = os.Remove(file.Name()) }()
		if err := privacy.WriteCopy(ctx, request, file); err != nil {
			platformhttp.RespondError(w, req, err)
			return
		}
		size, err := file.Seek(0, io.SeekCurrent)
		if err == nil {
			_, err = file.Seek(0, io.SeekStart)
		}
		if err != nil {
			platformhttp.RespondError(w, req, err)
			return
		}
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(privacyCopyLimit))
		header := w.Header()
		header.Set("Content-Type", "application/zip")
		header.Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
		header.Set("Cache-Control", "no-store")
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("Content-Length", strconv.FormatInt(size, 10))
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, file)
	})
}
