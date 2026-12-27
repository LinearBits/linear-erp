package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/billing/types"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// processWebhookEvent dispatches the webhook event to the appropriate handler.
func (s *DefaultService) processWebhookEvent(ctx context.Context, evt stripeEvent, tenantID string) error {
	switch {
	case strings.HasPrefix(evt.Type, "customer.subscription."):
		return s.handleSubscriptionEvent(ctx, evt.Data.Object, tenantID, stripeEventTime(evt))
	case evt.Type == "customer.created" || evt.Type == "customer.updated":
		return s.handleCustomerEvent(ctx, evt.Data.Object, tenantID, stripeEventTime(evt))
	case evt.Type == "invoice.upcoming":
		// A preview of the next invoice, without an id: there is nothing to keep.
		return nil
	case strings.HasPrefix(evt.Type, "invoice."):
		return s.handleInvoiceEvent(ctx, evt.Data.Object, tenantID, stripeEventTime(evt))
	case evt.Type == "payment_method.attached" || evt.Type == "payment_method.updated":
		return s.handlePaymentMethodEvent(ctx, evt.Data.Object, tenantID, stripeEventTime(evt))
	case evt.Type == "payment_method.detached":
		return s.handlePaymentMethodDetached(ctx, evt.Data.Object, tenantID, stripeEventTime(evt))
	default:
		// Unknown event type — log and ignore.
		logging.InfraEvent(ctx, slog.LevelInfo, "billing.webhook.unhandled_event_type",
			slog.String(logging.FieldFailureLocation, "billing.service.processWebhookEvent"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
			slog.String("failure_step", "route_webhook_type"),
			slog.String("event_type", evt.Type),
			slog.String("module", "billing"),
			slog.String("operation", "process_webhook"),
		)
		return nil
	}
}

func stripeEventRequiresTenant(eventType string) bool {
	return strings.HasPrefix(eventType, "customer.subscription.") ||
		eventType == "customer.created" ||
		eventType == "customer.updated" ||
		strings.HasPrefix(eventType, "invoice.") ||
		eventType == "payment_method.attached" ||
		eventType == "payment_method.updated" ||
		eventType == "payment_method.detached"
}

// ---------------------------------------------------------------------------
// Webhook event processors
// ---------------------------------------------------------------------------

func (s *DefaultService) handleCustomerEvent(ctx context.Context, data json.RawMessage, tenantID string, eventAt *time.Time) error {
	var obj stripeCustomerObject
	if err := json.Unmarshal(data, &obj); err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "billing.webhook.customer.unmarshal_failed", "billing.service.handleCustomerEvent", "unmarshal", err)
	}

	// Try to extract tenant_id from metadata if not provided.
	if tenantID == "" {
		tenantID = extractFieldFromJSON(obj.Metadata, "tenant_id")
	}
	if tenantID == "" {
		logging.InfraEvent(ctx, slog.LevelWarn, "billing.webhook.customer.no_tenant_id",
			slog.String(logging.FieldFailureLocation, "billing.service.handleCustomerEvent"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
			slog.String("failure_step", "extract_tenant_from_metadata"),
			slog.String("stripe_customer_id", obj.ID),
			slog.String("module", "billing"),
			slog.String("operation", "handle_customer_event"),
		)
		return fmt.Errorf("stripe webhook customer.created/updated missing tenant_id (customer=%s)", obj.ID)
	}

	cust := &types.StripeCustomer{
		TenantID:         tenantID,
		StripeCustomerID: obj.ID,
		StripeEmail:      obj.Email,
		Name:             obj.Name,
		Currency:         obj.Currency,
		Balance:          obj.Balance,
		Delinquent:       obj.Delinquent,
		Metadata:         obj.Metadata,
		EventCreatedAt:   eventAt,
	}
	if obj.InvoiceSettings != nil {
		cust.DefaultPaymentMethodID = strings.TrimSpace(obj.InvoiceSettings.DefaultPaymentMethod)
	}
	return s.repo.UpsertCustomer(ctx, cust)
}

func stripeEventTime(evt stripeEvent) *time.Time {
	return unixToTimePtr(&evt.Created)
}

func (s *DefaultService) handleSubscriptionEvent(ctx context.Context, data json.RawMessage, tenantID string, eventAt *time.Time) error {
	var obj stripeSubscriptionObject
	if err := json.Unmarshal(data, &obj); err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "billing.webhook.subscription.unmarshal_failed", "billing.service.handleSubscriptionEvent", "unmarshal", err)
	}

	if tenantID == "" {
		tenantID = extractFieldFromJSON(obj.Metadata, "tenant_id")
	}
	if tenantID == "" {
		logging.InfraEvent(ctx, slog.LevelWarn, "billing.webhook.subscription.no_tenant_id",
			slog.String(logging.FieldFailureLocation, "billing.service.handleSubscriptionEvent"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
			slog.String("failure_step", "extract_tenant_from_metadata"),
			slog.String("stripe_subscription_id", obj.ID),
			slog.String("module", "billing"),
			slog.String("operation", "handle_subscription_event"),
		)
		return fmt.Errorf("stripe webhook subscription event missing tenant_id (subscription=%s)", obj.ID)
	}

	var priceID string
	quantity := obj.Quantity
	periodStart, periodEnd := obj.CurrentPeriodStart, obj.CurrentPeriodEnd
	if len(obj.Items.Data) > 0 {
		item := obj.Items.Data[0]
		priceID = item.Price.ID
		if quantity == 0 {
			quantity = item.Quantity
		}
		if periodStart == nil {
			periodStart = item.CurrentPeriodStart
		}
		if periodEnd == nil {
			periodEnd = item.CurrentPeriodEnd
		}
	}
	items := make([]types.StripeSubscriptionItem, 0, len(obj.Items.Data))
	for _, it := range obj.Items.Data {
		items = append(items, types.StripeSubscriptionItem{ID: it.ID, PriceID: it.Price.ID, Quantity: it.Quantity})
	}
	planCode, err := s.subscriptionPlanCode(ctx, priceID, extractFieldFromJSON(obj.Metadata, "plan_code"))
	if err != nil {
		return err
	}

	sub := &types.StripeSubscription{
		StripeSubscriptionID: obj.ID,
		StripeCustomerID:     obj.Customer,
		StripePriceID:        priceID,
		PlanCode:             planCode,
		Status:               obj.Status,
		Quantity:             quantity,
		CancelAtPeriodEnd:    obj.CancelAtPeriodEnd,
		CurrentPeriodStart:   unixToTimePtr(periodStart),
		CurrentPeriodEnd:     unixToTimePtr(periodEnd),
		CanceledAt:           unixToTimePtr(obj.CanceledAt),
		EndedAt:              unixToTimePtr(obj.EndedAt),
		TrialStart:           unixToTimePtr(obj.TrialStart),
		TrialEnd:             unixToTimePtr(obj.TrialEnd),
		Metadata:             obj.Metadata,
		Items:                items,
		EventCreatedAt:       eventAt,
	}
	sub.TenantID = tenantID
	if err := s.repo.UpsertSubscription(ctx, sub); err != nil {
		return err
	}
	if err := s.repo.SyncTenantPlan(ctx, tenantID); err != nil {
		return err
	}
	platformhttp.InvalidateTenantCache(tenantID)
	return nil
}

// subscriptionPlanCode is the plan a subscription is on: the plan that sells
// its price, else the plan_code checkout stamped on it. A plan change in the
// Stripe portal swaps the price and leaves that metadata on the old plan.
func (s *DefaultService) subscriptionPlanCode(ctx context.Context, priceID, checkoutCode string) (string, error) {
	if priceID == "" {
		return checkoutCode, nil
	}
	plans, err := s.repo.ListPlans(ctx, false)
	if err != nil {
		return "", err
	}
	sold := ""
	for _, p := range plans {
		if p.StripePriceMonthly != priceID && p.StripePriceYearly != priceID {
			continue
		}
		if p.Code == checkoutCode {
			return checkoutCode, nil
		}
		if sold == "" {
			sold = p.Code
		}
	}
	if sold == "" {
		return checkoutCode, nil
	}
	return sold, nil
}

func (s *DefaultService) handleInvoiceEvent(ctx context.Context, data json.RawMessage, tenantID string, eventAt *time.Time) error {
	var obj stripeInvoiceObject
	if err := json.Unmarshal(data, &obj); err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "billing.webhook.invoice.unmarshal_failed", "billing.service.handleInvoiceEvent", "unmarshal", err)
	}

	if tenantID == "" {
		tenantID = extractFieldFromJSON(obj.Metadata, "tenant_id")
	}
	if tenantID == "" {
		logging.InfraEvent(ctx, slog.LevelWarn, "billing.webhook.invoice.no_tenant_id",
			slog.String(logging.FieldFailureLocation, "billing.service.handleInvoiceEvent"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
			slog.String("failure_step", "extract_tenant_from_metadata"),
			slog.String("stripe_invoice_id", obj.ID),
			slog.String("module", "billing"),
			slog.String("operation", "handle_invoice_event"),
		)
		return fmt.Errorf("stripe webhook invoice event missing tenant_id (invoice=%s)", obj.ID)
	}

	var paidAt *time.Time
	if obj.StatusTransitions != nil {
		paidAt = unixToTimePtr(obj.StatusTransitions.PaidAt)
	}
	subscriptionID := obj.Subscription
	if parent := obj.Parent; parent != nil && parent.Type == "subscription_details" {
		if details := parent.SubscriptionDetails; details != nil && details.Subscription != "" {
			subscriptionID = details.Subscription
		}
	}
	tax := obj.Tax
	if obj.TotalTaxes != nil {
		tax = 0
		for _, line := range *obj.TotalTaxes {
			tax += line.Amount
		}
	}

	inv := &types.StripeInvoice{
		StripeInvoiceID:      obj.ID,
		StripeCustomerID:     obj.Customer,
		StripeSubscriptionID: subscriptionID,
		Status:               obj.Status,
		Currency:             obj.Currency,
		AmountDue:            obj.AmountDue,
		AmountPaid:           obj.AmountPaid,
		AmountRemaining:      obj.AmountRemaining,
		Subtotal:             obj.Subtotal,
		Tax:                  tax,
		Total:                obj.Total,
		HostedInvoiceURL:     obj.HostedInvoiceURL,
		InvoicePDF:           obj.InvoicePDF,
		PeriodStart:          unixToTimePtr(obj.PeriodStart),
		PeriodEnd:            unixToTimePtr(obj.PeriodEnd),
		DueDate:              unixToTimePtr(obj.DueDate),
		PaidAt:               paidAt,
		AttemptCount:         obj.AttemptCount,
		NextPaymentAttempt:   unixToTimePtr(obj.NextPaymentAttempt),
		Metadata:             obj.Metadata,
		EventCreatedAt:       eventAt,
	}
	inv.TenantID = tenantID
	return s.repo.UpsertInvoice(ctx, inv)
}

func (s *DefaultService) handlePaymentMethodEvent(ctx context.Context, data json.RawMessage, tenantID string, eventAt *time.Time) error {
	var obj stripePaymentMethodObject
	if err := json.Unmarshal(data, &obj); err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "billing.webhook.payment_method.unmarshal_failed", "billing.service.handlePaymentMethodEvent", "unmarshal", err)
	}

	if tenantID == "" {
		tenantID = extractFieldFromJSON(obj.Metadata, "tenant_id")
	}
	if tenantID == "" {
		logging.InfraEvent(ctx, slog.LevelWarn, "billing.webhook.payment_method.no_tenant_id",
			slog.String(logging.FieldFailureLocation, "billing.service.handlePaymentMethodEvent"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
			slog.String("failure_step", "extract_tenant_from_metadata"),
			slog.String("stripe_payment_method_id", obj.ID),
			slog.String("module", "billing"),
			slog.String("operation", "handle_payment_method_event"),
		)
		return fmt.Errorf("stripe webhook payment_method event missing tenant_id (payment_method=%s)", obj.ID)
	}

	pm := &types.StripePaymentMethod{
		StripePaymentMethodID: obj.ID,
		StripeCustomerID:      obj.Customer,
		Type:                  obj.Type,
		Metadata:              obj.Metadata,
		EventCreatedAt:        eventAt,
	}
	pm.TenantID = tenantID

	if obj.Card != nil {
		pm.CardBrand = obj.Card.Brand
		pm.CardLast4 = obj.Card.Last4
		pm.CardExpMonth = obj.Card.ExpMonth
		pm.CardExpYear = obj.Card.ExpYear
	}

	return s.repo.UpsertPaymentMethod(ctx, pm)
}

func (s *DefaultService) handlePaymentMethodDetached(ctx context.Context, data json.RawMessage, tenantID string, eventAt *time.Time) error {
	var obj struct {
		ID       string          `json:"id"`
		Metadata json.RawMessage `json:"metadata"`
	}
	if err := json.Unmarshal(data, &obj); err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "billing.webhook.payment_method_detached.unmarshal_failed", "billing.service.handlePaymentMethodDetached", "unmarshal", err)
	}
	if obj.ID == "" {
		return nil
	}
	if tenantID == "" {
		tenantID = extractFieldFromJSON(obj.Metadata, "tenant_id")
	}
	if tenantID == "" {
		return nil
	}
	return s.repo.SoftDeletePaymentMethod(ctx, tenantID, obj.ID, eventAt)
}

// Ensure DefaultService implements Service.
var _ Service = (*DefaultService)(nil)
