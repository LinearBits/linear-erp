package httpbreaker

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/redact"
	"github.com/LinearBits/linear-erp/internal/platform/safehttp"
)

// The sentinel errors below classify a failed Send; test with errors.Is.
var (
	// ErrBlockedDestination: the URL points at a private, loopback or other
	// internal address, which workflows may not call.
	ErrBlockedDestination = errors.New("destination is not allowed")
	// ErrTimeout: the attempt did not finish inside its time budget.
	ErrTimeout = errors.New("request timed out")
	// ErrCancelled: the run was cancelled while the request was in flight.
	ErrCancelled = errors.New("request cancelled")
	// ErrInvalidRequest: the method, URL or a header cannot form a request the
	// transport would send. Nothing left the process, so the failure is not
	// retried, not counted against the tenant's rate limit and not held
	// against the destination.
	ErrInvalidRequest = errors.New("invalid request")
)

const (
	// excerptLimit is how much of an upstream body an error may quote.
	excerptLimit = 512
	// excerptScan is how much of a body is examined to build the excerpt.
	excerptScan = 4096
	// headerLabelLimit is how much of a header name an error may quote.
	headerLabelLimit = 80
)

// callError carries a message that is safe to store in run history and the
// underlying cause for errors.Is.
type callError struct {
	message string
	cause   error
}

func (e *callError) Error() string { return e.message }
func (e *callError) Unwrap() error { return e.cause }

// NotSent reports whether a failed Send never left the process: the request
// was invalid, the address is not allowed, or the tenant's rate limit or the
// destination's circuit breaker refused it. Any other failure may have
// reached the destination, so a node that sends something must not repeat it.
func NotSent(err error) bool {
	for _, refused := range []error{ErrInvalidRequest, ErrBlockedDestination, ErrRateLimited, ErrCircuitOpen} {
		if errors.Is(err, refused) {
			return true
		}
	}
	return false
}

// newCallError turns a failed attempt into an error that names the method and
// host only. Client errors repeat the full URL, and a URL can embed a token
// (Telegram, Discord interaction webhooks) or carry a key in its query. The
// result is what the node reports and what the circuit breaker logs.
func newCallError(ctx context.Context, r Request, err error, timeout time.Duration) error {
	target := r.Method + " " + HostOf(r.URL)
	switch {
	case errors.Is(err, safehttp.ErrBlockedAddress):
		return &callError{
			message: target + ": destination is not allowed: workflows cannot call private, loopback or internal addresses",
			cause:   ErrBlockedDestination,
		}
	case errors.Is(ctx.Err(), context.Canceled):
		return &callError{message: target + ": request cancelled", cause: ErrCancelled}
	case ctx.Err() != nil:
		return &callError{message: target + ": request timed out: the node ran out of time", cause: ErrTimeout}
	case errors.Is(err, context.DeadlineExceeded):
		return &callError{
			message: fmt.Sprintf("%s: request timed out after %s", target, timeout.Round(time.Millisecond)),
			cause:   ErrTimeout,
		}
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		err = urlErr.Err
	}
	return &callError{message: Scrub(target+": "+err.Error(), r.Secrets...), cause: err}
}

// invalidRequest is the error for a request that cannot be sent as described.
// reason must not quote the URL or a header value.
func invalidRequest(r Request, reason string) error {
	return &callError{
		message: r.Method + " " + HostOf(r.URL) + ": invalid request: " + reason,
		cause:   ErrInvalidRequest,
	}
}

// HostOf returns scheme://host of a URL, the only part of it an error repeats:
// a path or query can carry a credential.
func HostOf(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" {
		return "the destination"
	}
	return parsed.Scheme + "://" + parsed.Host
}

// Excerpt returns at most a few hundred bytes of an upstream body for an error
// message, with credentials removed: the given secret values, and anything the
// run-history redactor recognises (bearer tokens, key=value secrets, JWTs).
func Excerpt(body []byte, secrets ...string) string {
	scanned := body
	if len(scanned) > excerptScan {
		scanned = scanned[:excerptScan]
	}
	text := strings.TrimSpace(strings.ToValidUTF8(string(scanned), ""))
	text = Scrub(redact.String(text), secrets...)
	if len(body) <= excerptScan && len(text) <= excerptLimit {
		return text
	}
	return clip(text, excerptLimit) + "…"
}

// clip cuts text to at most limit bytes without splitting a character.
func clip(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut]
}

// headerLabel is a header name as an error may quote it: short, and without
// anything that reads as a credential, because a header pasted whole into the
// name field carries its value with it.
func headerLabel(name string) string {
	label := redact.String(strings.ToValidUTF8(name, ""))
	if len(label) > headerLabelLimit {
		return clip(label, headerLabelLimit) + "…"
	}
	return label
}

// Scrub replaces every occurrence of the given secret values in text, in plain
// and URL-escaped form.
func Scrub(text string, secrets ...string) string {
	for _, secret := range secrets {
		if secret == "" {
			continue
		}
		for _, form := range []string{secret, url.PathEscape(secret), url.QueryEscape(secret)} {
			text = strings.ReplaceAll(text, form, redact.Placeholder)
		}
	}
	return text
}
