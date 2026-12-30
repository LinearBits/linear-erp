// Package sms sends text messages through Twilio and checks what Twilio sends
// back. Every caller uses the one Client: a company's own account for the
// texts to its customers (companytext, textqueue), and the installation's
// account for the integrations endpoint.
package sms

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	neturl "net/url"
	"strings"
	"time"

	"github.com/LinearBits/linear-bits/shared/egress"

	"github.com/LinearBits/linear-erp/internal/pkg/redact"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/resilience"
)

const (
	sendTimeout      = 10 * time.Second
	maxResponseBytes = 64 << 10
	apiBase          = "https://api.twilio.com/2010-04-01/Accounts/"
)

// Doer sends a request out of the server; pluginkit.EgressPort is one.
type Doer interface {
	Do(ctx context.Context, req *http.Request) (*http.Response, error)
}

type plainDoer struct{ client *http.Client }

func (d plainDoer) Do(ctx context.Context, req *http.Request) (*http.Response, error) {
	return d.client.Do(req.WithContext(ctx))
}

// Account is a Twilio account and what its texts come from.
type Account struct {
	SID   string
	Token string
	// Sender is a phone number, "+15550103000", or the SID of a messaging
	// service, "MG…".
	Sender string
}

// Complete reports whether the account has all it needs to send.
func (a Account) Complete() bool {
	return strings.TrimSpace(a.SID) != "" && strings.TrimSpace(a.Token) != "" && strings.TrimSpace(a.Sender) != ""
}

// Client talks to Twilio.
type Client struct {
	egress Doer
	cb     *resilience.CircuitBreaker
}

var defaultSMSHTTPClient = egress.NewClient(egress.Options{Name: "twilio_sms", Timeout: sendTimeout})

// NewClient returns a client that sends through egress; nil uses a shared
// pooled egress client with a timeout.
func NewClient(egress Doer) *Client {
	if egress == nil {
		egress = plainDoer{client: defaultSMSHTTPClient}
	}
	return &Client{egress: egress, cb: resilience.NewCircuitBreaker(resilience.CircuitBreakerConfig{Name: "twilio_sms"})}
}

// errUnreachable keeps a failing Twilio from being asked again and again. A
// refusal is an answer and does not count.
type errUnreachable struct{ err error }

func (e errUnreachable) Error() string { return e.err.Error() }
func (e errUnreachable) Unwrap() error { return e.err }

// Send hands one text to Twilio and returns its message SID. to is in E.164.
// A refusal is an *Error.
func (c *Client) Send(ctx context.Context, a Account, to, body string) (string, error) {
	ctx = logging.WithOperation(ctx, "sms", "Send")
	to, body = strings.TrimSpace(to), strings.TrimSpace(body)
	if to == "" || body == "" {
		return "", errors.New("sms: recipient and body are required")
	}
	if !a.Complete() {
		return "", ErrNotConfigured
	}
	form := neturl.Values{}
	form.Set("To", to)
	form.Set("Body", body)
	if sender := strings.TrimSpace(a.Sender); strings.HasPrefix(sender, "MG") {
		form.Set("MessagingServiceSid", sender)
	} else {
		form.Set("From", sender)
	}
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()

	var (
		sid     string
		refusal *Error
	)
	err := c.cb.Execute(ctx, func(ctx context.Context) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost,
			apiBase+neturl.PathEscape(strings.TrimSpace(a.SID))+"/Messages.json", strings.NewReader(form.Encode()))
		if err != nil {
			return err
		}
		req.SetBasicAuth(strings.TrimSpace(a.SID), strings.TrimSpace(a.Token))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		resp, err := c.egress.Do(ctx, req)
		if err != nil {
			return errUnreachable{err}
		}
		defer func() {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseBytes))
			_ = resp.Body.Close()
		}()
		raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
		if err != nil {
			return errUnreachable{err}
		}
		var answer struct {
			SID     string `json:"sid"`
			Code    int    `json:"code"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal(raw, &answer)
		switch {
		case resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests:
			return errUnreachable{&Error{Status: resp.StatusCode, Code: answer.Code, Message: answer.Message}}
		case resp.StatusCode >= 400:
			refusal = &Error{Status: resp.StatusCode, Code: answer.Code, Message: answer.Message}
		default:
			sid = answer.SID
		}
		return nil
	})
	switch {
	case err != nil:
		var unreachable errUnreachable
		if errors.As(err, &unreachable) {
			err = unreachable.err
		}
		return "", logging.LogInfraErrorAndReturn(ctx, "sms.request.failed", "sms.twilio", "execute", err)
	case refusal != nil:
		logging.InfraEvent(ctx, slog.LevelWarn, "sms.provider.refused",
			slog.String("to", redact.Phone(to)), slog.Int("http_status", refusal.Status), slog.Int("twilio_code", refusal.Code))
		return "", refusal
	}
	logging.InfraEvent(ctx, slog.LevelInfo, "sms.send.ok", slog.String("to", redact.Phone(to)), slog.String("twilio_message_sid", sid))
	return sid, nil
}

// Config holds the installation's own Twilio account (TWILIO_* settings).
type Config struct {
	AccountSID string
	AuthToken  string
	FromNumber string
}

// ErrNotConfigured is returned by Send when Twilio credentials are not set.
var ErrNotConfigured = errors.New("sms: Twilio is not configured")

// Service sends with the installation's account. No customer message uses it:
// those leave from each company's own account.
type Service struct {
	account Account
	client  *Client
}

// NewService returns the installation's sender over egress; nil is a plain
// HTTP client.
func NewService(cfg Config, egress Doer) *Service {
	return &Service{
		account: Account{SID: cfg.AccountSID, Token: cfg.AuthToken, Sender: cfg.FromNumber},
		client:  NewClient(egress),
	}
}

// Available reports whether the installation has a Twilio account.
func (s *Service) Available() bool { return s != nil && s.account.Complete() }

// Send delivers one text and returns Twilio's message SID.
func (s *Service) Send(ctx context.Context, to, body string) (string, error) {
	if !s.Available() {
		if strings.TrimSpace(to) == "" || strings.TrimSpace(body) == "" {
			return "", fmt.Errorf("sms: recipient and body are required")
		}
		return "", ErrNotConfigured
	}
	return s.client.Send(ctx, s.account, to, body)
}
