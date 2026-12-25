package online

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/pkg/possettings"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/email"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/publicpage"
	"github.com/LinearBits/linear-erp/internal/platform/secretbox"
	"github.com/LinearBits/linear-erp/internal/platform/sms"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/textqueue"
)

// What a guest is told about their order: by email when they left an address,
// by text to the phone on the order when the company texts about orders. Each
// message is queued in the transaction that changes the order, once, and
// carries the order's own link. It says nothing the guest typed: a stranger
// must not have the company's mail or texts carry their words to somebody.
const (
	orderEntity = "OnlineOrder"

	msgReceived = "online_order_received"
	msgAccepted = "online_order_accepted"
	msgReady    = "online_order_ready"
	msgDeclined = "online_order_declined"
	// msgPayBack: an order that is over owes its guest what they paid online.
	msgPayBack = "online_order_payment_back"

	// linkPurpose seals an order's link until its last message is written.
	linkPurpose = "online-order-links"

	// maxReceivedADay is how many "we got your order" mails one address gets
	// from a company in a day: whoever orders types the address.
	maxReceivedADay = 6
	// News about food is soon no news.
	mailFor = 6 * time.Hour
	textFor = 2 * time.Hour
)

var errBadEmail = apperr.Validation("Check your email address, or leave it empty.")

const payBackText = "What you paid is going back to your card. That can take a few days, depending on your bank."

// checkEmail takes the address as it was typed; the field may be left empty.
func (r *Request) checkEmail() error {
	typed := oneLine(r.Email)
	if r.Email = mailqueue.ValidAddress(typed); r.Email == "" && typed != "" {
		return errBadEmail
	}
	return nil
}

// RegisterMessages has every message about an order checked against the order
// just before it leaves, and not kept afterwards: its link opens the order.
func (s *Service) RegisterMessages() {
	for _, kind := range []string{msgReceived, msgAccepted, msgReady, msgDeclined, msgPayBack} {
		s.deps.Mail.Handle(kind, mailqueue.Handler{Forget: true, StillWanted: func(ctx context.Context, m mailqueue.Stored) (bool, error) {
			return s.stillWanted(ctx, kind, m.EntityID, m.To, false)
		}})
		s.deps.Texts.Handle(kind, textqueue.Handler{Forget: true, StillWanted: func(ctx context.Context, m textqueue.Stored) (bool, error) {
			return s.stillWanted(ctx, kind, m.EntityID, m.To, true)
		}})
	}
}

// saidBy is the state of an order in which a message is still news. One that
// waited while the order moved on is dropped: the next one says more, and may
// have left already.
var saidBy = map[string]string{
	msgReceived: statusNew,
	msgAccepted: statusAccepted,
	msgReady:    statusReady,
	msgDeclined: statusDeclined,
	msgPayBack:  statusCancelled,
}

// stillNews reports whether an order in status is one the message is about.
// Money can also arrive for an order the shop declined.
func stillNews(kind, status string) bool {
	return saidBy[kind] == status || (kind == msgPayBack && status == statusDeclined)
}

type contact struct {
	status, email, phone, sealed string
}

func (s *Service) contactOf(ctx context.Context, id string) (*contact, error) {
	scope := tenant.FromContext(ctx)
	var c contact
	err := db.Querier(ctx, s.deps.DB).QueryRow(ctx, `SELECT status, email, phone, link_token_sealed FROM online_orders
		WHERE tenant_id = $1 AND company_id = $2 AND id = $3`, scope.TenantID, scope.CompanyID, id).Scan(&c.status, &c.email, &c.phone, &c.sealed)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // An order that is gone is an answer.
	}
	if err != nil {
		return nil, fmt.Errorf("read who ordered online: %w", err)
	}
	return &c, nil
}

// stillWanted drops a message the order has moved past, and one to an address
// or number the order no longer holds: the guest's details were emptied.
func (s *Service) stillWanted(ctx context.Context, kind, id, to string, text bool) (bool, error) {
	c, err := s.contactOf(ctx, id)
	if err != nil || c == nil || !stillNews(kind, c.status) {
		return false, err
	}
	if !text {
		return c.email == to, nil
	}
	on, err := s.deps.CompanyText.OrderTexts(ctx)
	if err != nil || !on {
		return false, err
	}
	number, ok, err := s.deps.Texts.Number(ctx, c.phone)
	return ok && number == to, err
}

func (s *Service) linkBox() *secretbox.Box {
	cfg := s.deps.Config
	if len(cfg.EncryptionKey) == 0 {
		return nil
	}
	return secretbox.NewWithRotation(cfg.EncryptionKey, cfg.EncryptionKeysPrevious, linkPurpose)
}

// channels reports how the guests of the company in ctx hear about an order.
func (s *Service) channels(ctx context.Context) (emails, texts bool, err error) {
	texts, err = s.deps.CompanyText.OrderTexts(ctx)
	return s.deps.Mail.Available(), texts, err
}

// heard fills in how the guest of one order hears about it.
func (s *Service) heard(ctx context.Context, id string, v *Visit) error {
	emails, texts, err := s.channels(ctx)
	if err != nil || (!emails && !texts) {
		return err
	}
	c, err := s.contactOf(ctx, id)
	if err != nil || c == nil {
		return err
	}
	v.Emailed, v.Texted = emails && c.email != "", texts && c.phone != ""
	return nil
}

// received keeps the guest's address and the order's link with a new order, and
// tells the guest that it arrived. It runs in the transaction that made it. An
// order that is paid online has arrived once its money has: its guest hears
// then (announce).
func (s *Service) received(ctx context.Context, id string, req Request, token string, payOnline bool) error {
	emails, texts, err := s.channels(ctx)
	if err != nil || (!emails && !texts) {
		return err
	}
	scope := tenant.FromContext(ctx)
	sealed := ""
	if box := s.linkBox(); box != nil {
		// Without its link a message still says what happened.
		if sealed, err = box.Seal(token, scope.CompanyID); err != nil {
			logging.LogInfraFailure(ctx, "pos.online_order.link_not_kept", "online.Service.received", "seal", err)
			sealed = ""
		}
	}
	address := ""
	if emails {
		address = req.Email
	}
	if address == "" && sealed == "" {
		return nil
	}
	if _, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `UPDATE online_orders SET email = $4, link_token_sealed = $5
		WHERE tenant_id = $1 AND company_id = $2 AND id = $3`, scope.TenantID, scope.CompanyID, id, address, sealed); err != nil {
		return fmt.Errorf("keep how to reach the guest of an online order: %w", err)
	}
	if address == "" || payOnline {
		return nil
	}
	return s.announce(ctx, id)
}

// announce tells the guest who left an address that their order arrived.
func (s *Service) announce(ctx context.Context, id string) error {
	if !s.deps.Mail.Available() {
		return nil
	}
	c, err := s.contactOf(ctx, id)
	if err != nil || c == nil || c.email == "" {
		return err
	}
	sent, err := s.deps.Mail.CountTo(ctx, c.email, s.deps.Now(ctx).Add(-24*time.Hour), msgReceived)
	if err != nil || sent >= maxReceivedADay {
		return err
	}
	o, err := s.load(ctx, id, false)
	if err != nil {
		return err
	}
	return s.tell(ctx, o, msgReceived)
}

// tell queues what the guest hears about the order's new state.
func (s *Service) tell(ctx context.Context, o *Order, kind string) error {
	if _, known := saidBy[kind]; !known {
		return nil
	}
	emails, texts, err := s.channels(ctx)
	if err != nil || (!emails && !texts) {
		return err
	}
	c, err := s.contactOf(ctx, o.ID)
	if err != nil || c == nil {
		return err
	}
	texts = texts && kind != msgReceived && c.phone != ""
	if emails = emails && c.email != ""; !emails && !texts {
		return nil
	}
	scope := tenant.FromContext(ctx)
	company, err := mailqueue.LoadCompany(ctx, s.deps.CRUD, scope.CompanyID)
	if err != nil {
		return err
	}
	now := s.deps.Now(ctx)
	n := news{kind: kind, o: o, company: company, now: now}
	if box := s.linkBox(); box != nil && c.sealed != "" {
		if token, err := box.Open(c.sealed, scope.CompanyID); err == nil {
			n.link = publicpage.Address(s.deps.Config, "/order/status#"+token)
		}
	}
	if emails {
		mail, err := n.mail(c.email)
		if err != nil {
			return err
		}
		mail.DedupeKey, mail.ExpiresAt = kind+":"+o.ID, now.Add(mailFor)
		if _, err := s.deps.Mail.Enqueue(ctx, mail); err != nil {
			return err
		}
	}
	if texts {
		stopHint, err := s.deps.Texts.StopHint(ctx)
		if err != nil {
			return err
		}
		if _, err := s.deps.Texts.Enqueue(ctx, textqueue.Text{
			DedupeKey: kind + ":" + o.ID, Kind: kind, EntityType: orderEntity, EntityID: o.ID, To: c.phone,
			Body: orderText(kind, company.Name, o.Number, o.OrderType, n.readyAt(), n.link, stopHint, o.owedBack() > 0), ExpiresAt: now.Add(textFor),
		}); err != nil {
			return err
		}
	}
	return nil
}

// news is one change of an order, to be written as a mail or a text.
type news struct {
	kind    string
	o       *Order
	company mailqueue.Company
	link    string
	now     time.Time
}

// at writes a time of day, with its day when that is not today.
func (n news) at(t *time.Time) string {
	if t == nil {
		return ""
	}
	loc := n.company.Location
	if loc == nil {
		loc = time.UTC
	}
	at, today := t.In(loc), n.now.In(loc)
	if at.YearDay() == today.YearDay() && at.Year() == today.Year() {
		return at.Format("15:04")
	}
	return at.Format("Mon 2 Jan, 15:04")
}

func (n news) readyAt() string {
	if n.kind != msgAccepted {
		return ""
	}
	return n.at(n.o.ReadyAt)
}

func (n news) mail(to string) (mailqueue.Mail, error) {
	o, delivery := n.o, n.o.OrderType == possettings.OrderDelivery
	body := email.CompanyMail{Company: n.company.Name, Footer: n.company.Signature()}
	subject := ""
	switch n.kind {
	case msgReceived:
		subject = "We got your order " + o.Number
		body.Intro = []string{"Thank you for ordering at " + n.company.Name + ".", "We will write to you again when we accept it."}
		if o.Held > 0 {
			body.Intro[1] = "We got your payment. " + body.Intro[1]
		}
		if n.link != "" {
			body.Outro = []string{"You can call the order off on its page until we accept it."}
			if o.Held > 0 {
				body.Outro[0] += " What you paid then goes back to your card."
			}
		}
	case msgAccepted:
		subject = "Your order " + o.Number + " is accepted"
		body.Intro = []string{"We are making your order."}
	case msgReady:
		subject = "Your order " + o.Number + " is ready"
		body.Intro = []string{"You can collect it now."}
		if delivery {
			subject = "Your order " + o.Number + " is on its way"
			body.Intro = []string{"It left us and is on its way to you."}
		}
	case msgDeclined:
		subject = "We cannot make your order " + o.Number
		body.Intro = []string{"We are sorry: we cannot make this order."}
		switch {
		case o.owedBack() > 0:
			body.Intro = append(body.Intro, payBackText)
		case o.PayState == payChecking:
			body.Intro = append(body.Intro, "We will give back what you paid. Please call us if you do not hear from us.")
		}
		body.Message = o.Reason
	case msgPayBack:
		subject = "Your payment for order " + o.Number + " is going back to you"
		body.Intro = []string{"This order is called off.", payBackText}
	}
	body.Heading = subject
	how := "Collection"
	if delivery {
		how = "Delivery"
	}
	body.Details = []email.MailDetail{{Label: "Order", Value: o.Number}, {Label: "For", Value: how}}
	if wanted := n.at(o.WantedAt); wanted != "" && n.kind == msgReceived {
		body.Details = append(body.Details, email.MailDetail{Label: "Wanted for", Value: wanted})
	}
	if ready := n.readyAt(); ready != "" {
		body.Details = append(body.Details, email.MailDetail{Label: "Ready about", Value: ready})
	}
	switch {
	case n.kind == msgPayBack:
		body.Details = append(body.Details, email.MailDetail{Label: "Going back to you", Value: o.amount(o.owedBack())})
	case n.kind != msgDeclined:
		body.Details = append(body.Details, email.MailDetail{Label: "Total", Value: o.amount(o.Total)})
		if o.Held > 0 {
			body.Details = append(body.Details, email.MailDetail{Label: "Paid online", Value: o.amount(o.Held)})
		}
	}
	if n.link != "" {
		body.Button = email.MailButton{Label: "Follow my order", URL: n.link}
	}
	html, text, err := body.Render()
	if err != nil {
		return mailqueue.Mail{}, err
	}
	return mailqueue.Mail{
		Kind: n.kind, EntityType: orderEntity, EntityID: o.ID, To: to, FromName: n.company.Name, ReplyTo: n.company.Email,
		Subject: subject, HTML: html, Text: text,
	}, nil
}

// orderText is a text about an order: the company first, what happened, the
// order's link, and how to stop the texts while that still fits one message.
func orderText(kind, company, number, orderType, readyAt, link, stopHint string, payBack bool) string {
	about, label := "", "Details: "
	switch kind {
	case msgAccepted:
		about, label = "Order "+number+" is accepted.", "Follow it: "
		if readyAt != "" {
			about += " Ready about " + readyAt + "."
		}
	case msgReady:
		about = "Order " + number + " is ready to collect."
		if orderType == possettings.OrderDelivery {
			about = "Order " + number + " is on its way."
		}
	case msgDeclined:
		about = "Sorry, we cannot make order " + number + "."
		if payBack {
			about += " Your payment is going back to your card."
		}
	case msgPayBack:
		about = "Order " + number + " is called off. Your payment is going back to your card."
	}
	if link != "" {
		about += " " + label + link
	}
	return sms.Compose(company, about, stopHint)
}
