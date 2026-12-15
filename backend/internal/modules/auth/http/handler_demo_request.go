package authhttp

import (
	"context"
	"net/http"
	"net/mail"
	"strings"
	"unicode/utf8"

	"github.com/LinearBits/linear-erp/internal/platform/demorequests"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// DemoRequestSink keeps a demo request until a platform operator follows it up
// (demorequests.Store over platform_demo_requests).
type DemoRequestSink interface {
	Save(ctx context.Context, r demorequests.Request) error
}

// WithDemoRequestSink sets where public-site demo requests are kept.
func (h *AuthHandler) WithDemoRequestSink(sink DemoRequestSink) *AuthHandler {
	h.demoRequests = sink
	return h
}

type demoRequestPayload struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Company string `json:"company"`
	Message string `json:"message"`
	// Website is a field no visitor sees (the form hides it). A script that
	// fills every input fills it too; such a request is acknowledged and dropped.
	Website string `json:"website"`
}

const (
	demoRequestMaxNameLen    = 120
	demoRequestMaxEmailLen   = 254
	demoRequestMaxCompanyLen = 200
	demoRequestMaxMessageLen = 4000
)

func (h *AuthHandler) HandleDemoRequest(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "auth", "demo_request")

	if r.Method != http.MethodPost {
		platformhttp.RespondError(w, r, apperr.BadRequest("POST required"))
		return
	}

	var req demoRequestPayload
	if err := platformhttp.DecodeJSONStrict(r, &req); err != nil {
		platformhttp.RespondError(w, r, apperr.BadRequest("Invalid request body"))
		return
	}

	name := strings.TrimSpace(req.Name)
	email := strings.TrimSpace(req.Email)
	company := strings.TrimSpace(req.Company)
	message := strings.TrimSpace(req.Message)

	if name == "" || email == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("Name and email are required"))
		return
	}
	// Limits are in characters, as the truncation below: counted in bytes, an
	// Arabic text was refused at half the length.
	if utf8.RuneCountInString(name) > demoRequestMaxNameLen || utf8.RuneCountInString(email) > demoRequestMaxEmailLen ||
		utf8.RuneCountInString(company) > demoRequestMaxCompanyLen || utf8.RuneCountInString(message) > demoRequestMaxMessageLen {
		platformhttp.RespondError(w, r, apperr.BadRequest("Field length exceeded"))
		return
	}
	if !isPlainEmailAddress(email) {
		platformhttp.RespondError(w, r, apperr.BadRequest("Invalid email address"))
		return
	}
	if strings.TrimSpace(req.Website) != "" {
		respondDemoRequestReceived(w)
		return
	}

	// The request is stored for the platform operators (Platform -> Dashboard);
	// the visitor is only told it arrived once it has.
	if h.demoRequests == nil {
		platformhttp.RespondError(w, r, apperr.ServiceUnavailable("demo requests are not available; email us instead"))
		return
	}
	if err := h.demoRequests.Save(r.Context(), demorequests.Request{
		Name:    name,
		Email:   email,
		Company: company,
		Message: message,
		Source:  "public_site",
	}); err != nil {
		platformhttp.RespondError(w, r, apperr.Internal("failed to save the demo request", err))
		return
	}

	respondDemoRequestReceived(w)
}

func respondDemoRequestReceived(w http.ResponseWriter) {
	platformhttp.RespondJSON(w, http.StatusAccepted, map[string]any{
		"ok":      true,
		"message": "Demo request received",
	})
}

// isPlainEmailAddress accepts a bare address an operator can reply to:
// "name@shop.example", not "Name <name@shop.example>" and not "name@host".
func isPlainEmailAddress(email string) bool {
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return false
	}
	domain := email[strings.LastIndexByte(email, '@')+1:]
	dot := strings.LastIndexByte(domain, '.')
	return dot > 0 && dot < len(domain)-1
}
