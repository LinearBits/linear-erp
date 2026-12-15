package logic

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
)

// A direct publish that failed because its request went away (a client that
// disconnected, a request timeout) used to leave its revision pending: the
// cleanup ran on the same cancelled context and failed, and every later
// publish of the rule was refused. The withdraw reason also stored the raw
// database error, shown to everyone who reads the rule's history.
func TestLifecycle_CancelledDirectPublishStillReleasesTheRule(t *testing.T) {
	fake := newRuleFake(t)
	fake.setTemplate(creditCheck)
	s := fake.service()
	s.hooks.Revisions = storeOnContext{fake}
	fake.addDraftTable(authorCtx(), creditCheck, "Credit", creditTable(t, "v1"))

	ctx, cancel := context.WithCancel(authorCtx())
	cancel()
	fake.publishOwnErr = errors.New(`mark decision table published: ERROR: deadlock detected (SQLSTATE 40P01)`)
	if _, err := s.Publish(ctx, creditCheck, "v1"); err == nil {
		t.Fatal("expected the publish to fail")
	}
	pending, err := s.ListPendingRevisions(authorCtx())
	if err != nil || len(pending) != 0 {
		t.Fatalf("a failed direct publish must not leave a pending revision behind, got %d (err=%v)", len(pending), err)
	}
	history, err := s.ListRevisions(authorCtx(), creditCheck)
	if err != nil || len(history) != 1 || history[0].Status != coderevision.StatusRejected {
		t.Fatalf("the withdrawn revision stays in the history: %+v (err=%v)", history, err)
	}
	if reason := history[0].RejectionReason; reason != "publish failed" || strings.Contains(reason, "SQLSTATE") {
		t.Fatalf("the reason must not carry the database error, got %q", reason)
	}
	if _, err := s.Publish(authorCtx(), creditCheck, "v1"); err != nil {
		t.Fatalf("the rule must be publishable again: %v", err)
	}
}

// storeOnContext withdraws as the revision store does: a statement cannot run
// on a cancelled context.
type storeOnContext struct{ *ruleFake }

func (f storeOnContext) Withdraw(ctx context.Context, revisionID, reason string) (*coderevision.Revision, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return f.ruleFake.Withdraw(ctx, revisionID, reason)
}
