package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/membershiprule"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// SpendingEvents change how much a customer has spent.
var SpendingEvents = []events.Type{
	events.SaleCreated, events.SaleVoided, events.ReturnCompleted,
	events.InvoiceCreated, events.InvoiceVoided, events.CreditNoteIssued, events.EntityStatusChanged,
}

// RegisterSubscribers looks at a customer's tier again when what they spent
// changed.
func (s *Service) RegisterSubscribers(bus *events.Bus) {
	handler := events.WithSubscriberPluginGate("memberships", s.deps.PluginEnabled, s.onSpendingChanged)
	for _, evt := range SpendingEvents {
		bus.Subscribe(evt, "memberships.spending", handler)
	}
}

// onSpendingChanged does nothing while the company has no tier rule of its own:
// only such a rule goes by what customers spend.
func (s *Service) onSpendingChanged(ctx context.Context, evt events.Event) error {
	if evt.TenantID == "" || evt.CompanyID == "" ||
		(evt.Type == events.EntityStatusChanged && text(evt.Payload["entity_type"]) != "Invoice") {
		return nil
	}
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: evt.TenantID, CompanyID: evt.CompanyID})
	if !membershiprule.Own(ctx) {
		return nil
	}
	customerID, err := s.spender(ctx, evt)
	if err != nil || customerID == "" {
		return err
	}
	return s.reviewCustomer(ctx, customerID)
}

// spender is the customer of the sale or invoice an event is about.
func (s *Service) spender(ctx context.Context, evt events.Event) (string, error) {
	entity, id := "Invoice", evt.EntityID
	switch evt.Type {
	case events.SaleCreated, events.SaleVoided:
		return text(evt.Payload["customer_id"]), nil
	case events.ReturnCompleted:
		entity, id = "Sale", text(evt.Payload["sale_id"])
	}
	if id == "" {
		return "", nil
	}
	row, err := s.deps.CRUD.Get(ctx, entity, id)
	if err != nil && !apperr.IsNotFound(err) {
		return "", err
	}
	return text(row["customer_id"]), nil
}
