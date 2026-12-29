package visitmail

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/email"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/sms"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/textqueue"
)

// TextOf renders one visit SMS message, keeping the company, event summary,
// then the link to change it and how to stop texts, each only while the whole
// stays one message long.
func TextOf(message, company, title, when, manageURL, stopHint string) string {
	about := ""
	switch message {
	case msgConfirmation:
		about = title + " is booked for " + when + "."
	case msgChange:
		about = title + " is now on " + when + "."
	case msgCancellation:
		about = title + " on " + when + " is cancelled."
	case msgReminder:
		about = "Reminder: " + title + " on " + when + "."
	}
	link := ""
	if manageURL != "" && message != msgCancellation {
		link = "Change: " + manageURL
	}
	return sms.Compose(company, about, link, stopHint)
}

func (d Desk) writeText(ctx context.Context, message string, row map[string]any, v Visit) (textqueue.Text, error) {
	company, err := mailqueue.LoadCompany(ctx, d.Deps.CRUD, tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return textqueue.Text{}, err
	}
	link := ""
	if d.ManageURL != nil && message != msgCancellation {
		if link, err = d.ManageURL(ctx, row); err != nil {
			return textqueue.Text{}, err
		}
	}
	stopHint, err := d.Deps.Texts.StopHint(ctx)
	if err != nil {
		return textqueue.Text{}, err
	}
	when := v.Start.In(company.Location).Format("Mon 2 Jan, 15:04")
	return textqueue.Text{
		Kind: d.kind(message), EntityType: d.Entity, EntityID: v.ID, To: v.Phone,
		Body: TextOf(message, company.Name, v.Title, when, link, stopHint),
	}, nil
}

// linkLike is a name that a mail reader would turn into a link, in any script,
// or that carries a telephone number. A stranger on the booking page types both
// the name and the address, so such a name is not repeated: the company's mail
// must not carry somebody's advertisement.
var linkLike = regexp.MustCompile(`(?i)[/\\<>@]|\.[a-z]{2,}|[\p{L}\p{N}]{2,}[.。．｡]\p{L}{2,}|(?:\p{Nd}[\s().+-]*){6,}`)

func (d Desk) write(ctx context.Context, message string, row map[string]any, v Visit) (mailqueue.Mail, error) {
	company, err := mailqueue.LoadCompany(ctx, d.Deps.CRUD, tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return mailqueue.Mail{}, err
	}
	at := v.Start.In(company.Location)
	when := at.Format("Monday 2 January 2006, 15:04") + " (" + company.Location.String() + ")"
	hello := "Hello,"
	if v.Name != "" && !linkLike.MatchString(v.Name) {
		hello = "Hello " + v.Name + ","
	}
	mail := email.CompanyMail{
		Company: company.Name, Intro: []string{hello},
		Details: []email.MailDetail{{Label: "What", Value: v.Title}, {Label: "When", Value: when}},
		Outro:   []string{company.AnswerLine()}, Footer: company.Signature(),
	}
	if company.Address != "" {
		mail.Details = append(mail.Details, email.MailDetail{Label: "Where", Value: company.Address})
	}
	day := at.Format("Mon 2 Jan, 15:04")
	subject := ""
	switch message {
	case msgConfirmation:
		subject, mail.Heading = "Your "+d.Noun+" on "+day, "Your "+d.Noun+" is booked"
	case msgChange:
		subject, mail.Heading = "Your "+d.Noun+" is now on "+day, "Your "+d.Noun+" has changed"
		mail.Intro = append(mail.Intro, "These details replace the ones you had.")
	case msgCancellation:
		subject, mail.Heading = "Your "+d.Noun+" on "+day+" is cancelled", "Your "+d.Noun+" is cancelled"
	case msgReminder:
		subject, mail.Heading = "Reminder: your "+d.Noun+" on "+day, "See you soon"
	}
	if d.ManageURL != nil && message != msgCancellation {
		link, err := d.ManageURL(ctx, row)
		if err != nil {
			return mailqueue.Mail{}, err
		}
		if link != "" {
			mail.Button = email.MailButton{Label: "Change or cancel", URL: link}
		}
	}
	html, text, err := mail.Render()
	if err != nil {
		return mailqueue.Mail{}, fmt.Errorf("write the %s mail: %w", d.kind(message), err)
	}
	out := mailqueue.Mail{
		Kind: d.kind(message), EntityType: d.Entity, EntityID: v.ID,
		To: v.Email, FromName: company.Name, ReplyTo: company.Email, Subject: subject, HTML: html, Text: text,
	}
	// The reminder's visit is in the calendar already.
	if message != msgReminder {
		out.Attachments = []email.Attachment{calendarEvent{
			uid: d.Noun + "-" + v.ID + "@linear-erp", summary: v.Title + ", " + company.Name, location: company.Address,
			organizer: company.Email, start: v.Start, end: v.End, stamp: d.now(ctx), cancelled: message == msgCancellation,
		}.attachment()}
	}
	return out, nil
}

// Messages is what the record page shows under "Messages to the customer":
// where they would go, whether they are switched on, and those written so far,
// by mail and by text.
type Messages struct {
	On       bool                 `json:"on"`
	To       string               `json:"to"`
	Messages []mailqueue.Delivery `json:"messages"`

	TextsOn bool                 `json:"texts_on"`
	TextTo  string               `json:"text_to"`
	Texts   []textqueue.Delivery `json:"texts"`
}

// OfRecord names one booking.
type OfRecord struct {
	ID string `json:"id"`
}

// MessagesOf lists the mails of one booking.
func (d Desk) MessagesOf(ctx context.Context, req OfRecord) (*Messages, error) {
	id := strings.TrimSpace(req.ID)
	if id == "" {
		return nil, apperr.Validation("id is required")
	}
	row, err := d.Deps.CRUD.Get(ctx, d.Entity, id)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, apperr.NotFound(d.Noun, id)
	}
	on, err := d.settings(ctx)
	if err != nil {
		return nil, err
	}
	v, err := d.read(ctx, row, on)
	if err != nil {
		return nil, err
	}
	sent, err := d.Deps.Mail.ForRecord(ctx, d.Entity, id)
	if err != nil {
		return nil, err
	}
	texts, err := d.Deps.Texts.ForRecord(ctx, d.Entity, id)
	if err != nil {
		return nil, err
	}
	out := &Messages{On: on.mail, To: v.Email, Messages: sent, TextsOn: on.text, TextTo: v.Phone, Texts: texts}
	authz := pluginkit.AuthorizationFromRegistry(d.Deps.Registry)
	out.To = plugincaps.ShownCustomerEmail(ctx, authz, out.To)
	for i := range sent {
		sent[i].To = plugincaps.ShownCustomerEmail(ctx, authz, sent[i].To)
	}
	out.TextTo = plugincaps.ShownCustomerPhone(ctx, authz, out.TextTo)
	for i := range texts {
		texts[i].To = plugincaps.ShownCustomerPhone(ctx, authz, texts[i].To)
	}
	return out, nil
}
