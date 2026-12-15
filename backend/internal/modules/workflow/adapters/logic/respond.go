package logic

import (
	"errors"
	"net/http"
	"reflect"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// Resources a logic endpoint can report as missing.
const (
	resourceRule          = "logic rule"
	resourceExecution     = "logic execution"
	resourceDecisionTable = "decision table"
	resourceTemplate      = "logic template"
	resourceRevision      = "logic revision"
	resourceProcessRun    = "process run"
)

// fail answers a failed request through the module's error mapper. A bare
// repository not-found is reported as a 404 naming the resource the endpoint
// serves; typed errors keep their own status and message.
func (h *LogicHTTP) fail(w http.ResponseWriter, r *http.Request, err error, resource string) {
	if h.deps.ErrNotFound != nil && errors.Is(err, h.deps.ErrNotFound) {
		err = apperr.NotFoundMsg(resource + " not found")
	}
	h.deps.RespondErr(w, r, err)
}

// listOrEmpty returns items, or an empty list when items is nil or a nil
// slice of any type, so a collection is never serialised as null.
func listOrEmpty(items any) any {
	if items == nil {
		return []any{}
	}
	if v := reflect.ValueOf(items); v.Kind() == reflect.Slice && v.IsNil() {
		return []any{}
	}
	return items
}
