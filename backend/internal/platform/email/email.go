package email

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/resilience"
)

// maxSMTPDeadline bounds a single Send end-to-end so a hung or slow mail
// server can never block the calling goroutine (e.g. a password-reset request)
// indefinitely. The effective deadline is the sooner of this and any deadline
// already present on the caller's context.
const maxSMTPDeadline = 15 * time.Second

type Config struct {
	Host             string
	Port             int
	User             string
	Pass             string
	From             string
	ResendAPIKey     string
	ExternalSendFunc ExternalSendFunc
	// ExternalMessageFunc is the host's sender for full messages; it is used
	// only together with ExternalSendFunc.
	ExternalMessageFunc ExternalMessageFunc
	// Dial opens the connection to the mail server; nil dials Host directly.
	Dial func(ctx context.Context, network, address string) (net.Conn, error)
}

type Sender struct {
	cfg Config
}

func NewSender(cfg Config) *Sender {
	return &Sender{cfg: cfg}
}

func (s *Sender) Available() bool {
	return s.cfg.Host != "" && s.cfg.From != ""
}

func (s *Sender) Send(ctx context.Context, to, subject, htmlBody string) error {
	ctx = logging.WithOperation(ctx, "email", "Send")

	// Reject CR/LF in header-bound fields to prevent SMTP header injection
	// (extra To:/Bcc: headers, body smuggling) via caller-influenced values
	// such as recipient address, company name, or notification title. This runs
	// unconditionally — even when email is not configured — so a malicious value
	// is never treated as benign.
	if strings.ContainsAny(to, "\r\n") || strings.ContainsAny(subject, "\r\n") {
		return logging.LogInfraErrorAndReturn(
			ctx, "email.header.injection", "email.smtp", "validate",
			fmt.Errorf("invalid CR/LF in email recipient or subject"),
		)
	}

	if !s.Available() {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "email.send.skipped_not_configured",
			slog.Bool("has_recipient", strings.TrimSpace(to) != ""),
			slog.Bool("has_subject", strings.TrimSpace(subject) != ""),
		)
		return nil
	}

	// Require a single, well-formed RFC 5322 recipient before composing the
	// message (also rejects multi-address / disp5d24dcdb-c1c6-593c-8006-d36d4ae684c0name smuggling).
	if _, err := mail.ParseAddress(to); err != nil {
		return logging.LogInfraErrorAndReturn(
			ctx, "email.recipient.invalid", "email.smtp", "validate",
			fmt.Errorf("invalid recipient address: %w", err),
		)
	}

	if _, err := s.deliver(ctx, Message{To: []string{to}, Subject: subject, HTML: htmlBody}); err != nil {
		return err
	}

	logging.InfraEvent(
		ctx, slog.LevelInfo, "email.send.ok",
		slog.String("to", to),
		slog.String("subject", subject),
	)
	return nil
}

// SendMessage delivers a full message (several recipients, cc/bcc, reply-to,
// text and HTML bodies, attachments) and returns its Message-ID. Unlike Send
// it reports ErrNotConfigured instead of skipping.
func (s *Sender) SendMessage(ctx context.Context, message Message) (string, error) {
	ctx = logging.WithOperation(ctx, "email", "SendMessage")
	if err := message.validate(); err != nil {
		return "", logging.LogInfraErrorAndReturn(ctx, "email.message.invalid", "email.smtp", "validate", permanent(err))
	}
	if !s.Available() {
		return "", ErrNotConfigured
	}
	messageID, err := s.deliver(ctx, message)
	if err != nil {
		return "", err
	}
	logging.InfraEvent(
		ctx, slog.LevelInfo, "email.send.ok",
		slog.Int("recipients", len(message.recipients())),
		slog.String("message_id", messageID),
	)
	return messageID, nil
}

// deliver composes the message once and sends it, retrying transient SMTP
// failures. Every attempt carries the same Message-ID.
func (s *Sender) deliver(ctx context.Context, message Message) (string, error) {
	messageID, err := newMessageID(s.cfg.From, message.IdempotencyKey)
	if err != nil {
		return "", logging.LogInfraErrorAndReturn(ctx, "email.compose.failed", "email.smtp", "message_id", err)
	}
	raw, err := message.compose(s.cfg.From, messageID, time.Now())
	if err != nil {
		return "", logging.LogInfraErrorAndReturn(ctx, "email.compose.failed", "email.smtp", "compose", err)
	}
	cfg := resilience.RetryConfig{
		MaxAttempts: 3,
		BaseDelay:   500 * time.Millisecond,
		MaxDelay:    5 * time.Second,
		ShouldRetry: isSMTPTransient,
	}
	recipients := message.recipients()
	err = resilience.Retry(ctx, cfg, func(ctx context.Context) error {
		return s.sendOnce(ctx, recipients, raw)
	})
	if err != nil {
		logging.LogInfraFailure(ctx, "email.send.failed", "email.Sender.Send", "retry_exhausted", err)
		if isSMTPRejection(err) {
			err = permanent(err)
		}
		return "", err
	}
	return messageID, nil
}

func isSMTPTransient(err error) bool {
	if err == nil {
		return false
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return netErr.Timeout()
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	msg := err.Error()
	for _, code := range []string{"421", "450", "451", "452"} {
		if strings.Contains(msg, code) {
			return true
		}
	}
	for _, code := range []string{"550", "551", "552", "553", "554"} {
		if strings.Contains(msg, code) {
			return false
		}
	}
	return false
}

// sendOnce performs one SMTP exchange: the composed message goes to every
// recipient in a single transaction.
func (s *Sender) sendOnce(ctx context.Context, recipients []string, raw []byte) error {
	addr := net.JoinHostPort(s.cfg.Host, strconv.Itoa(s.cfg.Port))

	// Bound the whole exchange. Honor an earlier caller deadline if present,
	// otherwise cap at maxSMTPDeadline.
	deadline := time.Now().Add(maxSMTPDeadline)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	dialCtx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()

	// Use TLS: port 465 = implicit TLS; 587 = STARTTLS after plain connect.
	// net.Dialer.DialContext respects the deadline during the TCP/TLS handshake.
	dial := s.cfg.Dial
	if dial == nil {
		dial = (&net.Dialer{Deadline: deadline}).DialContext
	}
	conn, err := dial(dialCtx, "tcp", addr)
	if err == nil && s.cfg.Port == 465 {
		secure := tls.Client(conn, &tls.Config{ServerName: s.cfg.Host, MinVersion: tls.VersionTLS12})
		if err = secure.HandshakeContext(dialCtx); err != nil {
			conn.Close()
		}
		conn = secure
	}
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "email.dial.failed", "email.smtp", "dial", err)
	}
	// Cap every subsequent read/write (auth, MAIL, RCPT, DATA) so an
	// unresponsive server after connect can't wedge the goroutine either.
	if err := conn.SetDeadline(deadline); err != nil {
		conn.Close()
		return logging.LogInfraErrorAndReturn(ctx, "email.set_deadline.failed", "email.smtp", "set_deadline", err)
	}
	client, err := smtp.NewClient(conn, s.cfg.Host)
	if err != nil {
		conn.Close()
		return logging.LogInfraErrorAndReturn(ctx, "email.client.failed", "email.smtp", "create_client", err)
	}
	defer client.Close()

	// Any port but 465 upgrades with STARTTLS. Mail is never sent in clear
	// text, except to a loopback relay (a local mail catcher in development).
	if s.cfg.Port != 465 {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(&tls.Config{
				ServerName: s.cfg.Host,
				MinVersion: tls.VersionTLS12,
			}); err != nil {
				return logging.LogInfraErrorAndReturn(ctx, "email.starttls.failed", "email.smtp", "starttls", err)
			}
		} else if !isLoopbackHost(s.cfg.Host) {
			return logging.LogInfraErrorAndReturn(ctx, "email.starttls.unavailable", "email.smtp", "starttls",
				fmt.Errorf("smtp server %s: %w", s.cfg.Host, errNoEncryption))
		}
	}

	var auth smtp.Auth
	if s.cfg.User != "" {
		auth = smtp.PlainAuth("", s.cfg.User, s.cfg.Pass, s.cfg.Host)
		if err := client.Auth(auth); err != nil {
			return logging.LogInfraErrorAndReturn(ctx, "email.auth.failed", "email.smtp", "authenticate", err)
		}
	}
	if err := client.Mail(envelopeAddress(s.cfg.From)); err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "email.mail.failed", "email.smtp", "mail_from", err)
	}
	for _, recipient := range recipients {
		if err := client.Rcpt(recipient); err != nil {
			return logging.LogInfraErrorAndReturn(ctx, "email.rcpt.failed", "email.smtp", "rcpt_to", err)
		}
	}
	w, err := client.Data()
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "email.data.failed", "email.smtp", "start_data", err)
	}
	if _, err := w.Write(raw); err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "email.write.failed", "email.smtp", "write_msg", err)
	}
	if err := w.Close(); err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "email.close_data.failed", "email.smtp", "close_data", err)
	}
	return nil
}

// envelopeAddress is the bare address of a From value such as
// "ERP Escape <no-reply@example.com>", as MAIL FROM requires.
func envelopeAddress(from string) string {
	if parsed, err := mail.ParseAddress(from); err == nil {
		return parsed.Address
	}
	return from
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
