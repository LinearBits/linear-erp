package db

import (
	"context"
	"sync"
)

type commitHooksKey struct{}

// CommitHooks collects side effects that must not run before a transaction commits.
type CommitHooks struct {
	mu    sync.Mutex
	hooks []func()
}

// ContextWithCommitHooks creates a fresh hook set for one transaction attempt.
func ContextWithCommitHooks(ctx context.Context) (context.Context, *CommitHooks) {
	hooks := &CommitHooks{}
	return context.WithValue(ctx, commitHooksKey{}, hooks), hooks
}

// AfterCommit registers a side effect with the owner of the current transaction.
// It returns false when the transaction was not started by a manager with hooks.
func AfterCommit(ctx context.Context, hook func()) bool {
	hooks, ok := ctx.Value(commitHooksKey{}).(*CommitHooks)
	if !ok {
		return false
	}
	hooks.mu.Lock()
	hooks.hooks = append(hooks.hooks, hook)
	hooks.mu.Unlock()
	return true
}

// join takes over the hooks of a step of the same transaction that is kept.
func (h *CommitHooks) join(step *CommitHooks) {
	step.mu.Lock()
	hooks := step.hooks
	step.hooks = nil
	step.mu.Unlock()
	h.mu.Lock()
	h.hooks = append(h.hooks, hooks...)
	h.mu.Unlock()
}

// Run executes registered hooks after the owner confirms the commit.
func (h *CommitHooks) Run() {
	h.mu.Lock()
	hooks := h.hooks
	h.hooks = nil
	h.mu.Unlock()
	for _, hook := range hooks {
		hook()
	}
}
