package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	subscriptionstypes "github.com/LinearBits/linear-erp/internal/modules/subscriptions/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/email"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	dunningMailKind = "subscription_dunning"
	// maxListedInvoices is how many unpaid invoices one mail lists.
	maxListedInvoices = 50
	noticeDay         = "2 Jan 2006"
)

// dunningNotice is what a customer is told once the company's own dunning rule
// answered about their subscription.
type dunningNotice struct {
	answer dunningPolicyResult
	// status is the subscription's once the answer counts.
	status string
	// until is the day an active subscription stops being active, zero when the
	// rule names none.
	until    time.Time
	label    string
	customer string
	invoices []unpaidInvoice
}

type unpaidInvoice struct {
	number string
	due    time.Time
	left   string
}

func (n dunningNotice) subject() string {
	switch {
	case n.status == subscriptionStatusCancelled:
		return n.label + " is cancelled"
	case n.status == subscriptionStatusPaused:
		return n.label + " is paused"
	case n.answer.action == dunningRetry:
		return "Payment due for " + n.label
	default:
		return "Your payment for " + n.label + " is late"
	}
}

func (n dunningNotice) intro() []string {
	greeting := "Hello,"
	if n.customer != "" {
		greeting = "Hello " + n.customer + ","
	}
	late := "We have not received your payment for " + n.label + "."
	if n.answer.action == dunningRetry {
		late += " Please pay what is listed below."
	}
	out := []string{greeting, late}
	if n.answer.notifyCustomer {
		out = append(out, n.outcome())
	}
	return out
}

// outcome says what becomes of the subscription.
func (n dunningNotice) outcome() string {
	switch n.status {
	case subscriptionStatusCancelled:
		return "Your subscription is cancelled. What is listed below is still to be paid."
	case subscriptionStatusPaused:
		if n.answer.resumeWhenPaid {
			return "Your subscription is paused. It starts again once your payment reaches us."
		}
		return "Your subscription is paused. It can start again once your payment reaches us."
	case subscriptionStatusOver:
		return "Your subscription is not renewed until your payment reaches us."
	}
	switch {
	case n.until.IsZero():
		return "Your subscription stays active for now."
	case n.answer.action == dunningSuspend:
		return "Your subscription is paused on " + n.until.Format(noticeDay) + " unless your payment reaches us before then."
	case n.answer.action == dunningCancel:
		return "Your subscription is cancelled on " + n.until.Format(noticeDay) + " unless your payment reaches us before then."
	default:
		return "Your subscription stays active until " + n.until.AddDate(0, 0, -1).Format(noticeDay) + "."
	}
}

func (n dunningNotice) mail(company mailqueue.Company) (mailqueue.Mail, error) {
	body := email.CompanyMail{
		Company: company.Name, Heading: n.subject(), Intro: n.intro(),
		Outro: []string{"If you have already paid, please ignore this email.", company.AnswerLine()}, Footer: company.Signature(),
	}
	// A code such as overdue_30_days is for the company's own books.
	if n.answer.notifyCustomer && strings.Contains(strings.TrimSpace(n.answer.reason), " ") {
		body.Message = n.answer.reason
	}
	if len(n.invoices) > 0 {
		table := email.MailTable{Columns: []email.MailColumn{{Label: "Invoice"}, {Label: "Due"}, {Label: "Still to pay", Numeric: true}}}
		for _, invoice := range n.invoices {
			table.Rows = append(table.Rows, email.MailRow{Cells: []string{invoice.number, invoice.due.Format(noticeDay), invoice.left}})
		}
		body.Tables = []email.MailTable{table}
	}
	html, text, err := body.Render()
	if err != nil {
		return mailqueue.Mail{}, err
	}
	return mailqueue.Mail{
		Kind: dunningMailKind, EntityType: subscriptionstypes.EntityCustomerSubscription,
		FromName: company.Name, ReplyTo: company.Email, Subject: body.Heading, HTML: html, Text: text,
	}, nil
}

// dunningMailer emails the customers of subscriptions with unpaid invoices.
type dunningMailer struct{ deps pluginkit.ServiceDeps }

// send queues the notice, in the caller's transaction, for everybody who gets
// the customer's invoices. problem says in plain words why nobody was told.
func (m *dunningMailer) send(ctx context.Context, id string, sub *lockedSubscription, notice dunningNotice, today time.Time) (problem string, err error) {
	if !m.deps.Mail.Available() {
		return "The customer was not told: email is not set up on this server.", nil
	}
	customer, err := m.deps.CRUD.Get(ctx, "Customer", sub.CustomerID)
	if err != nil && !apperr.IsNotFound(err) {
		return "", fmt.Errorf("read the customer: %w", err)
	}
	addresses, err := pluginkit.InvoiceAddresses(ctx, m.deps.Registry, sub.CustomerID, conv.AsString(customer["email"]))
	if err != nil {
		return "", fmt.Errorf("find the customer's address: %w", err)
	}
	addresses = slices.DeleteFunc(addresses, func(address string) bool { return mailqueue.ValidAddress(address) == "" })
	if len(addresses) == 0 {
		return "The customer was not told: there is no email address on their card.", nil
	}
	company, err := mailqueue.LoadCompany(ctx, m.deps.CRUD, tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return "", err
	}
	if notice.invoices, err = m.unpaid(ctx, id, sub, today); err != nil {
		return "", err
	}
	notice.label, notice.customer = sub.label(), mailqueue.SingleLine(conv.CoalesceString(customer["full_name"], sub.CustomerName))
	mail, err := notice.mail(company)
	if err != nil {
		return "", err
	}
	mail.EntityID = id
	event := strings.Join([]string{dunningMailKind, id, today.Format(time.DateOnly), notice.answer.action, notice.status}, ":")
	for _, address := range addresses {
		mail.To, mail.DedupeKey = address, event+":"+address
		if _, err := m.deps.Mail.Enqueue(ctx, mail); err != nil {
			return "", err
		}
	}
	return "", nil
}

// unpaid lists the subscription's invoices that are past their due date, the
// oldest first.
func (m *dunningMailer) unpaid(ctx context.Context, id string, sub *lockedSubscription, today time.Time) ([]unpaidInvoice, error) {
	rows, err := m.deps.CRUD.ListData(ctx, "Invoice", map[string]any{
		"subscription_id": id, "status": map[string]any{"$in": []string{"sent", "partially_paid", "overdue"}}, "__skip_total": true,
	}, maxListedInvoices, 0)
	if err != nil {
		return nil, fmt.Errorf("list the unpaid invoices: %w", err)
	}
	var out []unpaidInvoice
	for _, row := range rows {
		due := companyday.OfDocument(conv.ToTime(row["due_at"]), companyday.LocationNamed(sub.Timezone))
		left := conv.ToFloat64(row["balance_due"])
		if !due.Before(today) || left <= 0 {
			continue
		}
		currency := conv.AsString(row["currency"])
		if currency == "" {
			currency = sub.Currency
		}
		out = append(out, unpaidInvoice{
			number: conv.AsString(row["invoice_number"]), due: due, left: currency + " " + money.Text(left, money.Decimals(currency)),
		})
	}
	slices.SortFunc(out, func(a, b unpaidInvoice) int { return a.due.Compare(b.due) })
	return out, nil
}
