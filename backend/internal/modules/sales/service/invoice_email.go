package service

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// InvoiceEmailNotification is the type of the notice that an invoice could not
// be emailed.
const InvoiceEmailNotification = "invoice_email"

// invoiceEmailStale is how long an email may take to send. One taken for
// sending longer ago was cut off: whether it went out is not known.
const invoiceEmailStale = 10 * time.Minute

// invoiceEmailWaits are the waits before an email the mail server did not take
// is tried again. After the last one it is given up.
var invoiceEmailWaits = []time.Duration{5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 12 * time.Hour}

const (
	invoiceEmailCutOff   = "Sending was cut off, so it may or may not have gone out. Ask the customer before you send it again."
	invoiceEmailRefused  = "The email could not be delivered."
	invoiceEmailNoServer = "Email is not set up on this server."
)

// GetInvoiceEmailRequest names the invoice whose email is asked about.
type GetInvoiceEmailRequest struct {
	InvoiceID string `json:"invoice_id"`
}

// GetInvoiceEmail says where the invoice's email to its customer stands; the
// state is blank for one that was neither sent nor asked to be.
func (s *DefaultService) GetInvoiceEmail(ctx context.Context, req GetInvoiceEmailRequest) (*types.InvoiceEmail, error) {
	row, err := s.records.Open(ctx, "Invoice", req.InvoiceID)
	if err != nil {
		return nil, err
	}
	none := &types.InvoiceEmail{InvoiceID: conv.AsString(row["id"])}
	if s.invoiceEmails == nil {
		return none, nil
	}
	found, err := s.invoiceEmails.Find(ctx, none.InvoiceID)
	if err != nil || found == nil {
		return none, err
	}
	if found.State != types.InvoiceEmailQueued {
		found.NextAttemptAt = nil
	}
	found.SentTo = plugincaps.ShownCustomerEmail(ctx, s.auth, found.SentTo)
	return found, nil
}

// sendInvoiceByHand sends an invoice a person asked to send. It holds the
// invoice's email meanwhile, so the queue does not send it as well and a second
// click finds it on its way.
func (s *DefaultService) sendInvoiceByHand(ctx context.Context, letter *documentEmail) ([]string, error) {
	if s.invoiceEmails == nil {
		return s.sendDocumentEmail(ctx, letter, "")
	}
	before, ok, err := s.invoiceEmails.ClaimByHand(ctx, letter.id(), invoiceEmailStale)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, apperr.Conflict("this invoice is being emailed right now; look again in a minute")
	}
	// What came of the send is recorded even if the caller has gone away.
	after := context.WithoutCancel(ctx)
	reached, err := s.sendDocumentEmail(ctx, letter, "")
	if len(reached) == 0 {
		s.logInvoiceEmail(after, letter.id(), s.invoiceEmails.PutBack(after, letter.id(), before))
		return nil, err
	}
	s.logInvoiceEmail(after, letter.id(), s.invoiceEmails.MarkSent(after, letter.id(), strings.Join(reached, ", ")))
	return reached, err
}

func (s *DefaultService) logInvoiceEmail(ctx context.Context, invoiceID string, err error) {
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "sales.invoice_email.record_failed",
			slog.String("invoice_id", invoiceID), logging.ErrorAttr(err))
	}
}

// SendQueuedInvoice emails the scoped company's invoice if its email is queued
// and due. An invoice that cannot be emailed as it stands (no address, called
// off since) is given up at once; one the mail server did not take is tried
// again later.
func (s *DefaultService) SendQueuedInvoice(ctx context.Context, invoiceID string) error {
	claimed, err := s.invoiceEmails.ClaimDue(ctx, invoiceID)
	if err != nil || claimed == nil {
		return err
	}
	after := context.WithoutCancel(ctx)
	if s.mailer == nil || !s.mailer.Available() {
		return s.giveUpInvoiceEmail(after, claimed, invoiceEmailNoServer, 0)
	}
	// The same key each time: a mail service that did take an earlier try does
	// not send it twice.
	key := "invoice/" + tenant.FromContext(ctx).TenantID + "/" + invoiceID
	letter, err := s.draftDocumentEmail(ctx, paperKinds["invoice"], invoiceID, documentMail{key: key}, nil)
	var reached []string
	if err == nil {
		if reached, err = s.sendDocumentEmail(ctx, letter, key); len(reached) == 0 {
			s.dropMailLink(ctx, letter.link)
		}
	}
	switch {
	case err == nil:
		return s.invoiceEmails.MarkSent(after, invoiceID, strings.Join(reached, ", "))
	case len(reached) > 0 && claimed.Attempts > len(invoiceEmailWaits):
		return s.invoiceEmails.MarkSent(after, invoiceID, strings.Join(reached, ", "))
	case apperr.IsClientStatus(err):
		return s.giveUpInvoiceEmail(after, claimed, sentence(apperr.ClientMessage(err)), 0)
	case claimed.Attempts > len(invoiceEmailWaits):
		return s.giveUpInvoiceEmail(after, claimed, invoiceEmailRefused, 0)
	}
	logging.InfraEvent(after, slog.LevelWarn, "sales.invoice_email.retry",
		slog.String("invoice_id", invoiceID), slog.Int("attempt", claimed.Attempts), logging.ErrorAttr(err))
	return s.invoiceEmails.Retry(after, invoiceID, invoiceEmailRefused, invoiceEmailWaits[claimed.Attempts-1])
}

// GiveUpCutOffInvoice fails an email that was being sent when the server
// stopped. It is not sent again by itself: the customer may have it.
func (s *DefaultService) GiveUpCutOffInvoice(ctx context.Context, invoiceID string) error {
	email, err := s.invoiceEmails.Find(ctx, invoiceID)
	if err != nil || email == nil {
		return err
	}
	return s.giveUpInvoiceEmail(ctx, email, invoiceEmailCutOff, invoiceEmailStale)
}

// giveUpInvoiceEmail fails the email and tells whoever asked for it.
func (s *DefaultService) giveUpInvoiceEmail(ctx context.Context, email *types.InvoiceEmail, problem string, staleAfter time.Duration) error {
	failed, err := s.invoiceEmails.Fail(ctx, email.InvoiceID, problem, staleAfter)
	if err != nil || !failed || email.NotifyUserID == "" {
		return err
	}
	notes := crud.Get("Notification")
	if notes == nil {
		return nil
	}
	name := "An invoice"
	if row, err := s.Repo().Get(ctx, "Invoice", email.InvoiceID); err == nil {
		if number := strings.TrimSpace(conv.AsString(row["invoice_number"])); number != "" {
			name = "Invoice " + number
		}
	}
	_, err = notes.Create(ctx, map[string]any{
		"auth_user_id": email.NotifyUserID, "type": InvoiceEmailNotification, "priority": "normal",
		"title": name + " was not emailed", "message": problem,
		"action_url": "/sales/invoice?id=" + email.InvoiceID,
	})
	return err
}

// sentence is a refusal as it reads on its own.
func sentence(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return invoiceEmailRefused
	}
	text = strings.ToUpper(text[:1]) + text[1:]
	if !strings.HasSuffix(text, ".") {
		text += "."
	}
	return text
}
