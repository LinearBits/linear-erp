package workflow

import (
	"context"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
)

// ListLogicRevisions returns the revisions of a logic key, newest first.
func (s *Service) ListLogicRevisions(ctx context.Context, logicKey string) ([]coderevision.Revision, error) {
	revisions, err := s.logic.ListRevisions(ctx, logicKey)
	return s.nameRevisions(ctx, revisions), err
}

// RollbackLogic makes the company draft equal to a revision snapshot (graph
// and tables). Re-publish to make the restored draft live in production.
func (s *Service) RollbackLogic(ctx context.Context, logicKey, revisionID string) (*workflowbundle.Bundle, error) {
	// A restore rewrites the rule's draft graph and tables: it takes the
	// rule's lock, like a graph save or a table edit, so the two cannot
	// interleave and leave the graph of one with the tables of the other.
	var bundle *workflowbundle.Bundle
	err := s.revs.RunInTx(ctx, func(txCtx context.Context) error {
		if err := s.revs.LockResource(txCtx, coderevision.ResourceLogic, logicKey); err != nil {
			return err
		}
		var err error
		bundle, err = s.logic.RestoreDraft(txCtx, logicKey, revisionID)
		return err
	})
	return bundle, err
}
