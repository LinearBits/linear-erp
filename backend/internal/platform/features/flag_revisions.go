package features

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// FlagBundleService saves a tenant's feature flags (Service) and keeps each
// saved bundle as a config revision for history and restore.
type FlagBundleService struct {
	flags *Service
	revs  flagRevisionStore
}

// flagRevisionStore is the part of coderevision.Store flag bundles use.
type flagRevisionStore interface {
	SubmitForApproval(ctx context.Context, resourceType, resourceID string, content any, summary string) (*coderevision.Revision, error)
	PublishOwn(ctx context.Context, revisionID string) (*coderevision.Revision, error)
	Withdraw(ctx context.Context, revisionID, reason string) (*coderevision.Revision, error)
	Approve(ctx context.Context, revisionID string) (*coderevision.Revision, error)
	Reject(ctx context.Context, revisionID, reason string) (*coderevision.Revision, error)
	Get(ctx context.Context, id string) (*coderevision.Revision, error)
	List(ctx context.Context, resourceType, resourceID string, limit int) ([]coderevision.Revision, error)
}

func NewFlagBundleServiceWithFlags(flags *Service, pool db.Pool, txMgr db.TxManager) *FlagBundleService {
	return &FlagBundleService{flags: flags, revs: coderevision.NewStore(pool, txMgr)}
}

func flagBundleResourceID(ctx context.Context) string {
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" {
		return "platform"
	}
	return scope.TenantID
}

func (f *FlagBundleService) flagsMap(ctx context.Context) (map[string]bool, error) {
	if f.flags == nil {
		return mergeCompanyFlags(nil, DefaultCompanyFlags), nil
	}
	flags, err := f.flags.ListFlags(ctx)
	if err != nil {
		logging.LogInfraFailure(ctx, "features.flag_revisions.flags_map_failed", "features.FlagBundleService.flagsMap", "list_flags", err)
		return nil, err
	}
	return flags, nil
}

// SubmitFlagBundle saves the flags and applies them at once. The bundle is
// recorded as a published revision of the caller (history and restore), not
// held for a second approver: one operator runs the platform, and a flag that
// waits for an approval nobody can give never takes effect.
func (f *FlagBundleService) SubmitFlagBundle(ctx context.Context, flags map[string]bool, summary string) (*coderevision.Revision, error) {
	if f.flags == nil {
		return nil, apperr.ServiceUnavailable("feature flags are not configured")
	}
	if _, err := requireTenant(ctx); err != nil {
		return nil, err
	}
	if err := ValidateCompanyFlags(flags); err != nil {
		return nil, err
	}
	if summary == "" {
		summary = "Update feature flags"
	}
	rev, err := f.revs.SubmitForApproval(ctx, coderevision.ResourceFeatureFlagBundle, flagBundleResourceID(ctx), flags, summary)
	if err != nil {
		return nil, err
	}
	if err := f.flags.SetFlags(ctx, flags); err != nil {
		// Leave no pending bundle behind the failed save: it would block the next one.
		if _, wErr := f.revs.Withdraw(ctx, rev.ID, "not applied: "+err.Error()); wErr != nil {
			logging.LogInfraFailure(ctx, "features.flag_revisions.withdraw_failed", "features.FlagBundleService.SubmitFlagBundle", "withdraw", wErr)
		}
		return nil, err
	}
	return f.revs.PublishOwn(ctx, rev.ID)
}

// requireFlagBundleRevision refuses a revision id that is not a revision of the
// caller's flag bundle. The store approves, rejects and restores a revision of
// any resource by its id; without this check a workflow or logic revision sent
// here was marked published without ever being applied.
func (f *FlagBundleService) requireFlagBundleRevision(ctx context.Context, revisionID string) error {
	_, err := f.flagBundleRevision(ctx, revisionID)
	return err
}

func (f *FlagBundleService) flagBundleRevision(ctx context.Context, revisionID string) (*coderevision.Revision, error) {
	rev, err := f.revs.Get(ctx, revisionID)
	if err != nil {
		return nil, err
	}
	if rev.ResourceType != coderevision.ResourceFeatureFlagBundle || rev.ResourceID != flagBundleResourceID(ctx) {
		return nil, apperr.NotFoundMsg("feature-flag revision not found")
	}
	return rev, nil
}

// ApproveFlagBundleRevision approves a pending flag bundle (a live-restore
// request) and applies its flags.
func (f *FlagBundleService) ApproveFlagBundleRevision(ctx context.Context, revisionID string) (*coderevision.Revision, error) {
	if err := f.requireFlagBundleRevision(ctx, revisionID); err != nil {
		return nil, err
	}
	rev, err := f.revs.Approve(ctx, revisionID)
	if err != nil {
		logging.LogInfraFailure(ctx, "features.flag_revisions.approve_failed", "features.FlagBundleService.ApproveFlagBundleRevision", "approve", err)
		return nil, err
	}
	if f.flags == nil {
		return rev, nil
	}
	var bundle map[string]bool
	if err := json.Unmarshal(rev.Content, &bundle); err != nil {
		err = fmt.Errorf("unmarshal flag bundle: %w", err)
		logging.LogInfraFailure(ctx, "features.flag_revisions.unmarshal_failed", "features.FlagBundleService.ApproveFlagBundleRevision", "unmarshal", err)
		return nil, err
	}
	if err := f.flags.SetFlags(ctx, bundle); err != nil {
		logging.LogInfraFailure(ctx, "features.flag_revisions.apply_failed", "features.FlagBundleService.ApproveFlagBundleRevision", "set_flags", err)
		return nil, err
	}
	return rev, nil
}

func (f *FlagBundleService) RejectFlagBundleRevision(ctx context.Context, revisionID, reason string) (*coderevision.Revision, error) {
	if err := f.requireFlagBundleRevision(ctx, revisionID); err != nil {
		return nil, err
	}
	return f.revs.Reject(ctx, revisionID, reason)
}

func (f *FlagBundleService) ListFlagBundleRevisions(ctx context.Context) ([]coderevision.Revision, error) {
	return f.revs.List(ctx, coderevision.ResourceFeatureFlagBundle, flagBundleResourceID(ctx), 50)
}

// RequestFlagBundleLiveRestore puts the flags of an earlier bundle back, at
// once, the way a save does (SubmitFlagBundle). A restore that waited for a
// second approver could not be approved by the operator who asked for it, and
// while it waited every save of the flags was refused. Flags the app no longer
// knows are left out of the restored set.
func (f *FlagBundleService) RequestFlagBundleLiveRestore(ctx context.Context, revisionID, summary string) (*coderevision.Revision, error) {
	source, err := f.flagBundleRevision(ctx, revisionID)
	if err != nil {
		return nil, err
	}
	var bundle map[string]bool
	if err := json.Unmarshal(source.Content, &bundle); err != nil {
		err = fmt.Errorf("unmarshal flag bundle: %w", err)
		logging.LogInfraFailure(ctx, "features.flag_revisions.unmarshal_failed", "features.FlagBundleService.RequestFlagBundleLiveRestore", "unmarshal", err)
		return nil, err
	}
	known := make(map[string]bool, len(bundle))
	for name, enabled := range bundle {
		if _, ok := DefaultCompanyFlags[name]; ok {
			known[name] = enabled
		}
	}
	if summary == "" {
		summary = fmt.Sprintf("Restore feature flags to revision #%d", source.RevisionNumber)
	}
	return f.SubmitFlagBundle(ctx, known, summary)
}

// SubmitCurrentFlagBundle records the current live flags as a revision.
func (f *FlagBundleService) SubmitCurrentFlagBundle(ctx context.Context, summary string) (*coderevision.Revision, error) {
	flags, err := f.flagsMap(ctx)
	if err != nil {
		return nil, err
	}
	return f.SubmitFlagBundle(ctx, flags, summary)
}
