package core

import (
	"errors"
	"net/http"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// Resources a core endpoint can report as missing.
const (
	resourceWorkflow        = "workflow"
	resourceExecution       = "execution"
	resourceSchedule        = "workflow schedule"
	resourceEndpointTrigger = "endpoint trigger"
)

// fail answers a failed request through the module's error mapper. A bare
// repository not-found is reported as a 404 naming the resource the endpoint
// serves; typed errors keep their own status and message.
func (h *HTTP) fail(w http.ResponseWriter, r *http.Request, err error, resource string) {
	if h.deps.ErrNotFound != nil && errors.Is(err, h.deps.ErrNotFound) {
		err = apperr.NotFoundMsg(resource + " not found")
	}
	h.deps.RespondErr(w, r, err)
}
