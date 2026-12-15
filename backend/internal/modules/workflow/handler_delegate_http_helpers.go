package workflow

import (
	"encoding/json"
	"io"
	"net/http"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func (h *Handler) authView(r *http.Request) error {
	logging.SetRequestLogTarget(r.Context(), "workflow", "api")
	if err := verifyTenant(r); err != nil {
		return err
	}
	return authorizationPort().CheckPermission(r.Context(), resource, plugincaps.ActionView)
}

func (h *Handler) authEdit(r *http.Request) error {
	if err := h.authView(r); err != nil {
		return err
	}
	return authorizationPort().CheckPermission(r.Context(), resource, plugincaps.ActionEdit)
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, dst); err != nil {
		return apperr.BadRequest("malformed json body: " + err.Error())
	}
	return nil
}
