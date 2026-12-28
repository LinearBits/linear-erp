package httpbreaker

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

const (
	// DefaultTimeout bounds one attempt when the request sets no timeout.
	DefaultTimeout = 30 * time.Second
	// MaxTimeout is the longest a single attempt may be asked to take; the
	// node's own deadline usually ends it sooner.
	MaxTimeout = 2 * time.Minute
	// DefaultAttempts is how often a call is tried when the request does not say.
	DefaultAttempts = 3
	// MaxAttempts is the most attempts a request may ask for.
	MaxAttempts = 5

	// maxRetryWait is the longest pause taken before a retry. A destination
	// that asks for more (Retry-After) gets its answer returned instead.
	maxRetryWait   = 10 * time.Second
	retryBaseDelay = 250 * time.Millisecond
)

// Request describes one outbound call.
type Request struct {
	// Integration names the calling node family, for example "workflow-fetch".
	// It labels the breaker metrics and scopes the tenant's rate limit.
	Integration string
	// Method defaults to GET.
	Method string
	URL    string
	Header http.Header
	Body   []byte
	// Timeout bounds each attempt; zero means DefaultTimeout. An attempt never
	// outlives the context, which carries the node's time budget.
	Timeout time.Duration
	// MaxBytes caps how much of the response body is read; zero means
	// nodes.MaxHTTPResponseBytes. A longer body sets Response.Truncated.
	MaxBytes int64
	// Attempts is the total number of tries; zero means DefaultAttempts and 1
	// disables retries. A 429 is retried for every method, because the
	// destination did not process the request. Transport failures and 502,
	// 503 and 504 are retried only for idempotent methods.
	Attempts int
	// Secrets lists credential values (a token inside the URL, an API key)
	// that must never appear in an error.
	Secrets []string
}

// Response is a fully read outbound response.
type Response struct {
	StatusCode int
	// Status is the status line, such as "404 Not Found".
	Status string
	Header http.Header
	Body   []byte
	// Truncated reports that the body was longer than the request's MaxBytes.
	Truncated bool
	// Attempts is how many times the call was sent.
	Attempts int

	secrets []string
}

// OK reports a 2xx status.
func (r *Response) OK() bool {
	return r.StatusCode >= 200 && r.StatusCode < 300
}

// StatusError describes a response the caller treats as a failure: the status
// line and a short, credential-free excerpt of the body. service names the
// destination for the reader, such as "Discord API".
func (r *Response) StatusError(service string) error {
	excerpt := Excerpt(r.Body, r.secrets...)
	if excerpt == "" {
		return fmt.Errorf("%s returned HTTP %s", service, r.Status)
	}
	return fmt.Errorf("%s returned HTTP %s: %s", service, r.Status, excerpt)
}

// Send performs the request with the default rate limit and breakers.
func Send(ctx context.Context, client *http.Client, r Request) (*Response, error) {
	return defaultGate().send(ctx, client, r, sleepContext)
}

type sleeper func(ctx context.Context, d time.Duration) error

func sleepContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (g *gate) send(ctx context.Context, client *http.Client, r Request, sleep sleeper) (*Response, error) {
	if r.Method == "" {
		r.Method = http.MethodGet
	}
	r.Method = strings.ToUpper(r.Method)
	attempts := min(max(r.Attempts, 0), MaxAttempts)
	if attempts == 0 {
		attempts = DefaultAttempts
	}
	// The attempt's context is the only clock: a copy of the client without
	// its own timeout keeps a short client default from cutting a longer
	// budget the node asked for.
	unbounded := *client
	unbounded.Timeout = 0

	for attempt := 1; ; attempt++ {
		resp, err := g.attempt(ctx, &unbounded, r)
		if resp != nil {
			resp.Attempts = attempt
		}
		wait, retry := retryDelay(r.Method, attempt, resp, err)
		if !retry || attempt >= attempts || !fitsBudget(ctx, wait) {
			return resp, err
		}
		if sleepErr := sleep(ctx, wait); sleepErr != nil {
			return resp, err
		}
	}
}

// attempt sends the request once and reads the response body.
func (g *gate) attempt(ctx context.Context, client *http.Client, r Request) (*Response, error) {
	timeout := attemptTimeout(ctx, r.Timeout)
	attemptCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := newHTTPRequest(attemptCtx, r)
	if err != nil {
		return nil, err
	}
	if len(r.Secrets) > 0 {
		client = keepCredentialsHome(client)
	}
	resp, err := g.call(ctx, client, r, req, timeout)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	limit := r.MaxBytes
	if limit <= 0 {
		limit = nodes.MaxHTTPResponseBytes
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, newCallError(ctx, r, fmt.Errorf("read response body: %w", err), timeout)
	}
	truncated := int64(len(data)) > limit
	if truncated {
		data = data[:limit]
	}
	return &Response{
		StatusCode: resp.StatusCode,
		Status:     statusLine(resp),
		Header:     resp.Header,
		Body:       data,
		Truncated:  truncated,
		secrets:    r.Secrets,
	}, nil
}

// newHTTPRequest builds the request of one attempt. It refuses, as an invalid
// request, everything the transport would itself refuse before contacting the
// destination: a method or URL that does not parse, a scheme other than http
// or https, a missing host, and header names or values that cannot be sent.
// Handing such a request to the transport would have the local refusal
// retried and counted against the destination's breaker.
func newHTTPRequest(ctx context.Context, r Request) (*http.Request, error) {
	var body io.Reader
	if r.Body != nil {
		body = bytes.NewReader(r.Body)
	}
	req, err := http.NewRequestWithContext(ctx, r.Method, r.URL, body)
	if err != nil {
		return nil, invalidRequest(r, "check the method and URL")
	}
	if (req.URL.Scheme != "http" && req.URL.Scheme != "https") || req.URL.Host == "" {
		return nil, invalidRequest(r, "the URL must be an http or https address with a host")
	}
	for name, values := range r.Header {
		if err := ValidateHeader(name, values...); err != nil {
			return nil, invalidRequest(r, err.Error())
		}
		req.Header[http.CanonicalHeaderKey(name)] = values
	}
	return req, nil
}

// ValidateHeader reports why a header cannot be sent: its name is not an HTTP
// token, or one of its values holds a line break or another control
// character. These are the transport's own rules. The error names the header
// and never quotes a value, which may be a credential.
func ValidateHeader(name string, values ...string) error {
	label := headerLabel(name)
	if !isHeaderName(name) {
		return fmt.Errorf("header name %q is not valid: use letters, digits and hyphens only", label)
	}
	for _, value := range values {
		if strings.ContainsFunc(value, isHeaderControl) {
			return fmt.Errorf("the value of header %q contains a line break or another control character", label)
		}
	}
	return nil
}

// isHeaderName reports whether name is an HTTP token (RFC 9110, section 5.6.2).
func isHeaderName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		b := name[i]
		isLetterOrDigit := (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
		if !isLetterOrDigit && !strings.ContainsRune("!#$%&'*+-.^_`|~", rune(b)) {
			return false
		}
	}
	return true
}

// isHeaderControl reports a character a header value may not contain: any
// control character except the horizontal tab.
func isHeaderControl(r rune) bool {
	return (r < ' ' && r != '\t') || r == 0x7f
}

func statusLine(resp *http.Response) string {
	if text := http.StatusText(resp.StatusCode); text != "" {
		return strconv.Itoa(resp.StatusCode) + " " + text
	}
	return strconv.Itoa(resp.StatusCode)
}

// attemptTimeout is the requested (or default) timeout, shortened to what is
// left of the context's deadline.
func attemptTimeout(ctx context.Context, requested time.Duration) time.Duration {
	timeout := requested
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	timeout = min(timeout, MaxTimeout)
	if deadline, ok := ctx.Deadline(); ok {
		timeout = min(timeout, time.Until(deadline))
	}
	return timeout
}

// fitsBudget reports whether a pause of wait still leaves the context time to
// make another attempt.
func fitsBudget(ctx context.Context, wait time.Duration) bool {
	if ctx.Err() != nil {
		return false
	}
	deadline, ok := ctx.Deadline()
	return !ok || time.Until(deadline) > wait
}

// retryDelay decides whether the outcome of an attempt is worth another try
// and how long to pause first.
func retryDelay(method string, attempt int, resp *Response, err error) (time.Duration, bool) {
	if err != nil {
		if !isIdempotent(method) || !isTransient(err) {
			return 0, false
		}
		return backoff(attempt), true
	}
	switch resp.StatusCode {
	case http.StatusTooManyRequests:
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		if !isIdempotent(method) {
			return 0, false
		}
	default:
		return 0, false
	}
	wait, asked := retryAfter(resp.Header.Get("Retry-After"), time.Now())
	if !asked {
		return backoff(attempt), true
	}
	return wait, wait <= maxRetryWait
}

func isIdempotent(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodPut, http.MethodDelete:
		return true
	}
	return false
}

// isTransient reports a failure another attempt may not repeat. A refusal by
// the breaker, the rate limit or the address policy is final, and so is the
// caller's own context ending.
func isTransient(err error) bool {
	for _, final := range []error{ErrCircuitOpen, ErrRateLimited, ErrBlockedDestination, ErrCancelled, ErrInvalidRequest} {
		if errors.Is(err, final) {
			return false
		}
	}
	return true
}

// backoff doubles from retryBaseDelay and is jittered between half and all of
// the step so concurrent runs do not retry in lockstep.
func backoff(attempt int) time.Duration {
	step := retryBaseDelay << (attempt - 1)
	//nolint:gosec // G404: non-security retry jitter.
	return step/2 + rand.N(step/2+1)
}

// retryAfter parses a Retry-After header: delay seconds or an HTTP date.
func retryAfter(value string, now time.Time) (time.Duration, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}
	if seconds, err := strconv.ParseFloat(value, 64); err == nil {
		if seconds < 0 || math.IsNaN(seconds) {
			return 0, false
		}
		// Converting a float past the int64 range is implementation-defined:
		// on amd64 it turns negative and would slip under maxRetryWait.
		if nanos := seconds * float64(time.Second); nanos < float64(math.MaxInt64) {
			return time.Duration(nanos), true
		}
		return time.Duration(math.MaxInt64), true
	}
	if at, err := http.ParseTime(value); err == nil {
		return max(at.Sub(now), 0), true
	}
	return 0, false
}
