package plugincaps

import "context"

// SaleFigures is the entity name sales totals are scoped under
// (ApplyDataScopeToFilters, DataScopeType). The sales list is company-wide for
// a cashier, who looks up and takes back other cashiers' sales at the till;
// the figures are not: a role limited to its own records gets the totals of
// the sales it rang up.
const SaleFigures = "SaleFigures"

// DataScopeTypeResolver is an optional extension of AuthorizationPort: how
// much of the company the caller's records of resource cover ("all",
// "company", "locations", "own", "customer"), whether or not an entity's list
// enforces it.
type DataScopeTypeResolver interface {
	DataScopeType(ctx context.Context, resource string) string
}

// DataScopeType is the caller's data scope type for resource through port, or
// "" when the port does not resolve it.
func DataScopeType(ctx context.Context, port AuthorizationPort, resource string) string {
	if resolver, ok := port.(DataScopeTypeResolver); ok && resolver != nil {
		return resolver.DataScopeType(ctx, resource)
	}
	return ""
}

// SeesPartOfCompany reports whether the caller sees only part of the company's
// records of resource: their own, or those of chosen branches. A figure that
// is company-wide by nature (a statement, a roster) is refused to them. An
// empty resource asks about the permission the running function was opened
// with.
func SeesPartOfCompany(ctx context.Context, port AuthorizationPort, resource string) bool {
	switch DataScopeType(ctx, port, resource) {
	case "", "all", "company", "customer":
		return false
	}
	return true
}

type recordActionKey struct{}

// WithRecordAction says what a record is about to be judged for
// (AuthorizationPort.PassesDataScope): reading it, the default, or changing
// it. A person with several roles may see more records than they may change.
func WithRecordAction(ctx context.Context, action string) context.Context {
	return context.WithValue(ctx, recordActionKey{}, action)
}

// RecordAction is the action WithRecordAction named, or "".
func RecordAction(ctx context.Context) string {
	action, _ := ctx.Value(recordActionKey{}).(string)
	return action
}

type gateKey struct{}

// Gate is the permission that let the caller into the function being run.
type Gate struct{ Resource, Action string }

// WithGate records the permission a function was opened with, so the records
// it reads are scoped by the roles that hold that permission and not by
// another role of the same person. The function registry sets it.
func WithGate(ctx context.Context, gate Gate) context.Context {
	return context.WithValue(ctx, gateKey{}, gate)
}

// GateFrom is the permission the running function was opened with, or the zero
// Gate.
func GateFrom(ctx context.Context) Gate {
	gate, _ := ctx.Value(gateKey{}).(Gate)
	return gate
}
