package types

import "context"

type byCustomerKey struct{}

// ByCustomer marks a change the customer makes to their own booking.
func ByCustomer(ctx context.Context) context.Context {
	return context.WithValue(ctx, byCustomerKey{}, true)
}

// MadeByCustomer reports whether the customer makes the change themselves.
func MadeByCustomer(ctx context.Context) bool {
	made, _ := ctx.Value(byCustomerKey{}).(bool)
	return made
}
