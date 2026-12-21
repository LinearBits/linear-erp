package email

import (
	"context"
	"errors"
	"fmt"
	"html"
	"strings"
)

// deliverer sends a rendered HTML message to one recipient.
type deliverer interface {
	Available() bool
	Send(ctx context.Context, to, subject, htmlBody string) error
}

// ExternalSendFunc delivers an HTML email via the host Pad mail service when
// ERP-specific SMTP/Resend settings are not separately configured.
type ExternalSendFunc func(ctx context.Context, to, subject, htmlBody string) error

type externalDeliverer struct {
	send ExternalSendFunc
}

func (e externalDeliverer) Available() bool { return e.send != nil }

func (e externalDeliverer) Send(ctx context.Context, to, subject, htmlBody string) error {
	return e.send(ctx, to, subject, htmlBody)
}

// SendMessage adapts simple structured messages (recipients, subject, HTML or
// plain-text body) onto the host mail service so workflow emails work in
// embedded deployments without duplicate SMTP/Resend credentials. Messages that
// require CC, BCC, Reply-To, or attachments fail explicitly instead of silently
// dropping fields.
func (e externalDeliverer) SendMessage(ctx context.Context, message Message) (string, error) {
	if e.send == nil {
		return "", ErrNotConfigured
	}
	if len(message.To) == 0 {
		return "", errors.New("email: at least one recipient is required")
	}
	if len(message.Cc) > 0 || len(message.Bcc) > 0 || len(message.Attachments) > 0 || strings.TrimSpace(message.ReplyTo) != "" {
		return "", errors.New("email: host mail bridge does not support cc, bcc, reply-to, or attachments; configure SMTP or Resend for full email delivery")
	}
	body := message.HTML
	if strings.TrimSpace(body) == "" {
		body = "<pre style=\"font-family:inherit;white-space:pre-wrap\">" + html.EscapeString(message.Text) + "</pre>"
	}
	var errs []error
	for _, recipient := range message.To {
		to := strings.TrimSpace(recipient)
		if to == "" {
			continue
		}
		if err := e.send(ctx, to, message.Subject, body); err != nil {
			errs = append(errs, fmt.Errorf("send via host mail: %w", err))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return "", err
	}
	return "host-mail", nil
}

// NewDeliverer returns Resend HTTP delivery when ResendAPIKey is set, SMTP when
// SMTP Host+From are set, or the host ExternalSendFunc when provided.
func NewDeliverer(cfg Config) deliverer {
	if cfg.ResendAPIKey != "" && cfg.From != "" {
		return NewResendSender(cfg.ResendAPIKey, cfg.From)
	}
	smtpSender := NewSender(cfg)
	if !smtpSender.Available() && cfg.ExternalSendFunc != nil {
		return externalDeliverer{send: cfg.ExternalSendFunc}
	}
	return smtpSender
}
