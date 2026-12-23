// Package visitmail emails a customer about a visit they are expected at: an
// appointment (bookings) or a table reservation (reservations). They are told
// when it is booked, moved and cancelled, each once, and reminded before it.
//
// The module calls Created and Updating from its entity's hooks, so a mail is
// queued in the transaction that saves the booking. Just before a mail leaves
// it is checked against the booking again: one that says a time that no longer
// holds, or goes to an address since corrected, is dropped.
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
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Visit is one booking as its customer knows it.
type Visit struct {
	ID string
	// Title is what they booked: "Haircut", "Table for 4".
	Title      string
	Start, End time.Time
	// Expected: the customer is expected (booked or confirmed, not archived).
	Expected bool
	// Cancelled: the booking was called off.
	Cancelled bool

	Name, Email, CustomerID string
}

// Desk writes the mails of one kind of booking.
type Desk struct {
	Deps pluginkit.ServiceDeps
	// Entity is the booking's entity, Noun what a customer calls it.
	Entity, Noun string
	// On reads the company's switch for these mails.
	On func(bookingsettings.Settings) bool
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
	}
}

func (d Desk) stillWanted(ctx context.Context, message string, m mailqueue.Stored) (bool, error) {
	on, _, err := d.settings(ctx)
	if err != nil || !on {
		return false, err
	}
	row, err := d.Deps.CRUD.Get(ctx, d.Entity, m.EntityID)
	if apperr.IsNotFound(err) || (err == nil && row == nil) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	v, err := d.read(ctx, row)
	if err != nil {
		return false, err
	}
	if message == msgCancellation {
		return v.Cancelled && v.Email == m.To, nil
	}
	if !v.Expected || !v.Start.After(d.now(ctx)) || !strings.HasPrefix(m.DedupeKey+":", d.key(message, v)+":") {
		return false, nil
	}
	if v.Email != m.To && message == msgReminder {
		return false, d.readdress(ctx, row, v)
	}
	return v.Email == m.To, nil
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

// settings reports whether this desk's mails go out, and how long before a
// visit its reminder does.
func (d Desk) settings(ctx context.Context) (on bool, reminder time.Duration, err error) {
	if !d.Deps.Mail.Available() {
		return false, 0, nil
	}
	s, err := bookingsettings.Load(ctx, d.Deps.CRUD, tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return false, 0, err
	}
	return d.On(s), time.Duration(s.ReminderHours) * time.Hour, nil
}

// read is the row as a Visit, with the customer record's name and address
// where the booking has none of its own.
func (d Desk) read(ctx context.Context, row map[string]any) (Visit, error) {
	v, err := d.Read(ctx, row)
	if err != nil {
		return v, err
	}
	v.ID = strings.TrimSpace(conv.AsString(row["id"]))
	v.Email = mailqueue.ValidAddress(v.Email)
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
	on, reminder, err := d.settings(ctx)
	if err != nil || !on {
		return err
	}
	v, err := d.read(ctx, row)
	if err != nil {
		return err
	}
	return d.booked(ctx, row, v, reminder)
}

// Updating is for the entity's BeforeUpdate hook, after its checks: row is the
// booking as it will be saved, compared with the stored one.
func (d Desk) Updating(ctx context.Context, id string, row map[string]any) error {
	on, reminder, err := d.settings(ctx)
	if err != nil || !on {
		return err
	}
	stored, err := d.Deps.CRUD.Get(ctx, d.Entity, id)
	if err != nil {
		return err
	}
	before, err := d.read(ctx, stored)
	if err != nil {
		return err
	}
	after, err := d.read(ctx, row)
	if err != nil {
		return err
	}
	after.ID = before.ID
	switch {
	case !before.Expected && after.Expected:
		return d.booked(ctx, row, after, reminder)
	case before.Expected && after.Cancelled:
		return d.cancelled(ctx, row, before, after)
	case before.Expected && !after.Expected:
		return d.Deps.Mail.Cancel(ctx, d.key(msgReminder, before))
	case !after.Expected:
		return nil
	}
	moved := !before.Start.Equal(after.Start) || !before.End.Equal(after.End) || before.Title != after.Title
	switch {
	case moved:
		if err := d.Deps.Mail.Cancel(ctx, d.key(msgReminder, before)); err != nil {
			return err
		}
		if err := d.send(ctx, msgChange, row, after, strconv.FormatInt(d.now(ctx).UnixNano(), 10)); err != nil {
			return err
		}
	case before.Email != after.Email:
		// The address was corrected: whoever reads the new one was not told yet.
		if err := d.send(ctx, msgConfirmation, row, after, after.Email); err != nil {
			return err
		}
	case before.Name == after.Name:
		return nil
	}
	return d.remind(ctx, row, after, reminder)
}

func (d Desk) booked(ctx context.Context, row map[string]any, v Visit, reminder time.Duration) error {
	if !v.Expected {
		return nil
	}
	if err := d.send(ctx, msgConfirmation, row, v, v.Email); err != nil {
		return err
	}
	return d.remind(ctx, row, v, reminder)
}

func (d Desk) cancelled(ctx context.Context, row map[string]any, before, v Visit) error {
	if err := d.Deps.Mail.Cancel(ctx, d.key(msgReminder, before)); err != nil {
		return err
	}
	v.Start, v.End = before.Start, before.End
	return d.send(ctx, msgCancellation, row, v)
}

// send queues a mail about a visit that is still ahead, once per key.
func (d Desk) send(ctx context.Context, message string, row map[string]any, v Visit, extra ...string) error {
	if v.Email == "" || !v.Start.After(d.now(ctx)) {
		return nil
	}
	mail, err := d.write(ctx, message, row, v)
	if err != nil {
		return err
	}
	mail.DedupeKey, mail.ExpiresAt = d.key(message, v, extra...), v.Start
	_, err = d.Deps.Mail.Enqueue(ctx, mail)
	return err
}

func (d Desk) remind(ctx context.Context, row map[string]any, v Visit, before time.Duration) error {
	sendAt := v.Start.Add(-before)
	if before <= 0 || v.Email == "" || sendAt.Before(d.now(ctx).Add(reminderSpacing)) {
		return nil
	}
	mail, err := d.write(ctx, msgReminder, row, v)
	if err != nil {
		return err
	}
	mail.DedupeKey, mail.SendAt, mail.ExpiresAt = d.key(msgReminder, v), sendAt, v.Start
	_, err = d.Deps.Mail.Schedule(ctx, mail)
	return err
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
// where they would go, whether they are switched on, and those written so far.
type Messages struct {
	On       bool                 `json:"on"`
	To       string               `json:"to"`
	Messages []mailqueue.Delivery `json:"messages"`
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
	v, err := d.read(ctx, row)
	if err != nil {
		return nil, err
	}
	on, _, err := d.settings(ctx)
	if err != nil {
		return nil, err
	}
	sent, err := d.Deps.Mail.ForRecord(ctx, d.Entity, id)
	if err != nil {
		return nil, err
	}
	out := &Messages{On: on, To: v.Email, Messages: sent}
	authz := pluginkit.AuthorizationFromRegistry(d.Deps.Registry)
	out.To = plugincaps.ShownCustomerEmail(ctx, authz, out.To)
	for i := range sent {
		sent[i].To = plugincaps.ShownCustomerEmail(ctx, authz, sent[i].To)
	}
	return out, nil
}
