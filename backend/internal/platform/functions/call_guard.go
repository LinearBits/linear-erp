package functions

import (
	"context"
	"encoding/json"
	"strings"
)

// BranchRule is how a function treats a caller whose roles are limited to some
// branches. Whatever the rule, a branch the call names must be one of theirs.
type BranchRule int

const (
	// BranchRuleNone: the function narrows its own answer, or works on a
	// record or branch the call names.
	BranchRuleNone BranchRule = iota
	// BranchRuleChoice: the function covers the whole company when the call
	// names no warehouse_id, so such a caller has to name one.
	BranchRuleChoice
	// BranchRuleWholeCompany: the function always covers the whole company.
	BranchRuleWholeCompany
)

// Call is a function call as a CallGuard sees it.
type Call struct {
	Name       string
	Permission Permission
	Branches   BranchRule
	// Record names the record a lifecycle function moves; nil for the others.
	Record  *LifecycleFunction
	Payload json.RawMessage
}

// CallGuard checks a call against the caller's record rules before the
// function runs. It returns the payload to run it with.
type CallGuard func(ctx context.Context, call Call) (json.RawMessage, error)

// Describe is the named function as a Call has it, without a payload.
func (r *Registry) Describe(name string) (Call, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.handlers[name]
	return r.callLocked(name), ok
}

func (r *Registry) callLocked(name string) Call {
	call := Call{Name: name, Permission: r.permissions[name], Branches: r.branches[name]}
	if lifecycle, moves := r.lifecycles[name]; moves {
		call.Record = &lifecycle
	}
	return call
}

// SetCallGuard installs the guard every Dispatch passes through.
func (r *Registry) SetCallGuard(guard CallGuard) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.guard = guard
}

// WithBranchChoice declares that the function covers the whole company when the
// call names no warehouse_id (BranchRuleChoice).
func WithBranchChoice() RegistryOption {
	return func(c *registrationConfig) { c.branches = BranchRuleChoice }
}

// WithWholeCompany declares that the function reads or changes the whole
// company at once (BranchRuleWholeCompany).
func WithWholeCompany() RegistryOption {
	return func(c *registrationConfig) { c.branches = BranchRuleWholeCompany }
}

// registerNamed is the register_id a payload names, or "".
func registerNamed(payload json.RawMessage) string {
	var named struct {
		RegisterID string `json:"register_id"`
	}
	if json.Unmarshal(payload, &named) != nil {
		return ""
	}
	return strings.TrimSpace(named.RegisterID)
}
