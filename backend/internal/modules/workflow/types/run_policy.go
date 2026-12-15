package types

import "time"

// RunPolicy is the single definition of the engine's time limits. The executor
// enforces it, save validation checks graphs against it, and the delay node
// reads its cap from it, so the three can never disagree.
type RunPolicy struct {
	// RunTimeout is the wall-clock budget of one run.
	RunTimeout time.Duration
	// NodeTimeout is the budget of one node unless the node sets its own.
	NodeTimeout time.Duration
	// MinNodeTimeout and MaxNodeTimeout bound a node's own timeout setting.
	MinNodeTimeout time.Duration
	MaxNodeTimeout time.Duration
	// MaxInlineDelay is the longest pause a run holds while it executes: such
	// a delay keeps its run (and a worker) busy for its whole duration, so it
	// stays well inside RunTimeout. A longer delay parks the run, which is
	// resumed when the time is up (StatusWaiting).
	MaxInlineDelay time.Duration
	// MaxDelay is the longest pause a delay node may ask for.
	MaxDelay time.Duration
	// DelayMargin is added to a delay node's own duration to form its budget.
	DelayMargin time.Duration
}

// DefaultRunPolicy returns the limits every run uses.
func DefaultRunPolicy() RunPolicy {
	return RunPolicy{
		RunTimeout:     10 * time.Minute,
		NodeTimeout:    2 * time.Minute,
		MinNodeTimeout: 100 * time.Millisecond,
		MaxNodeTimeout: 10 * time.Minute,
		MaxInlineDelay: 5 * time.Minute,
		MaxDelay:       365 * 24 * time.Hour,
		DelayMargin:    10 * time.Second,
	}
}

// AllowsNodeTimeout reports whether d is an acceptable per-node timeout.
func (p RunPolicy) AllowsNodeTimeout(d time.Duration) bool {
	return d >= p.MinNodeTimeout && d <= p.MaxNodeTimeout
}

// HoldsDelay reports whether a pause of d is held by the running run rather
// than by parking it.
func (p RunPolicy) HoldsDelay(d time.Duration) bool {
	return d <= p.MaxInlineDelay
}

// NodeBudget returns how long one node may run. override is the node's own
// timeout setting (zero or out of bounds: the default applies). planned is the
// time the node itself intends to take, known only for nodes that wait on
// purpose; such a node always gets its planned time plus the margin.
func (p RunPolicy) NodeBudget(override, planned time.Duration) time.Duration {
	budget := p.NodeTimeout
	if p.AllowsNodeTimeout(override) {
		budget = override
	}
	if planned > 0 && planned+p.DelayMargin > budget {
		budget = planned + p.DelayMargin
	}
	return budget
}

// DelayLimitError reports a pause longer than RunPolicy.MaxDelay. Input names
// the node input that carries the delay.
type DelayLimitError struct {
	Input     string
	Requested time.Duration
	Max       time.Duration
}

func (e *DelayLimitError) Error() string {
	return "a delay of " + e.Requested.String() + " is longer than the maximum of " + e.Max.String()
}

// CheckDelay returns a *DelayLimitError when a node asks to pause for longer
// than the policy allows.
func (p RunPolicy) CheckDelay(input string, requested time.Duration) error {
	if requested > p.MaxDelay {
		return &DelayLimitError{Input: input, Requested: requested, Max: p.MaxDelay}
	}
	return nil
}
