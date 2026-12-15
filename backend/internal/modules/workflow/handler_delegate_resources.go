package workflow

import (
	"context"

	wfresources "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/resources"
)

func (h *Handler) resourceHTTP() *wfresources.HTTP {
	h.resourceHTTPOnce.Do(func() {
		svc := h.svc()
		h.resourceHTTPCached = wfresources.NewHTTP(wfresources.HTTPDeps{
			AuthView:    h.authView,
			AuthEdit:    h.authEdit,
			DecodeJSON:  decodeJSON,
			RespondErr:  respondAPIError,
			ErrNotFound: errNotFound,

			ListSecrets: wireSlice[Secret, wfresources.Secret](svc.ListSecrets),
			CreateSecret: func(ctx context.Context, name, value string) (*wfresources.Secret, error) {
				return convertPtr[Secret, wfresources.Secret](svc.CreateSecret(ctx, name, value))
			},
			GetSecret: func(ctx context.Context, id string) (*wfresources.Secret, error) {
				return convertPtr[Secret, wfresources.Secret](svc.GetSecret(ctx, id))
			},
			UpdateSecret: func(ctx context.Context, id, name, value string) (*wfresources.Secret, error) {
				return convertPtr[Secret, wfresources.Secret](svc.UpdateSecret(ctx, id, name, value))
			},
			DeleteSecret: svc.DeleteSecret,
		})
	})
	return h.resourceHTTPCached
}
