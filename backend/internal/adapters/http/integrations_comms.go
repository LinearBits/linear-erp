package http

import (
	"html"
	"log/slog"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/go-chi/chi/v5/middleware"

	"github.com/LinearBits/linear-erp/internal/pkg/redact"
	"github.com/LinearBits/linear-erp/internal/platform/email"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/sms"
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

	if !h.sms.Available() {
		platformhttp.RespondError(w, r, apperr.NotImplemented("SMS delivery (Twilio not configured)"))
		return
	}
	ictx := logging.WithOperation(r.Context(), "integrations", "sms")
	sid, err := h.sms.Send(r.Context(), to, body)
	if err != nil {
		logging.InfraEvent(
			ictx, slog.LevelError, "integrations.sms.failed",
			slog.String("provider", "twilio"),
			slog.String("external_correlation_id", corrID),
			slog.Int64("duration_ms", time.Since(start).Milliseconds()),
			slog.String("to", redact.Phone(to)),
			logging.ErrorAttr(err),
		)
		if sms.ProblemOf(err) == sms.ProblemPassing {
			platformhttp.RespondError(w, r, apperr.Internal("SMS request failed: upstream unavailable", err))
			return
		}
		platformhttp.RespondError(w, r, apperr.Internal("SMS delivery failed", nil))
		return
	}
	logging.InfraEvent(
		ictx, slog.LevelInfo, "integrations.sms.delivered",
		slog.String("provider", "twilio"),
		slog.String("external_correlation_id", corrID),
		slog.String("twilio_message_sid", sid),
		slog.Int64("duration_ms", time.Since(start).Milliseconds()),
		slog.String("outcome", "sent"),
	)

	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"status": "sent", "sid": sid})
}
