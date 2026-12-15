package email

import "context"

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
