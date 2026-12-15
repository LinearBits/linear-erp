package service

import (
	"encoding/json"
	"time"
)

// stripeEvent is the envelope for a Stripe webhook event.
type stripeEvent struct {
	ID         string `json:"id"`
	Type       string `json:"type"`
	APIVersion string `json:"api_version"`
	Created    int64  `json:"created"`
	Data       struct {
		Object             json.RawMessage `json:"object"`
		PreviousAttributes json.RawMessage `json:"previous_attributes"`
	} `json:"data"`
}

// stripeCustomerObject is the Stripe customer payload as delivered on
// customer.created / customer.updated webhook events.
type stripeCustomerObject struct {
	ID              string          `json:"id"`
	Email           string          `json:"email"`
	Name            string          `json:"name"`
	Currency        string          `json:"currency"`
	Balance         int64           `json:"balance"`
	Delinquent      bool            `json:"delinquent"`
	Metadata        json.RawMessage `json:"metadata"`
	InvoiceSettings *struct {
		DefaultPaymentMethod string `json:"default_payment_method"`
	} `json:"invoice_settings"`
}

// stripeSubscriptionObject is the Stripe subscription payload as delivered on
// customer.subscription.* webhook events.
type stripeSubscriptionObject struct {
	ID                 string          `json:"id"`
	Customer           string          `json:"customer"`
	Status             string          `json:"status"`
	CancelAtPeriodEnd  bool            `json:"cancel_at_period_end"`
	CurrentPeriodStart *int64          `json:"current_period_start"`
	CurrentPeriodEnd   *int64          `json:"current_period_end"`
	CanceledAt         *int64          `json:"canceled_at"`
	EndedAt            *int64          `json:"ended_at"`
	TrialStart         *int64          `json:"trial_start"`
	TrialEnd           *int64          `json:"trial_end"`
	Quantity           int32           `json:"quantity"`
	Metadata           json.RawMessage `json:"metadata"`
	Items              struct {
		Data []struct {
			ID                 string `json:"id"`
			Quantity           int32  `json:"quantity"`
			CurrentPeriodStart *int64 `json:"current_period_start"`
			CurrentPeriodEnd   *int64 `json:"current_period_end"`
			Price              struct {
				ID string `json:"id"`
			} `json:"price"`
		} `json:"data"`
	} `json:"items"`
}

// stripeInvoiceObject is the Stripe invoice payload as delivered on invoice.*
// webhook events.
type stripeInvoiceObject struct {
	ID           string `json:"id"`
	Customer     string `json:"customer"`
	Subscription string `json:"subscription"`
	Parent       *struct {
		Type                string `json:"type"`
		SubscriptionDetails *struct {
			Subscription string `json:"subscription"`
		} `json:"subscription_details"`
	} `json:"parent"`
	Status          string `json:"status"`
	Currency        string `json:"currency"`
	AmountDue       int64  `json:"amount_due"`
	AmountPaid      int64  `json:"amount_paid"`
	AmountRemaining int64  `json:"amount_remaining"`
	Subtotal        int64  `json:"subtotal"`
	Tax             int64  `json:"tax"`
	TotalTaxes      *[]struct {
		Amount int64 `json:"amount"`
	} `json:"total_taxes"`
	Total              int64  `json:"total"`
	HostedInvoiceURL   string `json:"hosted_invoice_url"`
	InvoicePDF         string `json:"invoice_pdf"`
	PeriodStart        *int64 `json:"period_start"`
	PeriodEnd          *int64 `json:"period_end"`
	DueDate            *int64 `json:"due_date"`
	AttemptCount       int32  `json:"attempt_count"`
	NextPaymentAttempt *int64 `json:"next_payment_attempt"`
	StatusTransitions  *struct {
		PaidAt *int64 `json:"paid_at"`
	} `json:"status_transitions"`
	Metadata json.RawMessage `json:"metadata"`
}

// stripePaymentMethodObject is the Stripe payment method payload as delivered on
// payment_method.attached / payment_method.updated webhook events.
type stripePaymentMethodObject struct {
	ID       string `json:"id"`
	Customer string `json:"customer"`
	Type     string `json:"type"`
	Card     *struct {
		Brand    string `json:"brand"`
		Last4    string `json:"last4"`
		ExpMonth int32  `json:"exp_month"`
		ExpYear  int32  `json:"exp_year"`
	} `json:"card"`
	Metadata json.RawMessage `json:"metadata"`
}

// extractTenantID tries to extract tenant_id from the top-level object's
// metadata, then from the subscription metadata Stripe copies onto invoices
// (subscription_details, or parent.subscription_details on newer API versions).
func extractTenantID(data json.RawMessage) string {
	var obj struct {
		Metadata            json.RawMessage `json:"metadata"`
		SubscriptionDetails *struct {
			Metadata json.RawMessage `json:"metadata"`
		} `json:"subscription_details"`
		Parent *struct {
			SubscriptionDetails *struct {
				Metadata json.RawMessage `json:"metadata"`
			} `json:"subscription_details"`
		} `json:"parent"`
	}
	if err := json.Unmarshal(data, &obj); err != nil {
		return ""
	}
	if id := extractFieldFromJSON(obj.Metadata, "tenant_id"); id != "" {
		return id
	}
	if obj.SubscriptionDetails != nil {
		if id := extractFieldFromJSON(obj.SubscriptionDetails.Metadata, "tenant_id"); id != "" {
			return id
		}
	}
	if obj.Parent != nil && obj.Parent.SubscriptionDetails != nil {
		return extractFieldFromJSON(obj.Parent.SubscriptionDetails.Metadata, "tenant_id")
	}
	return ""
}

// extractStripeCustomerID returns the Stripe customer the webhook object belongs
// to: the object itself for customer.* events, else its "customer" reference
// (a string id, or an expanded object).
func extractStripeCustomerID(eventType string, data json.RawMessage) string {
	var obj struct {
		ID       string          `json:"id"`
		Customer json.RawMessage `json:"customer"`
	}
	if err := json.Unmarshal(data, &obj); err != nil {
		return ""
	}
	if eventType == "customer.created" || eventType == "customer.updated" {
		return obj.ID
	}
	return customerRefID(obj.Customer)
}

// customerRefID reads a Stripe "customer" reference: a string id or an
// expanded object.
func customerRefID(raw json.RawMessage) string {
	var id string
	if err := json.Unmarshal(raw, &id); err == nil {
		return id
	}
	var expanded struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &expanded); err == nil {
		return expanded.ID
	}
	return ""
}

// eventCustomerID is extractStripeCustomerID plus the pre-change customer for
// payment_method.detached, whose object already has customer=null.
func eventCustomerID(evt stripeEvent) string {
	if id := extractStripeCustomerID(evt.Type, evt.Data.Object); id != "" {
		return id
	}
	if len(evt.Data.PreviousAttributes) == 0 {
		return ""
	}
	var prev struct {
		Customer json.RawMessage `json:"customer"`
	}
	if err := json.Unmarshal(evt.Data.PreviousAttributes, &prev); err != nil {
		return ""
	}
	return customerRefID(prev.Customer)
}

// extractFieldFromJSON extracts a string field from a JSON object.
func extractFieldFromJSON(data json.RawMessage, field string) string {
	if len(data) == 0 {
		return ""
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return ""
	}
	if v, ok := m[field]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// unixToTimePtr converts a Unix timestamp pointer (seconds) to *time.Time.
func unixToTimePtr(ts *int64) *time.Time {
	if ts == nil || *ts == 0 {
		return nil
	}
	t := time.Unix(*ts, 0).UTC()
	return &t
}
