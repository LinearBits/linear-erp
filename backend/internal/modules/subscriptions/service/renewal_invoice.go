package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// companyDueDay is a due date as the company's calendar day, by the same
// whole-day rule finance finds late invoices with.
func companyDueDay(due *time.Time, timezone string) *time.Time {
	if due == nil {
		return nil
	}
	day := companyday.OfDocument(*due, companyday.LocationNamed(timezone))
	return &day
}

func resolveDunningInputs(overdue plugincaps.SubscriptionOverdueSummary, next, today time.Time) (failedAttempts, daysOverdue int) {
	dueAnchor := next
	if overdue.OldestDueDate != nil && !overdue.OldestDueDate.IsZero() {
		dueAnchor = calendarDay(*overdue.OldestDueDate)
	}
	daysOverdue = max(int(today.Sub(dueAnchor).Hours()/24), 1)
	failedAttempts = max(overdue.OverdueCount, 1)
	return failedAttempts, daysOverdue
}

func (j *RenewalJob) invoiceCreator() InvoiceCreator {
	if j.invoices == nil {
		return nil
	}
	return j.invoices()
}

// issueRenewalInvoice saves one issued invoice for a period and returns its
// id. Finance prices, taxes and numbers it (the company's sales invoice
// series).
func issueRenewalInvoice(
	ctx context.Context,
	creator InvoiceCreator,
	subscriptionID string,
	sub *lockedSubscription,
	period billingPeriod,
	issued time.Time,
) (string, error) {
	created, err := creator.Create(ctx, renewalInvoicePayload(subscriptionID, sub, period, issued))
	if err != nil {
		return "", fmt.Errorf("create renewal invoice for %s: %w", period.Label(), err)
	}
	invoiceID := crud.Stringify(created["id"])
	if invoiceID == "" {
		return "", errors.New("renewal invoice saved without an id")
	}
	return invoiceID, nil
}

// renewalInvoicePayload is an issued sales invoice for one period, dated on the
// day it is issued (a caught-up period is billed today, not on its past start
// date). It is due the same day, unless the subscription has payment terms:
// finance then sets the due date from them.
func renewalInvoicePayload(subscriptionID string, sub *lockedSubscription, period billingPeriod, issued time.Time) map[string]any {
	description := sub.label() + " (" + period.Label() + ")"
	payload := map[string]any{
		"invoice_type":    "sales",
		"status":          "sent",
		"customer_id":     sub.CustomerID,
		"subscription_id": subscriptionID,
		"invoice_date":    issued,
		"issued_at":       issued,
		"due_at":          issued,
		"reference":       sub.SubscriptionNumber,
		"notes":           description,
		"items": []map[string]any{{
			"description":  description,
			"product_name": description,
			"quantity":     1,
			"unit_price":   sub.Amount,
		}},
	}
	if sub.PaymentTerms != "" {
		delete(payload, "due_at")
		payload["payment_terms"] = sub.PaymentTerms
	}
	// Finance names a customer on file by their card as it is today.
	if sub.CustomerID == "" && sub.CustomerName != "" {
		payload["customer_name"] = sub.CustomerName
	}
	if sub.Currency != "" {
		payload["currency"] = sub.Currency
	}
	if strings.EqualFold(strings.TrimSpace(sub.RevenueRecognition), PlanRevenueDeferred) {
		// Finance books it to deferred revenue and recognises it month by
		// month over the period.
		payload["revenue_recognition"] = PlanRevenueDeferred
		payload["service_period_start"] = period.Start.Format(time.DateOnly)
		payload["service_period_end"] = period.End.Format(time.DateOnly)
	}
	return payload
}
