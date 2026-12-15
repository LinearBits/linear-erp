// Package captcha verifies Cloudflare Turnstile tokens.
package captcha

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/safehttp"
)

const siteverifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

// Turnstile checks tokens against Cloudflare's siteverify endpoint. The zero
// value (no secret) is disabled: Enabled reports false and Verify passes.
type Turnstile struct {
	siteKey  string
	secret   string
	endpoint string
	client   *http.Client
	expect   Expectations
}

// Expectations are what a solved challenge must report besides success: a
// token solved for another action, or on a site outside Hostnames, is refused.
type Expectations struct {
	// Action is the widget's data-action; empty accepts any. A token that
	// reports no action is accepted either way.
	Action string
	// Hostnames lists where the widget may run: hostnames or origins, with
	// "*.example.com" matching any subdomain; empty accepts any.
	Hostnames []string
}

// NewTurnstile returns a verifier; with an empty secret the CAPTCHA is off.
func NewTurnstile(siteKey, secret string) *Turnstile {
	return &Turnstile{
		siteKey:  strings.TrimSpace(siteKey),
		secret:   strings.TrimSpace(secret),
		endpoint: siteverifyURL,
		client:   safehttp.NewClient(5 * time.Second),
	}
}

// WithExpectations returns t refusing tokens that do not match e.
func (t *Turnstile) WithExpectations(e Expectations) *Turnstile {
	if t == nil {
		return nil
	}
	t.expect = Expectations{Action: strings.TrimSpace(e.Action), Hostnames: normalizeHostnames(e.Hostnames)}
	return t
}

// Action is the widget action tokens must carry ("" when any is accepted).
func (t *Turnstile) Action() string {
	if t == nil {
		return ""
	}
	return t.expect.Action
}

// Enabled reports whether tokens are checked.
func (t *Turnstile) Enabled() bool { return t != nil && t.secret != "" }

// SiteKey is the public key the browser widget renders with.
func (t *Turnstile) SiteKey() string {
	if !t.Enabled() {
		return ""
	}
	return t.siteKey
}

// ErrRequired is returned when a token is missing or rejected. The message
// contains "captcha" so the login page knows to show the challenge.
func ErrRequired() error {
	return apperr.Forbidden("captcha_required: complete the security check and try again")
}

// Verify accepts the token when the CAPTCHA is disabled or Cloudflare confirms
// it. A missing or rejected token is ErrRequired; an unreachable Cloudflare is
// ServiceUnavailable (fail closed).
func (t *Turnstile) Verify(ctx context.Context, token, remoteIP string) error {
	if !t.Enabled() {
		return nil
	}
	token = strings.TrimSpace(token)
	if token == "" || len(token) > 2048 {
		return ErrRequired()
	}
	form := url.Values{"secret": {t.secret}, "response": {token}}
	if remoteIP != "" {
		form.Set("remoteip", remoteIP)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return apperr.Internal("build captcha request", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := t.client.Do(req)
	if err != nil {
		return apperr.ServiceUnavailable("the security check is unavailable; try again shortly")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return apperr.ServiceUnavailable("the security check is unavailable; try again shortly")
	}
	var out struct {
		Success  bool   `json:"success"`
		Hostname string `json:"hostname"`
		Action   string `json:"action"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&out); err != nil {
		return apperr.ServiceUnavailable("the security check is unavailable; try again shortly")
	}
	if !out.Success || !t.matches(out.Hostname, out.Action) {
		return ErrRequired()
	}
	return nil
}
