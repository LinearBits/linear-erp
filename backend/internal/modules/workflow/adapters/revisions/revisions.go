package revisions

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

// RevisionService is the workflow revision API surface used by HTTP handlers.
type RevisionService interface {
	SubmitLogicForApproval(ctx context.Context, logicKey, changeSummary string) (*coderevision.Revision, error)
	ApproveLogicRevision(ctx context.Context, logicKey, revisionID string) (any, error)
	RejectLogicRevision(ctx context.Context, logicKey, revisionID, reason string) (*coderevision.Revision, error)
	WithdrawLogicRevision(ctx context.Context, logicKey, revisionID, reason string) (*coderevision.Revision, error)
	RollbackLogic(ctx context.Context, logicKey, revisionID string) (any, error)
	RequestLogicLiveRestore(ctx context.Context, logicKey, revisionID, changeSummary string) (*coderevision.Revision, error)
	ListPendingLogicRevisions(ctx context.Context) ([]coderevision.Revision, error)
	SubmitWorkflowForApproval(ctx context.Context, id, summary string) (*coderevision.Revision, error)
	ApproveWorkflowRevision(ctx context.Context, id, revisionID string) (any, error)
	RejectWorkflowRevision(ctx context.Context, id, revisionID, reason string) (*coderevision.Revision, error)
	WithdrawWorkflowRevision(ctx context.Context, id, revisionID, reason string) (*coderevision.Revision, error)
	// RollbackWorkflow restores a revision into the workflow's draft; version
	// is the updatedAt the restore is based on.
	RollbackWorkflow(ctx context.Context, id, revisionID string, version time.Time) (any, error)
	RequestWorkflowLiveRestore(ctx context.Context, id, revisionID, summary string) (*coderevision.Revision, error)
}

// FlagBundleService is the feature-flag revision API surface.
type FlagBundleService interface {
	ListFlagBundleRevisions(ctx context.Context) ([]coderevision.Revision, error)
	SubmitFlagBundle(ctx context.Context, flags map[string]bool, summary string) (*coderevision.Revision, error)
	SubmitCurrentFlagBundle(ctx context.Context, summary string) (*coderevision.Revision, error)
	ApproveFlagBundleRevision(ctx context.Context, revisionID string) (*coderevision.Revision, error)
	RejectFlagBundleRevision(ctx context.Context, revisionID, reason string) (*coderevision.Revision, error)
	RequestFlagBundleLiveRestore(ctx context.Context, revisionID, summary string) (*coderevision.Revision, error)
}

// HTTPDeps bundles callbacks from the workflow handler layer.
type HTTPDeps struct {
	Svc               RevisionService
	FlagBundles       FlagBundleService
	VerifyTenant      func(*http.Request) error
	CheckLogicView    func(context.Context) error
	CheckLogicEdit    func(context.Context) error
	CheckLogicPublish func(context.Context) error
	CheckLogicApprove func(context.Context) error
	// CheckFlagWrite allows a change to the tenant's feature flags (save,
	// approve, reject, restore). A flag write applies to every company of the
	// tenant, so it is a platform operator's action; nil refuses every write.
	CheckFlagWrite func(context.Context) error
	// CheckWorkflowEdit allows a write to a workflow's draft (restore-draft
	// overwrites the graph exactly as a save does).
	CheckWorkflowEdit func(context.Context) error
	RespondErr        func(http.ResponseWriter, *http.Request, error)
	DecodeJSON        func(*http.Request, any) error
	// ErrNotFound is the repository's bare not-found error; handlers answer it
	// with a 404 that names the resource.
	ErrNotFound error
}

// HTTP serves revision-related workflow HTTP endpoints.
type HTTP struct {
	deps HTTPDeps
}

func NewHTTP(deps HTTPDeps) *HTTP {
	return &HTTP{deps: deps}
}

func (h *HTTP) guardRevision(w http.ResponseWriter, r *http.Request, allow func(context.Context) error) bool {
	if !platformhttp.ContinueOrRespond(w, r, h.deps.VerifyTenant(r)) {
		return false
	}
	if allow == nil {
		return true
	}
	return platformhttp.ContinueOrRespond(w, r, allow(r.Context()))
}

// Resources a revision endpoint can report as missing.
const (
	resourceRule             = "logic rule"
	resourceLogicRevision    = "logic revision"
	resourceWorkflow         = "workflow"
	resourceWorkflowRevision = "workflow revision"
	resourceFlagRevision     = "feature-flag revision"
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

// revisionsOrEmpty keeps an empty revision list from being serialised as null.
func revisionsOrEmpty(revisions []coderevision.Revision) []coderevision.Revision {
	if revisions == nil {
		return []coderevision.Revision{}
	}
	return revisions
}
