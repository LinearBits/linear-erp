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

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/resilience"
)

const sendTimeout = 10 * time.Second

// Config holds platform-default Twilio credentials (env / config file).
type Config struct {
	AccountSID string
	AuthToken  string
	FromNumber string
}

// ErrNotConfigured is returned by Send when Twilio credentials are not set.
var ErrNotConfigured = errors.New("sms: Twilio is not configured")

// Service sends SMS via Twilio with the platform credentials.
type Service struct {
	cfg    Config
	client *http.Client
	cb     *resilience.CircuitBreaker
}

// NewService constructs an SMS delivery service.
func NewService(cfg Config) *Service {
	return &Service{
		cfg:    cfg,
		client: &http.Client{Timeout: sendTimeout},
		cb:     resilience.NewCircuitBreaker(resilience.CircuitBreakerConfig{Name: "twilio_sms"}),
	}
}

// Available reports whether platform-level Twilio credentials are configured.
func (s *Service) Available() bool {
	return strings.TrimSpace(s.cfg.AccountSID) != "" &&
		strings.TrimSpace(s.cfg.AuthToken) != "" &&
		strings.TrimSpace(s.cfg.FromNumber) != ""
}

// Send delivers an SMS to the given E.164 or local number.
func (s *Service) Send(ctx context.Context, to, body string) error {
	ctx = logging.WithOperation(ctx, "sms", "Send")
	to = strings.TrimSpace(to)
	body = strings.TrimSpace(body)
	if to == "" || body == "" {
		return fmt.Errorf("sms: recipient and body are required")
	}

	if !s.Available() {
		return ErrNotConfigured
	}
	accountSID, authToken, fromNumber := s.cfg.AccountSID, s.cfg.AuthToken, s.cfg.FromNumber

	url := fmt.Sprintf("https://api.twilio.com/2010-04-01/Accounts/%s/Messages.json", neturl.PathEscape(accountSID))
	formValues := neturl.Values{}
	formValues.Set("To", to)
	formValues.Set("From", fromNumber)
	formValues.Set("Body", body)

	reqCtx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, url, strings.NewReader(formValues.Encode()))
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "sms.request.create_failed", "sms.twilio", "create_request", err)
	}
	req.SetBasicAuth(accountSID, authToken)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	const maxTwilioResponseBytes = 64 * 1024
	var resp *http.Response
	cbErr := s.cb.Execute(reqCtx, func(ctx context.Context) error {
		r, e := s.client.Do(req)
		if e != nil {
			if r != nil && r.Body != nil {
				_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, maxTwilioResponseBytes))
				_ = r.Body.Close()
			}
			return e
		}
		if r.StatusCode >= 500 {
			if r.Body != nil {
				_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, maxTwilioResponseBytes))
				_ = r.Body.Close()
			}
			return fmt.Errorf("twilio HTTP %d", r.StatusCode)
		}
		resp = r
		return nil
	})
	if cbErr != nil {
		return logging.LogInfraErrorAndReturn(ctx, "sms.request.failed", "sms.twilio", "execute", cbErr)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxTwilioResponseBytes))
		_ = resp.Body.Close()
	}()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxTwilioResponseBytes))
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "sms.response.read_failed", "sms.twilio", "read_body", err)
	}

	if resp.StatusCode >= 400 {
		errMsg := "SMS delivery failed"
		var result map[string]any
		if json.Unmarshal(raw, &result) == nil {
			if msg, ok := result["message"].(string); ok && msg != "" {
				errMsg = msg
			}
		}
		return logging.LogInfraErrorAndReturn(
			ctx, "sms.provider.error", "sms.twilio", "deliver",
			fmt.Errorf("%s (status %d)", errMsg, resp.StatusCode),
		)
	}

	logging.InfraEvent(
		ctx, slog.LevelInfo, "sms.send.ok",
		slog.String("to", redactPhone(to)),
		slog.Int("http_status", resp.StatusCode),
	)
	return nil
}

func redactPhone(phone string) string {
	phone = strings.TrimSpace(phone)
	if len(phone) <= 4 {
		return "****"
	}
	return "****" + phone[len(phone)-4:]
}
