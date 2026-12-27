package service

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/email"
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
	invoiceEmailNotAll   = "It could not be delivered to everybody it was for."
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
	s.logInvoiceEmail(after, letter.id(), s.invoiceEmails.MarkSent(after, letter.id(), strings.Join(reached, ", "), ""))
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
// again later, for those it did not reach.
func (s *DefaultService) SendQueuedInvoice(ctx context.Context, invoiceID string) error {
	claimed, err := s.invoiceEmails.ClaimDue(ctx, invoiceID)
	if err != nil || claimed == nil {
		return err
	}
	after := context.WithoutCancel(ctx)
	if s.mailer == nil || !s.mailer.Available() {
		return s.stopInvoiceEmail(after, claimed, claimed.SentTo, invoiceEmailNoServer)
	}
	reached, err := s.tryInvoiceEmail(ctx, claimed)
	if err == nil {
		return s.invoiceEmails.MarkSent(after, invoiceID, reached, "")
	}
	var refusal *email.Refusal
	last := claimed.Attempts > len(invoiceEmailWaits)
	switch {
	case errors.As(err, &refusal) && !refusal.Again.IsZero():
		return s.invoiceEmails.PutOff(after, invoiceID, refusal.Reason, reached, refusal.Again)
	case apperr.IsClientStatus(err):
		return s.stopInvoiceEmail(after, claimed, reached, sentence(apperr.ClientMessage(err)))
	case last || email.IsPermanent(err):
		return s.stopInvoiceEmail(after, claimed, reached, invoiceEmailRefused)
	}
	logging.InfraEvent(after, slog.LevelWarn, "sales.invoice_email.retry",
		slog.String("invoice_id", invoiceID), slog.Int("attempt", claimed.Attempts), logging.ErrorAttr(err))
	return s.invoiceEmails.Retry(after, invoiceID, invoiceEmailRefused, reached, invoiceEmailWaits[claimed.Attempts-1])
}

// tryInvoiceEmail sends a queued invoice to the addresses no earlier try
// reached, and returns all that have it now.
func (s *DefaultService) tryInvoiceEmail(ctx context.Context, claimed *types.InvoiceEmail) (string, error) {
	// The same key each time: a mail service that did take an earlier try does
	// not send it twice.
	key := "invoice/" + tenant.FromContext(ctx).TenantID + "/" + claimed.InvoiceID
	letter, err := s.draftDocumentEmail(ctx, paperKinds["invoice"], claimed.InvoiceID, documentMail{key: key}, nil)
	if err != nil {
		return claimed.SentTo, err
	}
	var have []string
	if claimed.SentTo != "" {
		have = strings.Split(claimed.SentTo, ", ")
		letter.to = slices.DeleteFunc(letter.to, func(address string) bool {
			return slices.ContainsFunc(have, func(done string) bool { return strings.EqualFold(done, address) })
		})
		if len(letter.to) == 0 {
			return claimed.SentTo, nil
		}
		if len(letter.to) == 1 {
			key += "/" + letter.to[0]
		}
	}
	reached, err := s.sendDocumentEmail(ctx, letter, key)
	if have = append(have, reached...); len(have) == 0 {
		s.dropMailLink(ctx, letter.link)
	}
	return strings.Join(have, ", "), err
}

// stopInvoiceEmail ends the tries. An email that got to some of the people it
// was for counts as sent; whoever asked for it is told of the others.
func (s *DefaultService) stopInvoiceEmail(ctx context.Context, claimed *types.InvoiceEmail, reached, problem string) error {
	if reached == "" {
		return s.giveUpInvoiceEmail(ctx, claimed, problem, 0)
	}
	if err := s.invoiceEmails.MarkSent(ctx, claimed.InvoiceID, reached, invoiceEmailNotAll); err != nil {
		return err
	}
	return s.tellInvoiceEmail(ctx, claimed, "did not reach everybody", problem+" The invoice says who has it.")
}

// GiveUpCutOffInvoice fails an email that was being sent when the server
// stopped. It is not sent again by itself: the customer may have it.
func (s *DefaultService) GiveUpCutOffInvoice(ctx context.Context, invoiceID string) error {
	found, err := s.invoiceEmails.Find(ctx, invoiceID)
	if err != nil || found == nil {
		return err
	}
	return s.giveUpInvoiceEmail(ctx, found, invoiceEmailCutOff, invoiceEmailStale)
}

// giveUpInvoiceEmail fails the email and tells whoever asked for it.
func (s *DefaultService) giveUpInvoiceEmail(ctx context.Context, claimed *types.InvoiceEmail, problem string, staleAfter time.Duration) error {
	failed, err := s.invoiceEmails.Fail(ctx, claimed.InvoiceID, problem, staleAfter)
	if err != nil || !failed {
		return err
	}
	return s.tellInvoiceEmail(ctx, claimed, "was not emailed", problem)
}

func (s *DefaultService) tellInvoiceEmail(ctx context.Context, claimed *types.InvoiceEmail, what, problem string) error {
	notes := crud.Get("Notification")
	if notes == nil || claimed.NotifyUserID == "" {
		return nil
	}
	name := "An invoice"
	if row, err := s.Repo().Get(ctx, "Invoice", claimed.InvoiceID); err == nil {
		if number := strings.TrimSpace(conv.AsString(row["invoice_number"])); number != "" {
			name = "Invoice " + number
		}
	}
	_, err := notes.Create(ctx, map[string]any{
		"auth_user_id": claimed.NotifyUserID, "type": InvoiceEmailNotification, "priority": "normal",
		"title": name + " " + what, "message": problem,
		"action_url": "/sales/invoice?id=" + claimed.InvoiceID,
	})
	return err
}

// sentence is a refusal as it reads on its own.
func sentence(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return invoiceEmailRefused
	}
	first, size := utf8.DecodeRuneInString(text)
	text = string(unicode.ToUpper(first)) + text[size:]
	if last, _ := utf8.DecodeLastRuneInString(text); !unicode.IsPunct(last) {
		text += "."
	}
	return text
}
