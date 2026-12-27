package logic

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	"github.com/LinearBits/linear-erp/internal/platform/rulecache"
)

// LiveKeys lists the rules of one kind the company of ctx has published. It is
// asked before every write of the ERP, so the answer is kept between requests
// until something is published or turned off. on says whether the kind counts
// at all for the workspace. The set is shared by every reader: do not write it.
func (s *Service) LiveKeys(
	ctx context.Context,
	kind string,
	on func(context.Context) (bool, error),
	is func(logicKey string) bool,
) (map[string]struct{}, error) {
	return rulecache.Load(ctx, cachedLiveKind, kind, func() (map[string]struct{}, error) {
		return s.sourceCache.getOrLoadLive(ctx, kind, func() (map[string]struct{}, error) {
			refs, err := s.hooks.Revisions.ListPublishedRefs(ctx, coderevision.ResourceLogic)
			if err != nil {
				return nil, err
			}
			live := map[string]struct{}{}
			for logicKey := range refs {
				if is(logicKey) {
					live[logicKey] = struct{}{}
				}
			}
			if len(live) == 0 {
				return live, nil
			}
			if counts, err := on(ctx); err != nil || !counts {
				return nil, err
			}
			return live, nil
		})
	})
}

const cachedLiveKind = "logic.live"

// unpublishReason is recorded on a pending revision that turning a rule off
// closes.
const unpublishReason = "rule turned off"

// Unpublish takes the company's rule out of production and keeps its draft to
// edit and publish again. Production falls back to what the company inherits,
// and to nothing for a rule the company made itself. Turning a rule off needs
// what publishing one needs (coderevision.Store.Retire).
func (s *Service) Unpublish(ctx context.Context, logicKey string) (*PublishResult, error) {
	if s.hooks.CatalogEntryByKey(logicKey) == nil {
		return nil, s.hooks.ErrNotFound()
	}
	if err := s.hooks.Revisions.RunInTx(ctx, func(txCtx context.Context) error {
		if err := s.hooks.Revisions.LockResource(txCtx, coderevision.ResourceLogic, logicKey); err != nil {
			return err
		}
		_, err := s.hooks.Revisions.Retire(txCtx, coderevision.ResourceLogic, logicKey, coderevision.RetireOptions{
			ApprovalRequired: s.hooks.ApprovalGateEnabled(txCtx),
			Reason:           unpublishReason,
		})
		return err
	}); err != nil {
		return nil, err
	}
	rulecache.Forget(ctx)
	bundle, err := s.EditorBundle(ctx, logicKey)
	if err != nil {
		return nil, err
	}
	return &PublishResult{Bundle: bundle}, nil
}
