package http

import (
	"context"
	"net/http"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// HandleJSONOptions configures HandleJSON / HandleJSONNoBody.
type HandleJSONOptions struct {
	Resource      string
	Action        string // plugincaps.Action* string
	StrictDecode  bool
	SuccessStatus int // default 200
	LogModule     string
	LogAction     string
	Auth          plugincaps.AuthorizationPort // required; nil fails closed
	MaxBodyBytes  int64                        // optional MaxBytesReader limit
}

// HandleJSON wraps RBAC → decode → call → ToHTTPError → respond for JSON body routes.
func HandleJSON[T any, R any](
	opts HandleJSONOptions,
	fn func(ctx context.Context, req T) (R, error),
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if opts.LogModule != "" {
			logging.SetRequestLogTarget(ctx, opts.LogModule, opts.LogAction)
		}

		if opts.Auth == nil {
			RespondError(w, r, apperr.Internal("authorization port is not configured", nil))
			return
		}
		if opts.Resource != "" {
			if err := opts.Auth.CheckPermission(ctx, opts.Resource, opts.Action); err != nil {
				RespondError(w, r, apperr.ToHTTPError(err))
				return
			}
			ctx = plugincaps.WithGate(ctx, plugincaps.Gate{Resource: opts.Resource, Action: opts.Action})
		}

		if opts.MaxBodyBytes > 0 {
			r.Body = http.MaxBytesReader(w, r.Body, opts.MaxBodyBytes)
		}

		var req T
		var err error
		if opts.StrictDecode {
			err = DecodeJSONStrict(r, &req)
		} else {
			err = DecodeJSON(r, &req)
		}
		if err != nil {
			RespondError(w, r, apperr.ToHTTPError(err))
			return
		}

		res, err := fn(ctx, req)
		if err != nil {
			RespondError(w, r, apperr.ToHTTPError(err))
			return
		}
		status := opts.SuccessStatus
		if status == 0 {
			status = http.StatusOK
		}
		if status == http.StatusNoContent {
			RespondNoContent(w)
		} else {
			RespondJSON(w, status, res)
		}
	}
}

// HandleJSONNoBody wraps RBAC → call → respond for routes without a JSON body
// (or where the handler reads path/query itself).
func HandleJSONNoBody(
	opts HandleJSONOptions,
	fn func(ctx context.Context, r *http.Request) (any, error),
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if opts.LogModule != "" {
			logging.SetRequestLogTarget(ctx, opts.LogModule, opts.LogAction)
		}

		if opts.Auth == nil {
			RespondError(w, r, apperr.Internal("authorization port is not configured", nil))
			return
		}
		if opts.Resource != "" {
			if err := opts.Auth.CheckPermission(ctx, opts.Resource, opts.Action); err != nil {
				RespondError(w, r, apperr.ToHTTPError(err))
				return
			}
			ctx = plugincaps.WithGate(ctx, plugincaps.Gate{Resource: opts.Resource, Action: opts.Action})
		}

		res, err := fn(ctx, r)
		if err != nil {
			RespondError(w, r, apperr.ToHTTPError(err))
			return
		}
		status := opts.SuccessStatus
		if status == 0 {
			status = http.StatusOK
		}
		if status == http.StatusNoContent {
			RespondNoContent(w)
		} else {
			RespondJSON(w, status, res)
		}
	}
}
