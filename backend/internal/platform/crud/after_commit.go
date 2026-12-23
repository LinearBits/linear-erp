package crud

import (
	"context"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/extensions"
)

// afterCommit runs fn once the transaction of ctx has committed, or at once
// when no transaction owner in ctx runs commit hooks. Cache invalidations go
// here: fired inside the transaction, a read on another request between them
// and the commit reloads the old rows and caches them again for a full TTL.
// fn gets ctx without the finished transaction.
func afterCommit(ctx context.Context, fn func(context.Context)) {
	if db.AfterCommit(ctx, func() { fn(db.ContextWithTx(ctx, nil)) }) {
		return
	}
	fn(ctx)
}

// extendAfterCommit runs the hooks other modules declared for after this write.
func (s *CRUDService) extendAfterCommit(ctx context.Context, w extensions.Write) {
	if !s.extensions.Has(w.Entity, extensions.After) {
		return
	}
	afterCommit(ctx, func(ctx context.Context) { s.extensions.After(ctx, w) })
}

// publishRBACInvalidationAfterCommit drops every replica's role, policy and
// company-access caches once the role change is visible to their reloads.
func publishRBACInvalidationAfterCommit(ctx context.Context, roleID string) {
	afterCommit(ctx, func(ctx context.Context) { platformauth.PublishRBACPolicyInvalidation(ctx, roleID) })
}

// invalidateListsAfterCommit drops the list caches of the service's entity
// and of the entities it invalidates. A delete publishes no record event, so
// the event-driven invalidation never sees it.
func (s *CRUDService) invalidateListsAfterCommit(ctx context.Context) {
	if s.rdb == nil {
		return
	}
	afterCommit(ctx, func(ctx context.Context) {
		s.invalidateListCache(ctx, s.cfg.EntityName)
		for _, entity := range s.cfg.Invalidates {
			s.invalidateListCache(ctx, entity)
		}
	})
}
