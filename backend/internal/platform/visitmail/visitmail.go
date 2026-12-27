// Package visitmail emails and texts a customer about a visit they are
// expected at: an appointment (bookings) or a table reservation
// (reservations). They are told when it is booked, moved and cancelled, each
// once, and reminded before it. The company switches email and texts on
// separately, and a visit with only a phone number is told by text.
//
// The module calls Created and Updating from its entity's hooks, so a message
// is queued in the transaction that saves the booking. Just before a message
// leaves it is checked against the booking again: one that says a time that no
// longer holds, or goes to an address or number since corrected, is dropped.
//
// A text goes to the phone given for that booking and to no other: the
// customer record's number is not borrowed, since nobody gave it for this.
package visitmail

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/bookingsettings"
	"github.com/LinearBits/linear-erp/internal/platform/email"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/sms"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/textqueue"
)

// Visit is one booking as its customer knows it.
type Visit struct {
	ID string
	// Title is what they booked: "Haircut", "Table for 4".
	Title      string
	Start, End time.Time
	// Expected: the customer is expected (booked or confirmed, not archived).
	Expected bool
	// Requested: the customer asked for this time themselves and it waits for
	// the company's word, so they are told when it is called off too.
	Requested bool
	// Cancelled: the booking was called off.
	Cancelled bool

	Name, Email, CustomerID string
	// Phone is the number given for this booking.
	Phone string
}

// Desk writes the mails of one kind of booking.
type Desk struct {
	Deps pluginkit.ServiceDeps
	// Entity is the booking's entity, Noun what a customer calls it.
	Entity, Noun string
	// On reads the company's switch for these mails, TextsOn the one for texts.
	On      func(bookingsettings.Settings) bool
	TextsOn func(bookingsettings.Settings) bool
	// Read turns a stored row into a Visit.
	Read func(ctx context.Context, row map[string]any) (Visit, error)
	// ManageURL is where the customer changes or cancels it themselves, "" when
	// they cannot. Optional.
	ManageURL func(ctx context.Context, row map[string]any) (string, error)
}

// The mails of a visit; the mail queue's kind is "<noun>_<message>".
const (
	msgConfirmation = "confirmation"
	msgChange       = "change"
	msgCancellation = "cancellation"
	msgReminder     = "reminder"
)

// reminderSpacing: a visit booked or moved so late that its reminder would
// follow within this time gets none; the customer was just told.
const reminderSpacing = 2 * time.Hour

func (d Desk) kind(message string) string { return kindOf(d.Noun, message) }

func kindOf(noun, message string) string { return noun + "_" + message }

// AnswerKinds are the queue's kinds of the mails that answer a change to a
// booking: every mail but the reminder.
func AnswerKinds(noun string) []string {
	return []string{kindOf(noun, msgConfirmation), kindOf(noun, msgChange), kindOf(noun, msgCancellation)}
}

// key names one mail of a visit. The start is part of it: a mail about another
// time is another mail.
func (d Desk) key(message string, v Visit, extra ...string) string {
	return strings.Join(append([]string{d.Noun, v.ID, message, strconv.FormatInt(v.Start.Unix(), 10)}, extra...), ":")
}

// Register installs the check made just before a mail of this desk leaves.
func (d Desk) Register() {
	for _, message := range []string{msgConfirmation, msgChange, msgCancellation, msgReminder} {
		d.Deps.Mail.Handle(d.kind(message), mailqueue.Handler{
			StillWanted: func(ctx context.Context, m mailqueue.Stored) (bool, error) { return d.stillWanted(ctx, message, m) },
		})
		d.Deps.Texts.Handle(d.kind(message), textqueue.Handler{
			StillWanted: func(ctx context.Context, m textqueue.Stored) (bool, error) { return d.textStillWanted(ctx, message, m) },
			// The text can carry the link that changes the booking.
			Forget: d.ManageURL != nil,
		})
	}
}

func (d Desk) stillWanted(ctx context.Context, message string, m mailqueue.Stored) (bool, error) {
	on, err := d.settings(ctx)
	if err != nil || !on.mail {
		return false, err
	}
	row, v, err := d.stored(ctx, m.EntityID, on)
	if err != nil || row == nil {
		return false, err
	}
	if message == msgCancellation {
		return v.Cancelled && v.Email == m.To, nil
	}
	if !d.holds(ctx, message, v, m.DedupeKey) {
		return false, nil
	}
	if v.Email != m.To && message == msgReminder {
		return false, d.readdress(ctx, row, v)
	}
	return v.Email == m.To, nil
}

// textStillWanted is stillWanted for a text. A corrected number needs no
// second reminder: saving the booking moved the one there is.
func (d Desk) textStillWanted(ctx context.Context, message string, m textqueue.Stored) (bool, error) {
	on, err := d.settings(ctx)
	if err != nil || !on.text {
		return false, err
	}
	row, v, err := d.stored(ctx, m.EntityID, on)
	if err != nil || row == nil || v.Phone != m.To {
		return false, err
	}
	if message == msgCancellation {
		return v.Cancelled, nil
	}
	return d.holds(ctx, message, v, m.DedupeKey), nil
}

// stored reads the booking a queued message is about; a nil row is one that
// is gone.
func (d Desk) stored(ctx context.Context, id string, on channels) (map[string]any, Visit, error) {
	row, err := d.Deps.CRUD.Get(ctx, d.Entity, id)
	if apperr.IsNotFound(err) || (err == nil && row == nil) {
		return nil, Visit{}, nil
	}
	if err != nil {
		return nil, Visit{}, err
	}
	v, err := d.read(ctx, row, on)
	return row, v, err
}

// holds reports whether a message written under key still says what is true
// of the visit: it is expected, ahead, and at the time the message names.
func (d Desk) holds(ctx context.Context, message string, v Visit, key string) bool {
	return v.Expected && v.Start.After(d.now(ctx)) && strings.HasPrefix(key+":", d.key(message, v)+":")
}

// readdress sends the reminder to the address the customer's record has now:
// a booking without one of its own is not saved when that is corrected.
func (d Desk) readdress(ctx context.Context, row map[string]any, v Visit) error {
	if v.Email == "" {
		return nil
	}
	mail, err := d.write(ctx, msgReminder, row, v)
	if err != nil {
		return err
	}
	mail.DedupeKey, mail.ExpiresAt = d.key(msgReminder, v, v.Email), v.Start
	_, err = d.Deps.Mail.Enqueue(ctx, mail)
	return err
}

// now is the ERP clock.
func (d Desk) now(ctx context.Context) time.Time { return d.Deps.Now(ctx) }

// channels are the ways this desk's messages go out for the company, and how
// long before a visit its reminder does.
type channels struct {
	mail, text bool
	reminder   time.Duration
}

func (c channels) any() bool { return c.mail || c.text }

// settings reports which of this desk's messages go out: mail when email is
// set up and switched on, texts when the company has a text account and
// switched them on.
func (d Desk) settings(ctx context.Context) (channels, error) {
	mail := d.Deps.Mail.Available()
	text := false
	if d.TextsOn != nil {
		var err error
		if text, err = d.Deps.Texts.Available(ctx); err != nil {
			return channels{}, err
		}
	}
	if !mail && !text {
		return channels{}, nil
	}
	s, err := bookingsettings.Load(ctx, d.Deps.CRUD, tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return channels{}, err
	}
	return channels{mail: mail && d.On(s), text: text && d.TextsOn(s), reminder: time.Duration(s.ReminderHours) * time.Hour}, nil
}

// read is the row as a Visit, with the customer record's name and address
// where the booking has none of its own. The phone is the booking's own, as
// the world dials it where it can be written so, and empty while texts are off.
func (d Desk) read(ctx context.Context, row map[string]any, on channels) (Visit, error) {
	v, err := d.Read(ctx, row)
	if err != nil {
		return v, err
	}
	v.ID = strings.TrimSpace(conv.AsString(row["id"]))
	v.Email = mailqueue.ValidAddress(v.Email)
	if v.Phone = mailqueue.SingleLine(v.Phone); !on.text {
		v.Phone = ""
	} else if number, ok, err := d.Deps.Texts.Number(ctx, v.Phone); err != nil {
		return v, err
	} else if ok {
		v.Phone = number
	}
	if archived := conv.ToBool(row["archived"]) || conv.ToBool(row["voided"]); archived {
		v.Expected = false
	}
	if v.CustomerID != "" && (v.Email == "" || v.Name == "") {
		customer, err := d.Deps.CRUD.Get(ctx, "Customer", v.CustomerID)
		if err != nil && !apperr.IsNotFound(err) {
			return v, err
		}
		if v.Email == "" {
			v.Email = mailqueue.ValidAddress(conv.AsString(customer["email"]))
		}
		if v.Name == "" {
			v.Name = conv.AsString(customer["full_name"])
		}
	}
	v.Name = mailqueue.SingleLine(v.Name)
	v.Title = mailqueue.SingleLine(v.Title)
	return v, nil
}

// Created is for the entity's AfterCreate hook.
func (d Desk) Created(ctx context.Context, row map[string]any) error {
	on, err := d.settings(ctx)
	if err != nil || !on.any() {
		return err
	}
	v, err := d.read(ctx, row, on)
	if err != nil {
		return err
	}
	return d.booked(ctx, on, row, v)
}

// Updating is for the entity's BeforeUpdate hook, after its checks: row is the
// booking as it will be saved, compared with the stored one.
func (d Desk) Updating(ctx context.Context, id string, row map[string]any) error {
	on, err := d.settings(ctx)
	if err != nil || !on.any() {
		return err
	}
	stored, err := d.Deps.CRUD.Get(ctx, d.Entity, id)
	if err != nil {
		return err
	}
	before, err := d.read(ctx, stored, on)
	if err != nil {
		return err
	}
	after, err := d.read(ctx, row, on)
	if err != nil {
		return err
	}
	after.ID = before.ID
	switch {
	case !before.Expected && after.Expected:
		return d.booked(ctx, on, row, after)
	case (before.Expected || before.Requested) && after.Cancelled:
		return d.cancelled(ctx, on, row, before, after)
	case before.Expected && !after.Expected:
		return d.cancelReminder(ctx, before)
	case !after.Expected:
		return nil
	}
	moved := !before.Start.Equal(after.Start) || !before.End.Equal(after.End) || before.Title != after.Title
	switch {
	case moved:
		if err := d.cancelReminder(ctx, before); err != nil {
			return err
		}
		stamp := strconv.FormatInt(d.now(ctx).UnixNano(), 10)
		if err := d.send(ctx, on, msgChange, row, after, stamp, stamp); err != nil {
			return err
		}
	case before.Email != after.Email || before.Phone != after.Phone:
		// The address or number was corrected: whoever reads the new one was
		// not told yet.
		told := on
		told.mail, told.text = on.mail && before.Email != after.Email, on.text && before.Phone != after.Phone
		if err := d.send(ctx, told, msgConfirmation, row, after, after.Email, after.Phone); err != nil {
			return err
		}
	case before.Name == after.Name:
		return nil
	}
	return d.remind(ctx, on, row, after)
}

func (d Desk) booked(ctx context.Context, on channels, row map[string]any, v Visit) error {
	if !v.Expected {
		return nil
	}
	if err := d.send(ctx, on, msgConfirmation, row, v, v.Email, v.Phone); err != nil {
		return err
	}
	return d.remind(ctx, on, row, v)
}

func (d Desk) cancelled(ctx context.Context, on channels, row map[string]any, before, v Visit) error {
	if err := d.cancelReminder(ctx, before); err != nil {
		return err
	}
	v.Start, v.End = before.Start, before.End
	return d.send(ctx, on, msgCancellation, row, v, "", "")
}

// cancelReminder withdraws the reminder of a visit, by mail and by text.
func (d Desk) cancelReminder(ctx context.Context, v Visit) error {
	key := d.key(msgReminder, v)
	if err := d.Deps.Mail.Cancel(ctx, key); err != nil {
		return err
	}
	return d.Deps.Texts.Cancel(ctx, key)
}

// keyed is the key of a message with what tells it from another about the
// same visit and time: the address it goes to, or the moment it was changed.
func (d Desk) keyed(message string, v Visit, extra string) string {
	if extra == "" {
		return d.key(message, v)
	}
	return d.key(message, v, extra)
}

// send queues a mail and a text about a visit that is still ahead, each once
// per key and only where the visit has an address or a number for it. One that
// was dropped before it left, because the booking changed meanwhile, goes out
// when it is true again.
func (d Desk) send(ctx context.Context, on channels, message string, row map[string]any, v Visit, mailExtra, textExtra string) error {
	if !v.Start.After(d.now(ctx)) {
		return nil
	}
	if on.mail && v.Email != "" {
		mail, err := d.write(ctx, message, row, v)
		if err != nil {
			return err
		}
		mail.DedupeKey, mail.ExpiresAt = d.keyed(message, v, mailExtra), v.Start
		if _, err := d.Deps.Mail.Schedule(ctx, mail); err != nil {
			return err
		}
	}
	if on.text && v.Phone != "" {
		text, err := d.writeText(ctx, message, row, v)
		if err != nil {
			return err
		}
		text.DedupeKey, text.ExpiresAt = d.keyed(message, v, textExtra), v.Start
		if _, err := d.Deps.Texts.Schedule(ctx, text); err != nil {
			return err
		}
	}
	return nil
}

func (d Desk) remind(ctx context.Context, on channels, row map[string]any, v Visit) error {
	sendAt := v.Start.Add(-on.reminder)
	if on.reminder <= 0 || sendAt.Before(d.now(ctx).Add(reminderSpacing)) {
		return nil
	}
	if on.mail && v.Email != "" {
		mail, err := d.write(ctx, msgReminder, row, v)
		if err != nil {
			return err
		}
		mail.DedupeKey, mail.SendAt, mail.ExpiresAt = d.key(msgReminder, v), sendAt, v.Start
		if _, err := d.Deps.Mail.Schedule(ctx, mail); err != nil {
			return err
		}
	}
	// A number nobody can dial was already shown as such with the confirmation.
	if on.text && strings.HasPrefix(v.Phone, "+") {
		text, err := d.writeText(ctx, msgReminder, row, v)
		if err != nil {
			return err
		}
		text.DedupeKey, text.SendAt, text.ExpiresAt = d.key(msgReminder, v), sendAt, v.Start
		if _, err := d.Deps.Texts.Schedule(ctx, text); err != nil {
			return err
		}
	}
	return nil
}

// TextOf is what a text about a visit says: the company first, what and when,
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
