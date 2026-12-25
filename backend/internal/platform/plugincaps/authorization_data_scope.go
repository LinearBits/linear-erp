package plugincaps

import (
	"context"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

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
	return PartOfCompany(DataScopeType(ctx, port, resource))
}

// PartOfCompany reports whether a record scope type covers less than the company.
func PartOfCompany(scopeType string) bool {
	switch scopeType {
	case "", "all", "company", "customer":
		return false
	}
	return true
}

// SeesProductCost reports whether the caller's roles show them what a product
// costs. A report worked out per product from its cost is refused, or left
// without the cost, for a caller they hide it from.
func SeesProductCost(ctx context.Context, port AuthorizationPort) bool {
	const field = "cost_price"
	_, shown := port.StripReadRestrictedFields(ctx, "Product", map[string]any{field: 0})[field]
	return shown
}

// ShownCustomerEmail is a customer's address as a page may name it: in words
// for a caller whose roles hide it, who still learns that a mail went.
func ShownCustomerEmail(ctx context.Context, port AuthorizationPort, address string) string {
	return shownEmail(ctx, port, "Customer", address, "the customer")
}

// ShownCustomerPhone is ShownCustomerEmail for a customer's phone number.
func ShownCustomerPhone(ctx context.Context, port AuthorizationPort, phone string) string {
	const field = "phone"
	if port == nil || phone == "" {
		return phone
	}
	if _, shown := port.StripReadRestrictedFields(ctx, "Customer", map[string]any{field: phone})[field]; shown {
		return phone
	}
	return "the customer"
}

// ShownVendorEmail is ShownCustomerEmail for a supplier's address.
func ShownVendorEmail(ctx context.Context, port AuthorizationPort, address string) string {
	return shownEmail(ctx, port, "Vendor", address, "the supplier")
}

func shownEmail(ctx context.Context, port AuthorizationPort, entity, address, inWords string) string {
	const field = "email"
	if port == nil || address == "" {
		return address
	}
	if _, shown := port.StripReadRestrictedFields(ctx, entity, map[string]any{field: address})[field]; shown {
		return address
	}
	return inWords
}

// ErrProductCostHidden refuses a report of product costs to such a caller.
var ErrProductCostHidden = apperr.Forbidden("Your role does not show what products cost, so this report is not available to you.")

// RoleRecordScope is an optional extension of AuthorizationPort: the record
// rules an administrator set on the caller's roles, for the reads that do not
// apply the full record scope.
type RoleRecordScope interface {
	// BranchLimit are the branches (warehouses) the caller is held to for
	// action on resource; limited is false when they reach the whole company.
	BranchLimit(ctx context.Context, resource, action string) (warehouseIDs []string, limited bool)
	// RoleRecordFilters narrows filters to what those rules leave of entity.
	// Without such a rule filters come back as they are.
	RoleRecordFilters(ctx context.Context, entity string, filters map[string]any) map[string]any
}

// BranchLimit is the caller's branch limit through port; a port without the
// extension reports none.
func BranchLimit(ctx context.Context, port AuthorizationPort, resource, action string) (warehouseIDs []string, limited bool) {
	if scoped, ok := port.(RoleRecordScope); ok && scoped != nil {
		return scoped.BranchLimit(ctx, resource, action)
	}
	return nil, false
}

// StrictBranchLimit is like BranchLimit, except it fails closed (no branches,
// limited=true) when port is nil or does not implement RoleRecordScope.
func StrictBranchLimit(ctx context.Context, port AuthorizationPort, resource, action string) (warehouseIDs []string, limited bool) {
	if scoped, ok := port.(RoleRecordScope); ok && scoped != nil {
		return scoped.BranchLimit(ctx, resource, action)
	}
	return nil, true
}

// RoleRecordFilters narrows filters through port; a port without the extension
// leaves them.
func RoleRecordFilters(ctx context.Context, port AuthorizationPort, entity string, filters map[string]any) map[string]any {
	if scoped, ok := port.(RoleRecordScope); ok && scoped != nil {
		return scoped.RoleRecordFilters(ctx, entity, filters)
	}
	return filters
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

type callRegisterKey struct{}

// WithCallRegister records how to read the register a running function call
// names. The function registry sets it.
func WithCallRegister(ctx context.Context, register func() string) context.Context {
	return context.WithValue(ctx, callRegisterKey{}, register)
}

// CallRegister is the register the running function call names, or "".
func CallRegister(ctx context.Context) string {
	if register, ok := ctx.Value(callRegisterKey{}).(func() string); ok {
		return register()
	}
	return ""
}
