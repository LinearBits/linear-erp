package functions

import (
	"context"
	"encoding/json"
	"fmt"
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
	Record *LifecycleFunction
	// About names the record a function that is no lifecycle function said its
	// calls are about (WithRecord, WithoutRecord).
	About   RecordKey
	Payload json.RawMessage
}

// RecordKey is a stored record a payload names: its type, and the field that
// carries its id. None says that it names no record a rule can read.
type RecordKey struct {
	Entity, IDKey string
	None          bool
}

// WithRecord declares the stored record a call is about, so that a company's
// own rule on the action can decide by it. A function that takes the id of a
// record of its permission's own kind, as "id" or under the name of the kind
// (purchase_order_id), needs no declaration, and neither does one described by
// WithLifecycle.
func WithRecord(entity, idKey string) RegistryOption {
	return func(c *registrationConfig) { c.record = RecordKey{Entity: entity, IDKey: idKey} }
}

// WithoutRecord says that the id a call carries names no record a rule can
// read: it is the id of what the call is about to make, or of something the
// company never sees as a record. A rule on the action then decides by the
// request and the person alone.
func WithoutRecord() RegistryOption {
	return func(c *registrationConfig) { c.record = RecordKey{None: true} }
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
	call := Call{Name: name, Permission: r.permissions[name], Branches: r.branches[name], About: r.records[name]}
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

// Ask puts to the company's rule on an action what a job is about to do without
// calling it, such as an email it sends by itself. payload carries the fields a
// call would.
func (r *Registry) Ask(ctx context.Context, name string, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("ask the rule on %s: %w", name, err)
	}
	r.mu.RLock()
	guard, call := r.guard, r.callLocked(name)
	r.mu.RUnlock()
	if guard == nil {
		return nil
	}
	call.Payload = raw
	_, err = guard(ctx, call)
	return err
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
