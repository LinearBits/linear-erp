package revisions

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

type flagBundleRequest struct {
	Flags         map[string]bool `json:"flags"`
	ChangeSummary string          `json:"changeSummary"`
	Reason        string          `json:"reason"`
}

// flagSurface is the route family a feature-flag request came in on. Both
// families run the same service; they differ in how they answer when no flag
// service is configured and in the scope label of the revision list.
type flagSurface struct {
	// scope labels the revision list; blank adds no label.
	scope string
	// unavailable answers a write when no flag service is configured.
	unavailable func(h *HTTP, w http.ResponseWriter, r *http.Request, action string)
}

var tenantFlags = flagSurface{
	unavailable: func(h *HTTP, w http.ResponseWriter, r *http.Request, _ string) {
		h.deps.RespondErr(w, r, apperr.NotFoundMsg("feature-flag revisions are not available"))
	},
}

func (h *HTTP) listFlagRevisions(w http.ResponseWriter, r *http.Request, surface flagSurface) {
	if !h.guardRevision(w, r, h.deps.CheckLogicView) {
		return
	}
	var revisions []coderevision.Revision
	if h.deps.FlagBundles != nil {
		var err error
		if revisions, err = h.deps.FlagBundles.ListFlagBundleRevisions(r.Context()); err != nil {
			h.deps.RespondErr(w, r, err)
			return
		}
	}
	body := map[string]any{"revisions": revisionsOrEmpty(revisions)}
	if surface.scope != "" {
		body["scope"] = surface.scope
	}
	platformhttp.RespondJSON(w, http.StatusOK, body)
}

// errFlagWriteNotAllowed answers a flag write when no flag-write check is wired.
var errFlagWriteNotAllowed = apperr.Forbidden("only a platform operator can change feature flags")

// flagWriteAllowed is the check every feature-flag write passes: the tenant
// route and the platform route alike, since both write every company of the
// tenant. It fails closed when no check is wired.
func (h *HTTP) flagWriteAllowed(ctx context.Context) error {
	if h.deps.CheckFlagWrite == nil {
		return errFlagWriteNotAllowed
	}
	return h.deps.CheckFlagWrite(ctx)
}

// flagAction runs one feature-flag revision write. The body is optional.
func (h *HTTP) flagAction(
	w http.ResponseWriter, r *http.Request, surface flagSurface, action string,
	allow func(context.Context) error, status int,
	run func(ctx context.Context, req flagBundleRequest) (*coderevision.Revision, error),
) {
	if !h.guardRevision(w, r, func(ctx context.Context) error {
		if err := h.flagWriteAllowed(ctx); err != nil || allow == nil {
			return err
		}
		return allow(ctx)
	}) {
		return
	}
	if h.deps.FlagBundles == nil {
		surface.unavailable(h, w, r, action)
		return
	}
	var req flagBundleRequest
	if err := platformhttp.DecodeOptionalJSON(r, &req); err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	rev, err := run(r.Context(), req)
	if err != nil {
		h.fail(w, r, err, resourceFlagRevision)
		return
	}
	platformhttp.RespondJSON(w, status, rev)
}

func (h *HTTP) submitFlagBundle(w http.ResponseWriter, r *http.Request, surface flagSurface) {
	h.flagAction(w, r, surface, "submit", h.deps.CheckLogicPublish, http.StatusCreated,
		func(ctx context.Context, req flagBundleRequest) (*coderevision.Revision, error) {
			if len(req.Flags) > 0 {
				return h.deps.FlagBundles.SubmitFlagBundle(ctx, req.Flags, req.ChangeSummary)
			}
			return h.deps.FlagBundles.SubmitCurrentFlagBundle(ctx, req.ChangeSummary)
		})
}

func (h *HTTP) approveFlagRevision(w http.ResponseWriter, r *http.Request, surface flagSurface) {
	h.flagAction(w, r, surface, "approve", h.deps.CheckLogicApprove, http.StatusOK,
		func(ctx context.Context, _ flagBundleRequest) (*coderevision.Revision, error) {
			return h.deps.FlagBundles.ApproveFlagBundleRevision(ctx, chi.URLParam(r, "revisionId"))
		})
}

func (h *HTTP) rejectFlagRevision(w http.ResponseWriter, r *http.Request, surface flagSurface) {
	h.flagAction(w, r, surface, "reject", h.deps.CheckLogicApprove, http.StatusOK,
		func(ctx context.Context, req flagBundleRequest) (*coderevision.Revision, error) {
			return h.deps.FlagBundles.RejectFlagBundleRevision(ctx, chi.URLParam(r, "revisionId"), req.Reason)
		})
}

func (h *HTTP) requestFlagLiveRestore(w http.ResponseWriter, r *http.Request, surface flagSurface) {
	h.flagAction(w, r, surface, "request-live-restore", h.deps.CheckLogicPublish, http.StatusCreated,
		func(ctx context.Context, req flagBundleRequest) (*coderevision.Revision, error) {
			return h.deps.FlagBundles.RequestFlagBundleLiveRestore(ctx, chi.URLParam(r, "revisionId"), req.ChangeSummary)
		})
}

// ListFeatureFlagRevisions handles GET /{tenantId}/feature-flags/revisions.
func (h *HTTP) ListFeatureFlagRevisions(w http.ResponseWriter, r *http.Request) {
	h.listFlagRevisions(w, r, tenantFlags)
}

// SubmitFeatureFlagBundle handles POST /{tenantId}/feature-flags/submit.
func (h *HTTP) SubmitFeatureFlagBundle(w http.ResponseWriter, r *http.Request) {
	h.submitFlagBundle(w, r, tenantFlags)
}

// ApproveFeatureFlagRevision handles POST /{tenantId}/feature-flags/revisions/{revisionId}/approve.
func (h *HTTP) ApproveFeatureFlagRevision(w http.ResponseWriter, r *http.Request) {
	h.approveFlagRevision(w, r, tenantFlags)
}

// RejectFeatureFlagRevision handles POST /{tenantId}/feature-flags/revisions/{revisionId}/reject.
func (h *HTTP) RejectFeatureFlagRevision(w http.ResponseWriter, r *http.Request) {
	h.rejectFlagRevision(w, r, tenantFlags)
}

// RequestFeatureFlagLiveRestore handles POST /{tenantId}/feature-flags/revisions/{revisionId}/request-live-restore.
func (h *HTTP) RequestFeatureFlagLiveRestore(w http.ResponseWriter, r *http.Request) {
	h.requestFlagLiveRestore(w, r, tenantFlags)
}
