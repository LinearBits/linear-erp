package nodes

import "context"

type actingUserKey struct{}

// WithActingUser marks ctx as an automated run (schedule, ERP event, webhook,
// bot) acting on behalf of the workflow owner, whose permissions govern what
// the run may do.
func WithActingUser(ctx context.Context, userID string) context.Context {
	if userID == "" {
		return ctx
	}
	return context.WithValue(ctx, actingUserKey{}, userID)
}

// ActingUser returns the owner an automated run acts for ("" when none).
func ActingUser(ctx context.Context) string {
	id, _ := ctx.Value(actingUserKey{}).(string)
	return id
}

type workflowNameKey struct{}

// WithWorkflowName records the name of the workflow a run belongs to, so a
// refusal deep in a node ("the owner of workflow X can no longer act here")
// can name it for the person who reads the failed run.
func WithWorkflowName(ctx context.Context, name string) context.Context {
	if name == "" {
		return ctx
	}
	return context.WithValue(ctx, workflowNameKey{}, name)
}

// WorkflowName returns the name of the workflow the run belongs to ("" when
// the run was not started through the run service).
func WorkflowName(ctx context.Context) string {
	name, _ := ctx.Value(workflowNameKey{}).(string)
	return name
}
