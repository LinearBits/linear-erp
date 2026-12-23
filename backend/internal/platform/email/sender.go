package email

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// maxSendTimeout caps how long an SMTP send may block. A hung mail server must never
// hold a request goroutine open indefinitely, so every Send is run under a deadline that
// is the min of the caller's existing deadline and this maximum. Sender.Send (email.go)
// reads this deadline from ctx to bound the dial/connection so a wedged TCP handshake or
// SMTP exchange cannot block forever.
const maxSendTimeout = 10 * time.Second

// withSendTimeout returns a child context whose deadline is the min of the caller's
// deadline (if any) and maxSendTimeout, plus its cancel func. Callers must defer cancel.
func withSendTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	deadline := time.Now().Add(maxSendTimeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		// Caller already has a tighter deadline; preserve it.
		return context.WithCancel(ctx)
	}
	return context.WithDeadline(ctx, deadline)
}

// Service combines template rendering with email delivery. Use this as the
// single entry-point for sending templated emails from anywhere in the app,
// avoiding duplicated SMTP logic.
type Service struct {
	sender   deliverer
	renderer *Renderer
	company  OwnServers

	allowance Allowance
	reserved  []reservedName
}

// OwnServers finds the mail server a company sends through instead of the
// installation's shared address.
type OwnServers interface {
	// Own returns the server of the company in ctx, nil when it has none.
	Own(ctx context.Context) (*Sender, error)
	// Sent is told how a mail through it went.
	Sent(ctx context.Context, err error)
}

// ErrNoOwnServer is returned for mail to many people of a company that has no
// mail server of its own.
var ErrNoOwnServer = errors.New("mail to many people needs the company's own mail server")

// WithOwnServers makes companies send through their own mail server where
// they have one. It is called once, before anything is sent.
func (s *Service) WithOwnServers(company OwnServers) *Service {
	s.company = company
	return s
}

func (s *Service) own(ctx context.Context) (*Sender, error) {
	if s.company == nil {
		return nil, nil //nolint:nilnil // No server of its own is an answer.
	}
	return s.company.Own(ctx)
}

// throughOwn sends message through the company's own server; used is false when
// it has none.
func (s *Service) throughOwn(ctx context.Context, message Message) (messageID string, used bool, err error) {
	own, err := s.own(ctx)
	if err != nil || own == nil {
		return "", false, err
	}
	sendCtx, cancel := withSendTimeout(ctx)
	defer cancel()
	messageID, err = own.SendMessage(sendCtx, message)
	if err == nil || ctx.Err() == nil {
		s.company.Sent(context.WithoutCancel(ctx), err)
	}
	return messageID, true, err
}

// NewService creates an email Service that uses the given deliverer for outbound
// mail and a freshly-initialised Renderer for templates.
func NewService(sender deliverer) *Service {
	return &Service{
		sender:   sender,
		renderer: NewRenderer(),
	}
}

// SendTemplate renders the named template with data and sends the result to
// the specified recipient. subject is the email subject line.
func (s *Service) SendTemplate(ctx context.Context, to, subject, templateName string, data any) error {
	html, err := s.renderer.Render(templateName, data)
	if err != nil {
		return err
	}
	ctx, cancel := withSendTimeout(ctx)
	defer cancel()
	return s.sender.Send(ctx, to, subject, html)
}

// SendInvitation sends an invitation email.
func (s *Service) SendInvitation(ctx context.Context, to string, data InvitationData) error {
	subject := "Join " + data.CompanyName + " on " + ProductName
	return s.SendTemplate(ctx, to, subject, TemplateInvitation, data)
}

// SendPasswordReset sends a password-reset email.
func (s *Service) SendPasswordReset(ctx context.Context, to string, data PasswordResetData) error {
	return s.SendTemplate(ctx, to, "Reset your "+ProductName+" password", TemplatePasswordReset, data)
}

// SendNotification sends a generic notification email.
func (s *Service) SendNotification(ctx context.Context, to string, data NotificationData) error {
	return s.SendTemplate(ctx, to, data.Title, TemplateNotification, data)
}

// SendWelcome sends a welcome email.
func (s *Service) SendWelcome(ctx context.Context, to string, data WelcomeData) error {
	subject := "Welcome to " + data.CompanyName
	return s.SendTemplate(ctx, to, subject, TemplateWelcome, data)
}

// Available returns true if outbound email delivery is configured.
func (s *Service) Available() bool {
	return s.sender.Available()
}

// Renderer returns the underlying Renderer for callers that need to render
// templates without immediately sending them (e.g. preview endpoints).
func (s *Service) Renderer() *Renderer {
	return s.renderer
}

// SendRaw sends a pre-rendered HTML email without template processing.
func (s *Service) SendRaw(ctx context.Context, to, subject, htmlBody string) error {
	if _, used, err := s.throughOwn(ctx, Message{To: []string{to}, Subject: subject, HTML: htmlBody}); used || err != nil {
		return err
	}
	if !s.Available() {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "email.send_raw.skipped_not_configured",
			slog.Bool("has_recipient", strings.TrimSpace(to) != ""),
			slog.Bool("has_subject", strings.TrimSpace(subject) != ""),
		)
		return nil
	}
	return s.throughShared(ctx, Message{To: []string{to}}, func() error {
		ctx, cancel := withSendTimeout(ctx)
		defer cancel()
		return s.sender.Send(ctx, to, subject, htmlBody)
	})
}

// SendMessage sends a full message (several recipients, cc/bcc, reply-to, text
// and HTML bodies, attachments) and returns the provider's message id. It
// returns ErrNotConfigured when no delivery backend is configured, so a caller
// can tell "sent" from "skipped".
func (s *Service) SendMessage(ctx context.Context, message Message) (messageID string, err error) {
	if id, used, err := s.throughOwn(ctx, message); used || err != nil {
		return id, err
	}
	if message.UnsubscribeURL != "" {
		return "", ErrNoOwnServer
	}
	if !s.Available() {
		return "", ErrNotConfigured
	}
	sender, ok := s.sender.(messageDeliverer)
	if !ok {
		return "", errors.New("email: the configured deliverer cannot send structured messages")
	}
	err = s.throughShared(ctx, message, func() (err error) {
		ctx, cancel := withSendTimeout(ctx)
		defer cancel()
		messageID, err = sender.SendMessage(ctx, message)
		return err
	})
	return messageID, err
}

// SendAsCompany sends an HTML email, with its files, to one recipient in the
// name of the company in FromName, whose mail address answers go to. Where the
// host's mail cannot carry a full message it goes without those.
func (s *Service) SendAsCompany(ctx context.Context, message Message) error {
	if _, used, err := s.throughOwn(ctx, message); used || err != nil {
		return err
	}
	_, whole := s.sender.(messageDeliverer)
	if external, ok := s.sender.(externalDeliverer); ok {
		whole = external.sendMessage != nil
	}
	if !whole && len(message.To) == 1 {
		if err := s.checkName(message.FromName); err != nil {
			return err
		}
		return s.SendRaw(ctx, message.To[0], message.Subject, message.HTML)
	}
	_, err := s.SendMessage(ctx, message)
	return err
}
