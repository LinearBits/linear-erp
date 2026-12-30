package email

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/LinearBits/linear-bits/shared/egress"
	"github.com/resend/resend-go/v3"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/resilience"
)

// resendSendTimeout bounds one send including its retries; resendAttemptTimeout
// bounds one HTTP call, so a call that hangs leaves time for another.
const (
	resendSendTimeout    = 15 * time.Second
	resendAttemptTimeout = 6 * time.Second
)

type resendStatusKey struct{}

// resendStatusTransport notes the HTTP status of a Resend call for its caller:
// the SDK reports a 5xx as a plain text error that cannot be told from a 4xx.
type resendStatusTransport struct{ base http.RoundTripper }

func (t resendStatusTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.base.RoundTrip(req)
	if status, ok := req.Context().Value(resendStatusKey{}).(*int); ok && resp != nil {
		*status = resp.StatusCode
	}
	return resp, err
}

// sendWithRetry sends one email, repeating a call that failed for a passing
// reason: Resend answered 429 or 5xx, or never answered (connection error,
// timeout). Every attempt carries the same idempotency key, so a call that
// did reach Resend before the connection dropped is not sent twice. A 4xx
// (bad address, unverified sender) is final. SMTP sends retry the same way.
func (s *ResendSender) sendWithRetry(ctx context.Context, request *resend.SendEmailRequest, key string) (*resend.SendEmailResponse, error) {
	if key == "" {
		var err error
		if key, err = newIdempotencyKey(); err != nil {
			return nil, err
		}
	}
	var (
		sent   *resend.SendEmailResponse
		status int
	)
	cfg := resilience.RetryConfig{
		MaxAttempts: 3,
		BaseDelay:   500 * time.Millisecond,
		MaxDelay:    3 * time.Second,
		ShouldRetry: func(error) bool {
			return status == 0 || status == http.StatusTooManyRequests || status >= 500
		},
	}
	err := resilience.Retry(ctx, cfg, func(ctx context.Context) error {
		status = 0
		attemptCtx, cancel := context.WithTimeout(context.WithValue(ctx, resendStatusKey{}, &status), resendAttemptTimeout)
		defer cancel()
		var sendErr error
		sent, sendErr = s.client.Emails.SendWithOptions(attemptCtx, request, &resend.SendEmailOptions{IdempotencyKey: key})
		return sendErr
	})
	if err != nil {
		if status == http.StatusBadRequest || status == http.StatusUnprocessableEntity {
			err = permanent(err)
		}
		return nil, err
	}
	return sent, nil
}

func newIdempotencyKey() (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("idempotency key: %w", err)
	}
	return hex.EncodeToString(raw), nil
}

// ResendSender delivers mail via the Resend HTTP API (https://resend.com/docs).
type ResendSender struct {
	client *resend.Client
	from   string
	apiKey string
}

// NewResendSender creates a sender backed by Resend. apiKey is the re_* API key;
// from must be a verified sender (e.g. onboarding@resend.dev for Resend sandbox).
func NewResendSender(apiKey, from string) *ResendSender {
	return &ResendSender{
		client: resend.NewCustomClient(egress.NewClient(egress.Options{
			Name:      "resend",
			Timeout:   resendSendTimeout,
			Transport: resendStatusTransport{base: http.DefaultTransport},
		}), strings.Trim(strings.TrimSpace(apiKey), "'")),
		from:   from,
		apiKey: strings.TrimSpace(apiKey),
	}
}

func (s *ResendSender) Available() bool {
	return s != nil && s.client != nil && s.apiKey != "" && s.from != ""
}

func (s *ResendSender) Send(ctx context.Context, to, subject, htmlBody string) error {
	ctx = logging.WithOperation(ctx, "email", "SendResend")

	if strings.ContainsAny(to, "\r\n") || strings.ContainsAny(subject, "\r\n") {
		return logging.LogInfraErrorAndReturn(
			ctx, "email.header.injection", "email.resend", "validate",
			fmt.Errorf("invalid CR/LF in email recipient or subject"),
		)
	}
	if !s.Available() {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "email.send.skipped_not_configured",
			slog.String("to", to),
			slog.String("subject", subject),
		)
		return nil
	}
	if _, err := mail.ParseAddress(to); err != nil {
		return logging.LogInfraErrorAndReturn(
			ctx, "email.recipient.invalid", "email.resend", "validate",
			fmt.Errorf("invalid recipient address: %w", err),
		)
	}

	sendCtx, cancel := context.WithTimeout(ctx, resendSendTimeout)
	defer cancel()

	sent, err := s.sendWithRetry(sendCtx, &resend.SendEmailRequest{
		From:    s.from,
		To:      []string{to},
		Subject: subject,
		Html:    htmlBody,
	}, "")
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "email.resend.failed", "email.resend", "send", err)
	}

	logging.InfraEvent(
		ctx, slog.LevelInfo, "email.send.ok",
		slog.String("to", to),
		slog.String("subject", subject),
		slog.String("provider", "resend"),
		slog.String("message_id", sent.Id),
	)
	return nil
}

// SendMessage delivers a full message through Resend and returns the id
// Resend assigned. Unlike Send it reports ErrNotConfigured instead of skipping.
func (s *ResendSender) SendMessage(ctx context.Context, message Message) (string, error) {
	ctx = logging.WithOperation(ctx, "email", "SendMessageResend")
	if err := message.validate(); err != nil {
		return "", logging.LogInfraErrorAndReturn(ctx, "email.message.invalid", "email.resend", "validate", permanent(err))
	}
	if !s.Available() {
		return "", ErrNotConfigured
	}

	request := &resend.SendEmailRequest{
		From:    message.from(s.from),
		To:      message.To,
		Cc:      message.Cc,
		Bcc:     message.Bcc,
		ReplyTo: message.ReplyTo,
		Subject: message.Subject,
		Html:    message.HTML,
		Text:    message.Text,
	}
	for _, attachment := range message.Attachments {
		request.Attachments = append(request.Attachments, &resend.Attachment{
			Filename:    attachment.Filename,
			ContentType: attachment.ContentType,
			Content:     attachment.Content,
		})
	}

	sendCtx, cancel := context.WithTimeout(ctx, resendSendTimeout)
	defer cancel()
	sent, err := s.sendWithRetry(sendCtx, request, message.IdempotencyKey)
	if err != nil {
		return "", logging.LogInfraErrorAndReturn(ctx, "email.resend.failed", "email.resend", "send", err)
	}
	logging.InfraEvent(
		ctx, slog.LevelInfo, "email.send.ok",
		slog.Int("recipients", len(message.recipients())),
		slog.String("provider", "resend"),
		slog.String("message_id", sent.Id),
	)
	return sent.Id, nil
}
