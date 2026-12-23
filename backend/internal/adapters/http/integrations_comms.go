package http

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/mail"
	neturl "net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5/middleware"

	"github.com/LinearBits/linear-erp/internal/pkg/redact"
	"github.com/LinearBits/linear-erp/internal/platform/email"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func (h *IntegrationsHandler) handleSendEmail(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	logging.SetRequestLogTarget(r.Context(), "integration", "send_email")
	var payload map[string]any
	if err := platformhttp.DecodeJSONObject(r, &payload); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}

	to, _ := payload["to"].(string)
	subject, _ := payload["subject"].(string)
	body, _ := payload["body"].(string)
	htmlBody, _ := payload["html"].(string)

	if strings.TrimSpace(to) == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("to is required"))
		return
	}
	if strings.TrimSpace(subject) == "" && strings.TrimSpace(body) == "" && strings.TrimSpace(htmlBody) == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("subject or body is required"))
		return
	}
	if strings.ContainsAny(to, "\r\n") || strings.ContainsAny(subject, "\r\n") {
		platformhttp.RespondError(w, r, apperr.BadRequest("to and subject must not contain line breaks"))
		return
	}
	addrParsed, err := mail.ParseAddress(to)
	if err != nil {
		platformhttp.RespondError(w, r, apperr.BadRequest("to must be a valid email address"))
		return
	}
	to = addrParsed.Address

	corrID := middleware.GetReqID(r.Context())
	if v, ok := payload["correlation_id"].(string); ok && strings.TrimSpace(v) != "" {
		corrID = strings.TrimSpace(v)
	}

	// Delivery goes through the shared email service (Resend, or SMTP with
	// enforced TLS), never a second SMTP client here.
	if h.emailSvc == nil || !h.emailSvc.Available() {
		platformhttp.RespondError(w, r, apperr.NotImplemented("Email delivery is not configured"))
		return
	}
	deliveryBody := htmlBody
	if deliveryBody == "" {
		deliveryBody = strings.ReplaceAll(html.EscapeString(body), "\n", "<br>")
	}
	ictx := logging.WithOperation(r.Context(), "integrations", "email")
	if err := h.emailSvc.SendRaw(r.Context(), to, subject, deliveryBody); err != nil {
		logging.InfraEvent(
			ictx, slog.LevelError, "integrations.email.send_failed",
			slog.String("external_correlation_id", corrID),
			slog.Int64("duration_ms", time.Since(start).Milliseconds()),
			slog.String("to", redact.Email(to)),
			logging.ErrorAttr(err),
		)
		platformhttp.RespondError(w, r, email.DeliveryFailed(err))
		return
	}
	logging.InfraEvent(
		ictx, slog.LevelInfo, "integrations.email.delivered",
		slog.String("external_correlation_id", corrID),
		slog.Int64("duration_ms", time.Since(start).Milliseconds()),
		slog.Int("http_status", http.StatusOK),
		slog.String("outcome", "sent"),
	)
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"status": "sent", "to": to})
}

func (h *IntegrationsHandler) handleSendSMS(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	logging.SetRequestLogTarget(r.Context(), "integration", "send_sms")
	var payload map[string]any
	if err := platformhttp.DecodeJSONObject(r, &payload); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	to, _ := payload["to"].(string)
	body, _ := payload["body"].(string)

	if strings.TrimSpace(to) == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("to is required"))
		return
	}
	if strings.TrimSpace(body) == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("body is required"))
		return
	}

	corrID := middleware.GetReqID(r.Context())
	if v, ok := payload["correlation_id"].(string); ok && strings.TrimSpace(v) != "" {
		corrID = strings.TrimSpace(v)
	}

	accountSID := strings.TrimSpace(h.cfg.TwilioAccountSID)
	authToken := strings.TrimSpace(h.cfg.TwilioAuthToken)
	fromNumber := strings.TrimSpace(h.cfg.TwilioFromNumber)
	if accountSID == "" || authToken == "" || fromNumber == "" {
		platformhttp.RespondError(w, r, apperr.NotImplemented("SMS delivery (Twilio not configured)"))
		return
	}

	url := fmt.Sprintf("https://api.twilio.com/2010-04-01/Accounts/%s/Messages.json", neturl.PathEscape(accountSID))
	formValues := neturl.Values{}
	formValues.Set("To", to)
	formValues.Set("From", fromNumber)
	formValues.Set("Body", body)
	formData := formValues.Encode()

	reqCtx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, "POST", url, strings.NewReader(formData))
	if err != nil {
		platformhttp.RespondError(w, r, apperr.Internal("failed to create SMS request", err))
		return
	}
	req.SetBasicAuth(accountSID, authToken)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	client := h.twilioClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	const maxTwilioResponseBytes = 64 << 10
	var resp *http.Response
	cbErr := h.twilioCB.Execute(reqCtx, func(ctx context.Context) error {
		r, e := client.Do(req)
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
		ictx := logging.WithOperation(r.Context(), "integrations", "sms")
		logging.InfraEvent(
			ictx, slog.LevelError, "integrations.sms.request_failed",
			slog.String("provider", "twilio"),
			slog.String("external_correlation_id", corrID),
			slog.Int64("duration_ms", time.Since(start).Milliseconds()),
			slog.String("to", redact.Phone(to)),
			logging.ErrorAttr(cbErr),
		)
		platformhttp.RespondError(w, r, apperr.Internal("SMS request failed: upstream unavailable", cbErr))
		return
	}
	defer func() {
		if resp != nil && resp.Body != nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxTwilioResponseBytes))
			_ = resp.Body.Close()
		}
	}()

	var result map[string]any
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxTwilioResponseBytes)).Decode(&result); err != nil {
		platformhttp.RespondError(w, r, apperr.Internal("failed to parse SMS response", err))
		return
	}

	if resp.StatusCode >= 400 {
		errMsg := "SMS delivery failed"
		if msg, ok := result["message"].(string); ok {
			errMsg = msg
		}
		ictx := logging.WithOperation(r.Context(), "integrations", "sms")
		logging.InfraEvent(
			ictx, slog.LevelWarn, "integrations.sms.provider_error",
			slog.String("provider", "twilio"),
			slog.String("external_correlation_id", corrID),
			slog.Int("http_status", resp.StatusCode),
			slog.Int64("duration_ms", time.Since(start).Milliseconds()),
			slog.String("outcome", "error"),
		)
		logging.InfraEvent(ictx, slog.LevelError, "integrations.sms.provider_details",
			slog.Int("twilio_status", resp.StatusCode),
			slog.String("twilio_message", errMsg),
		)
		platformhttp.RespondError(
			w,
			r,
			apperr.Internal("SMS delivery failed", nil),
		)
		return
	}

	sid, _ := result["sid"].(string)
	ictx := logging.WithOperation(r.Context(), "integrations", "sms")
	logging.InfraEvent(
		ictx, slog.LevelInfo, "integrations.sms.delivered",
		slog.String("provider", "twilio"),
		slog.String("external_correlation_id", corrID),
		slog.String("twilio_message_sid", sid),
		slog.Int("http_status", resp.StatusCode),
		slog.Int64("duration_ms", time.Since(start).Milliseconds()),
		slog.String("outcome", "sent"),
	)

	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"status": "sent", "sid": result["sid"]})
}
