package nodes

import "context"

// Limits shared by nodes that work through input of unbounded size. A node
// that hits one fails with an error naming the limit instead of running until
// the process is out of memory or stack.
const (
	// MaxExpressionLength bounds a formula or expression a node parses.
	MaxExpressionLength = 10_000
	// MaxNestingDepth bounds how deep a node recurses into nested objects and
	// arrays.
	MaxNestingDepth = 1_000
)

// cancelCheckInterval is how many steps of a loop pass between two looks at
// the context: often enough to stop within microseconds, rare enough to cost
// nothing.
const cancelCheckInterval = 1024

// Progress lets a long loop honour the node's time budget. The zero value is
// not usable; build one with NewProgress.
type Progress struct {
	ctx   context.Context
	steps int
}

// NewProgress tracks a loop running under ctx. A nil ctx never cancels.
func NewProgress(ctx context.Context) *Progress {
	if ctx == nil {
		ctx = context.Background()
	}
	return &Progress{ctx: ctx}
}

// Step counts one unit of work and, every so often, returns the context's
// error once the node has been cancelled or has run out of time.
func (p *Progress) Step() error {
	p.steps++
	if p.steps%cancelCheckInterval != 0 {
		return nil
	}
	return p.ctx.Err()
}
