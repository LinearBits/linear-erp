package httpbreaker

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/safehttp"
)

// noSleep records the pauses Send asked for without waiting.
type noSleep struct{ waits []time.Duration }

func (s *noSleep) sleep(_ context.Context, d time.Duration) error {
	s.waits = append(s.waits, d)
	return nil
}

// scriptedServer answers each request with the next scripted reply; the last
// reply repeats.
type reply struct {
	status     int
	retryAfter string
	body       string
}

func scriptedServer(t *testing.T, replies ...reply) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n := int(hits.Add(1)) - 1
		r := replies[min(n, len(replies)-1)]
		if r.retryAfter != "" {
			w.Header().Set("Retry-After", r.retryAfter)
		}
		w.WriteHeader(r.status)
		_, _ = w.Write([]byte(r.body))
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func TestSendRetries(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		replies    []reply
		attempts   int
		wantStatus int
		wantHits   int64
		wantWaits  []time.Duration
	}{
		{
			name: "a 429 is retried for a POST and honours Retry-After", method: http.MethodPost,
			replies:    []reply{{status: 429, retryAfter: "2"}, {status: 200}},
			wantStatus: 200, wantHits: 2, wantWaits: []time.Duration{2 * time.Second},
		},
		{
			name: "a 503 is not retried for a POST", method: http.MethodPost,
			replies:    []reply{{status: 503}, {status: 200}},
			wantStatus: 503, wantHits: 1,
		},
		{
			name: "a 503 is retried for a GET", method: http.MethodGet,
			replies:    []reply{{status: 503, retryAfter: "1"}, {status: 200}},
			wantStatus: 200, wantHits: 2, wantWaits: []time.Duration{time.Second},
		},
		{
			name: "a Retry-After longer than the cap returns the 429", method: http.MethodPost,
			replies:    []reply{{status: 429, retryAfter: "3600"}, {status: 200}},
			wantStatus: 429, wantHits: 1,
		},
		{
			name: "retries stop at the attempt limit", method: http.MethodGet,
			replies:    []reply{{status: 503, retryAfter: "0"}},
			wantStatus: 503, wantHits: DefaultAttempts, wantWaits: []time.Duration{0, 0},
		},
		{
			name: "one attempt disables retries", method: http.MethodGet, attempts: 1,
			replies:    []reply{{status: 503}, {status: 200}},
			wantStatus: 503, wantHits: 1,
		},
		{
			name: "a 404 is an answer, not a failure to retry", method: http.MethodGet,
			replies:    []reply{{status: 404}, {status: 200}},
			wantStatus: 404, wantHits: 1,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv, hits := scriptedServer(t, tc.replies...)
			pauses := &noSleep{}
			resp, err := newTestGate(t, rateLimit).send(tenantContext("t"), srv.Client(), Request{
				Integration: "workflow-test", Method: tc.method, URL: srv.URL, Attempts: tc.attempts,
			}, pauses.sleep)
			if err != nil {
				t.Fatalf("Send: %v", err)
			}
			if resp.StatusCode != tc.wantStatus || hits.Load() != tc.wantHits {
				t.Fatalf("status=%d hits=%d, want status=%d hits=%d", resp.StatusCode, hits.Load(), tc.wantStatus, tc.wantHits)
			}
			if resp.Attempts != int(tc.wantHits) {
				t.Fatalf("Attempts = %d, want %d", resp.Attempts, tc.wantHits)
			}
			if len(pauses.waits) != len(tc.wantWaits) {
				t.Fatalf("pauses = %v, want %v", pauses.waits, tc.wantWaits)
			}
			for i, want := range tc.wantWaits {
				if pauses.waits[i] != want {
					t.Fatalf("pause %d = %s, want %s", i+1, pauses.waits[i], want)
				}
			}
		})
	}
}

func TestSendRetriesTransportFailuresOnlyForIdempotentMethods(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	target := srv.URL
	client := srv.Client()
	srv.Close() // nothing listens any more: every attempt is a transport failure

	for method, wantPauses := range map[string]int{http.MethodGet: DefaultAttempts - 1, http.MethodPost: 0} {
		pauses := &noSleep{}
		_, err := newTestGate(t, rateLimit).send(tenantContext("t"), client, Request{
			Integration: "workflow-test", Method: method, URL: target,
		}, pauses.sleep)
		if err == nil {
			t.Fatalf("%s to a closed port: expected an error", method)
		}
		if len(pauses.waits) != wantPauses {
			t.Fatalf("%s: %d retries, want %d", method, len(pauses.waits), wantPauses)
		}
	}
}

func TestSendCapsTheResponseBody(t *testing.T) {
	srv, _ := scriptedServer(t, reply{status: 200, body: strings.Repeat("x", 100)})
	g := newTestGate(t, rateLimit)

	resp, err := g.send(tenantContext("t"), srv.Client(), Request{Integration: "workflow-test", URL: srv.URL, MaxBytes: 10}, sleepContext)
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if len(resp.Body) != 10 || !resp.Truncated {
		t.Fatalf("len=%d truncated=%v, want 10 bytes and the truncated flag", len(resp.Body), resp.Truncated)
	}

	resp, err = g.send(tenantContext("t"), srv.Client(), Request{Integration: "workflow-test", URL: srv.URL, MaxBytes: 100}, sleepContext)
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if len(resp.Body) != 100 || resp.Truncated {
		t.Fatalf("len=%d truncated=%v, want the whole body and no flag", len(resp.Body), resp.Truncated)
	}
}

func TestSendErrorsNeverRepeatTheURLPathOrSecrets(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	target := srv.URL + "/bot-SECRET-TOKEN/send?api_key=QUERY-SECRET"
	client := srv.Client()
	srv.Close()

	_, err := newTestGate(t, rateLimit).send(tenantContext("t"), client, Request{
		Integration: "workflow-test", Method: http.MethodPost, URL: target, Secrets: []string{"SECRET-TOKEN"},
	}, sleepContext)
	if err == nil {
		t.Fatal("expected a transport error")
	}
	for _, leaked := range []string{"SECRET-TOKEN", "QUERY-SECRET", "/send"} {
		if strings.Contains(err.Error(), leaked) {
			t.Fatalf("error repeats %q: %s", leaked, err)
		}
	}
	if !strings.HasPrefix(err.Error(), "POST "+srv.URL+": ") {
		t.Fatalf("error should name the method and host: %s", err)
	}
}

func TestSendClassifiesFailures(t *testing.T) {
	t.Run("attempt timeout", func(t *testing.T) {
		release := make(chan struct{})
		srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			select {
			case <-release:
			case <-r.Context().Done():
			}
		}))
		defer srv.Close()
		defer close(release)

		g := newTestGate(t, rateLimit)
		var err error
		for i := 0; i < maxFailures; i++ {
			_, err = g.send(tenantContext("t"), srv.Client(), Request{
				Integration: "workflow-test", Method: http.MethodPost, URL: srv.URL, Timeout: 15 * time.Millisecond,
			}, sleepContext)
			if !errors.Is(err, ErrTimeout) {
				t.Fatalf("call %d: err = %v, want ErrTimeout", i+1, err)
			}
		}
		if !strings.Contains(err.Error(), "timed out after 15ms") {
			t.Fatalf("timeout error should state the budget: %s", err)
		}
		_, err = g.send(tenantContext("t"), srv.Client(), Request{
			Integration: "workflow-test", Method: http.MethodPost, URL: srv.URL, Timeout: 15 * time.Millisecond,
		}, sleepContext)
		if !errors.Is(err, ErrCircuitOpen) {
			t.Fatalf("a destination that keeps timing out must open its breaker: %v", err)
		}
	})

	t.Run("cancelled run", func(t *testing.T) {
		srv, _ := scriptedServer(t, reply{status: 200})
		ctx, cancel := context.WithCancel(tenantContext("t"))
		cancel()
		_, err := newTestGate(t, rateLimit).send(ctx, srv.Client(), Request{Integration: "workflow-test", URL: srv.URL}, sleepContext)
		if !errors.Is(err, ErrCancelled) {
			t.Fatalf("err = %v, want ErrCancelled", err)
		}
	})

	t.Run("private address", func(t *testing.T) {
		t.Setenv("ALLOW_PRIVATE_IPS", "")
		pauses := &noSleep{}
		_, err := newTestGate(t, rateLimit).send(tenantContext("t"), safehttp.NewClient(time.Second), Request{
			Integration: "workflow-test", URL: "http://127.0.0.1:9/admin",
		}, pauses.sleep)
		if !errors.Is(err, ErrBlockedDestination) {
			t.Fatalf("err = %v, want ErrBlockedDestination", err)
		}
		if len(pauses.waits) != 0 {
			t.Fatal("a policy refusal must not be retried")
		}
	})

	t.Run("invalid URL", func(t *testing.T) {
		_, err := newTestGate(t, rateLimit).send(tenantContext("t"), http.DefaultClient, Request{
			Integration: "workflow-test", URL: "http://exa mple.com/secret-path",
		}, sleepContext)
		if !errors.Is(err, ErrInvalidRequest) || strings.Contains(err.Error(), "secret-path") {
			t.Fatalf("err = %v, want ErrInvalidRequest without the URL", err)
		}
	})
}

// A request the transport would refuse before contacting the destination is
// the author's mistake. It must not be retried, use up the tenant's allowance
// or count against the destination, whose breaker would otherwise open for
// the tenant's valid calls to the same host.
func TestSendRefusesARequestThatCannotBeSent(t *testing.T) {
	srv, hits := scriptedServer(t, reply{status: 200})
	tests := []struct {
		name       string
		request    Request
		wantReason string
	}{
		{"header name with a space", Request{URL: srv.URL, Header: http.Header{"bad header": {"x"}}}, `header name "bad header" is not valid`},
		{"empty header name", Request{URL: srv.URL, Header: http.Header{"": {"x"}}}, `header name "" is not valid`},
		{"header value with a line break", Request{URL: srv.URL, Header: http.Header{"X-Note": {"first line\nVALUE-SECRET"}}}, `the value of header "X-Note" contains a line break`},
		{"scheme the transport does not speak", Request{URL: "ftp://example.com/file"}, "must be an http or https address"},
		{"URL without a host", Request{URL: "http:///path"}, "must be an http or https address"},
		{"method that is not a token", Request{Method: "GE T", URL: srv.URL}, "check the method and URL"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// An allowance of one call: the refusals must leave it untouched.
			g := newTestGate(t, 1)
			ctx := tenantContext("t")
			tc.request.Integration = "workflow-test"
			pauses := &noSleep{}
			before := hits.Load()

			for i := 0; i < maxFailures+1; i++ {
				_, err := g.send(ctx, srv.Client(), tc.request, pauses.sleep)
				if !errors.Is(err, ErrInvalidRequest) || !strings.Contains(err.Error(), tc.wantReason) {
					t.Fatalf("call %d: err = %v, want ErrInvalidRequest mentioning %q", i+1, err, tc.wantReason)
				}
				if strings.Contains(err.Error(), "VALUE-SECRET") {
					t.Fatalf("the error quotes a header value: %s", err)
				}
			}
			if len(pauses.waits) != 0 || hits.Load() != before {
				t.Fatalf("a request that cannot be sent was retried %d times and reached the server %d times", len(pauses.waits), hits.Load()-before)
			}

			resp, err := g.send(ctx, srv.Client(), Request{Integration: "workflow-test", URL: srv.URL}, pauses.sleep)
			if err != nil || resp.StatusCode != http.StatusOK {
				t.Fatalf("a valid call after the refusals: resp=%v err=%v, want 200", resp, err)
			}
		})
	}
}

// ValidateHeader must refuse exactly what the transport refuses on its own:
// anything it lets through that the transport then rejects locally would be
// retried and held against the destination again.
func TestValidateHeaderAgreesWithTheTransport(t *testing.T) {
	srv, _ := scriptedServer(t, reply{status: 200})
	headers := []struct{ name, value string }{
		{"X-Trace", "42"},
		{"x_custom.header~1", "ok"},
		{"X-Tab", "a\tb"},
		{"X-Arabic", "مرحبا"},
		{"X-Empty", ""},
		{"bad header", "x"},
		{"", "x"},
		{"X:Colon", "x"},
		{"Naïve", "x"},
		{"X-Line", "a\nb"},
		{"X-Return", "a\rb"},
		{"X-Null", "a\x00b"},
		{"X-Delete", "a\x7fb"},
	}
	for _, header := range headers {
		req, err := http.NewRequest(http.MethodGet, srv.URL, nil)
		if err != nil {
			t.Fatalf("build request: %v", err)
		}
		req.Header[header.name] = []string{header.value}
		resp, err := srv.Client().Do(req)
		if resp != nil {
			resp.Body.Close()
		}
		transportRefuses := err != nil
		if refused := ValidateHeader(header.name, header.value) != nil; refused != transportRefuses {
			t.Errorf("header %q: %q: ValidateHeader refuses = %v, the transport refuses = %v (%v)",
				header.name, header.value, refused, transportRefuses, err)
		}
	}
}

func TestValidateHeaderQuotesTheNameSafely(t *testing.T) {
	err := ValidateHeader("Authorization: Bearer abcdefgh12345678", "")
	if err == nil || strings.Contains(err.Error(), "abcdefgh12345678") {
		t.Fatalf("err = %v, want a refusal that does not repeat the token pasted into the name", err)
	}
	// The stray space that makes the name invalid must stay visible.
	if err := ValidateHeader(" X-Trace", "1"); err == nil || !strings.Contains(err.Error(), `header name " X-Trace" is not valid`) {
		t.Fatalf("err = %v, want the name quoted as written", err)
	}
	err = ValidateHeader(strings.Repeat("ع", 5000)+" x", "1")
	if err == nil || len(err.Error()) > 200 || !strings.Contains(err.Error(), "…") {
		t.Fatalf("a long name must be cut short on a character boundary: %d bytes", len(err.Error()))
	}
}

func TestSendNeverExceedsTheContextDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if got := attemptTimeout(ctx, time.Minute); got > 50*time.Millisecond {
		t.Fatalf("attempt timeout %s outlives the 50ms context", got)
	}
	if got := attemptTimeout(context.Background(), 0); got != DefaultTimeout {
		t.Fatalf("default attempt timeout = %s, want %s", got, DefaultTimeout)
	}
	if got := attemptTimeout(context.Background(), time.Hour); got != MaxTimeout {
		t.Fatalf("attempt timeout = %s, want the %s cap", got, MaxTimeout)
	}
}

func TestStatusErrorQuotesAShortCredentialFreeExcerpt(t *testing.T) {
	huge := `{"error":"bad token xoxb-SECRET","authorization":"Bearer abc.def.ghi","detail":"` + strings.Repeat("é", 4000) + `"}`
	srv, _ := scriptedServer(t, reply{status: 401, body: huge})
	resp, err := newTestGate(t, rateLimit).send(tenantContext("t"), srv.Client(), Request{
		Integration: "workflow-test", URL: srv.URL, Secrets: []string{"xoxb-SECRET"},
	}, sleepContext)
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	message := resp.StatusError("Example API").Error()
	if !strings.HasPrefix(message, "Example API returned HTTP 401 Unauthorized: ") {
		t.Fatalf("unexpected message: %.80s", message)
	}
	if len(message) > excerptLimit+80 {
		t.Fatalf("message is %d bytes; the excerpt must stay near %d", len(message), excerptLimit)
	}
	if strings.Contains(message, "xoxb-SECRET") || strings.Contains(message, "abc.def.ghi") {
		t.Fatalf("message leaks a credential: %.200s", message)
	}
	if !strings.HasSuffix(message, "…") || !strings.Contains(message, "é") {
		t.Fatalf("a cut excerpt must end in an ellipsis on a rune boundary: %q", message[len(message)-12:])
	}
}

func TestExcerptOfAnEmptyBody(t *testing.T) {
	resp := &Response{StatusCode: 502, Status: "502 Bad Gateway"}
	if got := resp.StatusError("Kafka REST Proxy").Error(); got != "Kafka REST Proxy returned HTTP 502 Bad Gateway" {
		t.Fatalf("message = %q", got)
	}
}

func TestRetryAfter(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	tests := []struct {
		value  string
		want   time.Duration
		wantOK bool
	}{
		{"", 0, false},
		{"5", 5 * time.Second, true},
		{"0.5", 500 * time.Millisecond, true},
		{"-1", 0, false},
		{"soon", 0, false},
		{now.Add(3 * time.Second).Format(http.TimeFormat), 3 * time.Second, true},
		{now.Add(-time.Hour).Format(http.TimeFormat), 0, true},
		{"1e10", time.Duration(math.MaxInt64), true},
		{"Inf", time.Duration(math.MaxInt64), true},
		{"NaN", 0, false},
	}
	for _, tc := range tests {
		got, ok := retryAfter(tc.value, now)
		if got != tc.want || ok != tc.wantOK {
			t.Errorf("retryAfter(%q) = %s, %v; want %s, %v", tc.value, got, ok, tc.want, tc.wantOK)
		}
	}
}
