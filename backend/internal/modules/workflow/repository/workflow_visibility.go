package repository

import (
	"context"
	"strconv"
	"sync/atomic"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var seesAllWorkflows atomic.Pointer[func(context.Context) bool]

// SetVisibilityBypass registers the check for callers who may see every
// workflow in their company regardless of "private" visibility (admins).
func SetVisibilityBypass(f func(context.Context) bool) {
	if f == nil {
		seesAllWorkflows.Store(nil)
		return
	}
	seesAllWorkflows.Store(&f)
}

type automationReadCtxKey struct{}

// WithAutomationRead marks ctx as a read made on behalf of a trigger rather
// than of the signed-in user: resolving and starting the workflows bound to an
// event must find them whoever caused the event, so "private" visibility (who
// may open a workflow in the studio) does not apply.
func WithAutomationRead(ctx context.Context) context.Context {
	return context.WithValue(ctx, automationReadCtxKey{}, true)
}

func isAutomationRead(ctx context.Context) bool {
	marked, _ := ctx.Value(automationReadCtxKey{}).(bool)
	return marked
}

// privateVisibilityClause returns the SQL (appended to a WHERE on the
// workflows table) that hides "private" workflows from signed-in users who are
// neither the owner, a collaborator, nor an admin, plus its argument, which is
// bound as $argN. System contexts (no user) and automation reads see everything.
func privateVisibilityClause(ctx context.Context, argN int) (string, []any) {
	userID := tenant.FromContext(ctx).UserID
	if userID == "" || isAutomationRead(ctx) {
		return "", nil
	}
	if f := seesAllWorkflows.Load(); f != nil && (*f)(ctx) {
		return "", nil
	}
	return pgkit.FormatSQL(`
		AND (workflows.created_by = $%[1]s
		  OR NOT EXISTS (SELECT 1 FROM workflow_shares ws
		      WHERE ws.workflow_id = workflows.id AND ws.tenant_id = workflows.tenant_id
		        AND ws.company_id = workflows.company_id AND ws.visibility = 'private')
		  OR EXISTS (SELECT 1 FROM workflow_collaborators wc
		      WHERE wc.workflow_id = workflows.id AND wc.tenant_id = workflows.tenant_id
		        AND wc.company_id = workflows.company_id AND wc.user_id::text = $%[1]s))`, pgkit.LiteralSQL(strconv.Itoa(argN))).SQL(), []any{userID}
}
