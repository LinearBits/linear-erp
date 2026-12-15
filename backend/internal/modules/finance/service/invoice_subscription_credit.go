package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// billsCustomerSubscription reports whether an invoice bills an active (or
// overdue) subscription of its own customer. Its terms were agreed when the
// subscription was set up, so a renewal is not a new credit decision: the
// renewal job has no role a supervisor's approval could come from, and a
// refused renewal stopped the subscription's billing without anyone seeing it.
// Only the renewal job (a call with no user) is exempt: a person who names a
// subscription on an invoice they write is credit checked like any other.
func (s *DefaultService) billsCustomerSubscription(ctx context.Context, doc map[string]any) bool {
	if scope := tenant.FromContext(ctx); strings.TrimSpace(scope.UserID) != "" || scope.IsCustomer() {
		return false
	}
	subscriptionID := strings.TrimSpace(conv.AsString(doc["subscription_id"]))
	customerID := strings.TrimSpace(conv.AsString(doc["customer_id"]))
	if subscriptionID == "" || customerID == "" {
		return false
	}
	sub, err := s.Repo().Get(ctx, "CustomerSubscription", subscriptionID)
	if err != nil || sub == nil {
		return false
	}
	status := strings.ToLower(strings.TrimSpace(conv.AsString(sub["status"])))
	return strings.TrimSpace(conv.AsString(sub["customer_id"])) == customerID && (status == "active" || status == "overdue")
}
