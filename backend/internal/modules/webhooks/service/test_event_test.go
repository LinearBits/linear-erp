package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/webhooks/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/resilience"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const testSendSecret = "test-send-secret-0123456789"

// testSendHook is a stored webhook at a public address; the test client
// carries its requests to a local server.
func testSendHook(url string, events ...string) map[string]any {
	evs := make([]any, 0, len(events))
	for _, e := range events {
		evs = append(evs, e)
	}
	return map[string]any{
		"id": "wh-1", "tenant_id": "t1", "company_id": "c1", "status": webhookStatusActive,
		"url": url, "events": evs, "secret": mustEncrypt(testCrypto, testSendSecret),
	}
}

func testSendService(t *testing.T, hook map[string]any, srv *httptest.Server) (*DefaultWebhookService, *stubWebhookRepo) {
	t.Helper()
	repo := &stubWebhookRepo{getByEntity: map[string]map[string]map[string]any{webhookEntity: {"wh-1": hook}}}
	svc := testDeliveryService(repo, srv)
	svc.crypto = testCrypto
	return svc, repo
}

func testSendCtx() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
}

type capturedRequest struct {
	header http.Header
	body   []byte
}

func capturingServer(t *testing.T, status int, reply string) (*httptest.Server, func() []capturedRequest) {
	t.Helper()
	var mu sync.Mutex
	var got []capturedRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		got = append(got, capturedRequest{header: r.Header.Clone(), body: body})
		mu.Unlock()
		w.WriteHeader(status)
		_, _ = io.WriteString(w, reply)
	}))
	t.Cleanup(srv.Close)
	return srv, func() []capturedRequest {
		mu.Lock()
		defer mu.Unlock()
		return append([]capturedRequest(nil), got...)
	}
}

func TestSendTestWebhook_SignedLikeARealDeliveryAndLoggedAsATest(t *testing.T) {
	srv, requests := capturingServer(t, http.StatusOK, `{"ok":true}`)
	svc, repo := testSendService(t, testSendHook("https://8.8.8.8/hook", "sale.created", "invoice.paid"), srv)

	res, err := svc.SendTestWebhook(testSendCtx(), types.SendTestWebhookRequest{WebhookID: "wh-1", Event: "invoice.paid"})
	if err != nil {
		t.Fatalf("SendTestWebhook: %v", err)
	}
	if !res.Success || res.StatusCode != 200 || res.Event != "invoice.paid" || res.ErrorKind != "" || res.Error != "" {
		t.Fatalf("result=%+v, want a delivered invoice.paid test", res)
	}
	if res.ResponseBody != `{"ok":true}` || res.ResponseTruncated {
		t.Fatalf("response excerpt=%q truncated=%v", res.ResponseBody, res.ResponseTruncated)
	}

	got := requests()
	if len(got) != 1 {
		t.Fatalf("endpoint got %d requests, want 1", len(got))
	}
	h, body := got[0].header, got[0].body
	ts := h.Get("X-Webhook-Timestamp")
	if _, err := strconv.ParseInt(ts, 10, 64); err != nil {
		t.Fatalf("timestamp header %q is not unix seconds", ts)
	}
	if want := "sha256=" + computeHMACSHA256WithTimestamp(testSendSecret, ts, body); h.Get("X-Webhook-Signature") != want {
		t.Fatalf("signature=%q, want %q (HMAC of timestamp.body with the webhook's secret)", h.Get("X-Webhook-Signature"), want)
	}
	if h.Get("X-Webhook-Event") != "invoice.paid" || h.Get("X-Webhook-Delivery") != res.LogID || h.Get("X-Webhook-Test") != "true" {
		t.Fatalf("headers=%v, want event, delivery id = log id and the test flag", h)
	}
	if h.Get("Content-Type") != "application/json" {
		t.Fatalf("content type=%q", h.Get("Content-Type"))
	}
	var sent map[string]any
	if err := json.Unmarshal(body, &sent); err != nil {
		t.Fatalf("body is not JSON: %v", err)
	}
	if sent["test"] != true || sent["event"] != "invoice.paid" || sent["company_id"] != "c1" || sent["tenant_id"] != "t1" {
		t.Fatalf("payload=%v, want a test invoice.paid for t1/c1", sent)
	}

	if repo.lastCreateEntity != webhookLogEntity {
		t.Fatalf("last write went to %q, want the delivery log", repo.lastCreateEntity)
	}
	logged := repo.lastCreated
	if logged["id"] != res.LogID || logged["is_test"] != true || logged["success"] != true || logged["attempt"] != 1 {
		t.Fatalf("log=%v, want the result's id, is_test, success and attempt 1", logged)
	}
	if _, dead := logged["dead_letter"]; dead {
		t.Fatal("a test send must never be a dead letter")
	}
	if snap, _ := logged["payload_snapshot"].(map[string]any); snap["test"] != true {
		t.Fatalf("payload snapshot=%v, want what was sent", logged["payload_snapshot"])
	}
	if repo.queueCreateCalls != 0 || repo.updateCalls != 0 {
		t.Fatal("a test send must not touch the delivery queue")
	}
}

func TestSendTestWebhook_DefaultsToTheFirstSubscribedEvent(t *testing.T) {
	srv, _ := capturingServer(t, http.StatusNoContent, "")
	svc, _ := testSendService(t, testSendHook("https://8.8.8.8/hook", "stock.low", "sale.created"), srv)
	res, err := svc.SendTestWebhook(testSendCtx(), types.SendTestWebhookRequest{WebhookID: "wh-1"})
	if err != nil || res.Event != "stock.low" || !res.Success {
		t.Fatalf("res=%+v err=%v, want a delivered stock.low", res, err)
	}
}

func TestSendTestWebhook_ServerErrorIsAnAnswerWithItsBody(t *testing.T) {
	srv, _ := capturingServer(t, http.StatusInternalServerError, strings.Repeat("x", testResponseExcerptBytes+40))
	svc, repo := testSendService(t, testSendHook("https://8.8.8.8/hook", "sale.created"), srv)

	for range breakerMaxFailures + 2 {
		res, err := svc.SendTestWebhook(testSendCtx(), types.SendTestWebhookRequest{WebhookID: "wh-1"})
		if err != nil {
			t.Fatalf("SendTestWebhook: %v", err)
		}
		if res.Success || res.StatusCode != 500 || res.ErrorKind != "" || !strings.Contains(res.Error, "HTTP 500") {
			t.Fatalf("result=%+v, want a failed answer of HTTP 500", res)
		}
		if len(res.ResponseBody) != testResponseExcerptBytes || !res.ResponseTruncated {
			t.Fatalf("excerpt is %d bytes (truncated=%v), want the first %d", len(res.ResponseBody), res.ResponseTruncated, testResponseExcerptBytes)
		}
		if repo.lastCreated["is_test"] != true || repo.lastCreated["success"] != false {
			t.Fatalf("log=%v, want a failed test", repo.lastCreated)
		}
	}
	// More failed tests than trip a breaker, and none of them counted.
	svc.breakers.mu.Lock()
	tracked := len(svc.breakers.breakers)
	svc.breakers.mu.Unlock()
	if tracked != 0 {
		t.Fatalf("test sends registered %d circuit breakers; they must not count as endpoint failures", tracked)
	}
}

func TestSendTestWebhook_Timeout(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(func() { close(release); srv.Close() })
	svc, repo := testSendService(t, testSendHook("https://8.8.8.8/hook", "sale.created"), srv)
	svc.client.Timeout = 150 * time.Millisecond

	res, err := svc.SendTestWebhook(testSendCtx(), types.SendTestWebhookRequest{WebhookID: "wh-1"})
	if err != nil {
		t.Fatalf("SendTestWebhook: %v", err)
	}
	if res.Success || res.ErrorKind != failureTimeout || !strings.Contains(res.Error, "did not answer within") {
		t.Fatalf("result=%+v, want a timeout", res)
	}
	if repo.lastCreated["is_test"] != true || repo.lastCreated["error_message"] != res.Error {
		t.Fatalf("log=%v, want the timeout recorded as a test", repo.lastCreated)
	}
}

func TestSendTestWebhook_TLSAndRefusedConnections(t *testing.T) {
	tlsSrv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(tlsSrv.Close)
	svc, _ := testSendService(t, testSendHook("https://8.8.8.8/hook", "sale.created"), tlsSrv)
	res, err := svc.SendTestWebhook(testSendCtx(), types.SendTestWebhookRequest{WebhookID: "wh-1"})
	if err != nil || res.ErrorKind != failureTLS || !strings.Contains(res.Error, "not signed by a trusted authority") {
		t.Fatalf("res=%+v err=%v, want an untrusted-certificate TLS failure", res, err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closed := &httptest.Server{URL: "http://" + ln.Addr().String()}
	_ = ln.Close()
	svc, _ = testSendService(t, testSendHook("http://8.8.8.8/hook", "sale.created"), closed)
	res, err = svc.SendTestWebhook(testSendCtx(), types.SendTestWebhookRequest{WebhookID: "wh-1"})
	if err != nil || res.ErrorKind != failureRefused || !strings.Contains(res.Error, "refused the connection") {
		t.Fatalf("res=%+v err=%v, want a refused connection", res, err)
	}
}

// The test send goes through the same address policy and SSRF-safe client
// as a real delivery: a private address gets no request at all.
func TestSendTestWebhook_RefusesPrivateAddresses(t *testing.T) {
	srv, requests := capturingServer(t, http.StatusOK, "")
	svc, repo := testSendService(t, testSendHook(srv.URL+"/hook", "sale.created"), srv)
	svc.client = SafeHTTPClient(deliveryTimeout)

	res, err := svc.SendTestWebhook(testSendCtx(), types.SendTestWebhookRequest{WebhookID: "wh-1"})
	if err != nil {
		t.Fatalf("SendTestWebhook: %v", err)
	}
	if res.Success || res.ErrorKind != failureBlocked || !strings.Contains(res.Error, "private network") {
		t.Fatalf("result=%+v, want a refused private address", res)
	}
	if n := len(requests()); n != 0 {
		t.Fatalf("a private endpoint got %d requests", n)
	}
	if repo.lastCreated["is_test"] != true || repo.lastCreated["status_code"] != 0 {
		t.Fatalf("log=%v, want the refusal recorded as a test", repo.lastCreated)
	}
}

func TestSendTestWebhook_RateLimitedPerWebhook(t *testing.T) {
	srv, requests := capturingServer(t, http.StatusOK, "")
	svc, _ := testSendService(t, testSendHook("https://8.8.8.8/hook", "sale.created"), srv)
	limiter := resilience.NewInMemoryRateLimiter()
	t.Cleanup(limiter.Stop)
	svc.testSends = limiter

	for i := range testSendsPerWindow {
		if _, err := svc.SendTestWebhook(testSendCtx(), types.SendTestWebhookRequest{WebhookID: "wh-1"}); err != nil {
			t.Fatalf("test %d: %v", i+1, err)
		}
	}
	_, err := svc.SendTestWebhook(testSendCtx(), types.SendTestWebhookRequest{WebhookID: "wh-1"})
	if apperr.ToCode(err) != apperr.CodeRateLimited {
		t.Fatalf("err=%v, want rate limited after %d tests", err, testSendsPerWindow)
	}
	if n := len(requests()); n != testSendsPerWindow {
		t.Fatalf("endpoint got %d requests, want %d", n, testSendsPerWindow)
	}
}

func TestSendTestWebhook_Refusals(t *testing.T) {
	srv, requests := capturingServer(t, http.StatusOK, "")
	other := testSendHook("https://8.8.8.8/hook", "sale.created")
	other["tenant_id"] = "t2"
	for _, tc := range []struct {
		name string
		hook map[string]any
		req  types.SendTestWebhookRequest
		want apperr.Code
	}{
		{"no webhook id", testSendHook("https://8.8.8.8/hook", "sale.created"), types.SendTestWebhookRequest{}, apperr.CodeValidation},
		{"unknown webhook", testSendHook("https://8.8.8.8/hook", "sale.created"), types.SendTestWebhookRequest{WebhookID: "wh-404"}, apperr.CodeNotFound},
		{"another workspace's webhook", other, types.SendTestWebhookRequest{WebhookID: "wh-1"}, apperr.CodeForbidden},
		{"an event it does not send", testSendHook("https://8.8.8.8/hook", "sale.created"), types.SendTestWebhookRequest{WebhookID: "wh-1", Event: "invoice.paid"}, apperr.CodeValidation},
		{"a malformed event on a wildcard webhook", testSendHook("https://8.8.8.8/hook", "*"), types.SendTestWebhookRequest{WebhookID: "wh-1", Event: "Not An Event"}, apperr.CodeValidation},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := testSendService(t, tc.hook, srv)
			_, err := svc.SendTestWebhook(testSendCtx(), tc.req)
			if got := apperr.ToCode(err); got != tc.want {
				t.Fatalf("code=%q err=%v, want %q", got, err, tc.want)
			}
		})
	}
	if n := len(requests()); n != 0 {
		t.Fatalf("refused tests reached the endpoint %d times", n)
	}
}

func TestTestEventFor(t *testing.T) {
	for _, tc := range []struct {
		subscribed []string
		requested  string
		want       string
	}{
		{[]string{"sale.created", "invoice.paid"}, "", "sale.created"},
		{[]string{"*", "invoice.paid"}, "", "invoice.paid"},
		{[]string{"*"}, "", wildcardTestEvent},
		{[]string{"*"}, "payroll_run.paid", "payroll_run.paid"},
		{[]string{"sale.created"}, " sale.created ", "sale.created"},
	} {
		got, err := testEventFor(tc.subscribed, tc.requested)
		if err != nil || got != tc.want {
			t.Errorf("testEventFor(%v, %q) = %q, %v; want %q", tc.subscribed, tc.requested, got, err, tc.want)
		}
	}
	if _, err := testEventFor([]string{"*"}, "*"); err == nil {
		t.Error("the wildcard itself is not an event to send")
	}
}

func TestResponseExcerptDropsACutCharacter(t *testing.T) {
	body := []byte("ok é")
	got, truncated := responseExcerpt(body[:len(body)-1], true)
	if got != "ok" || !truncated {
		t.Fatalf("excerpt=%q truncated=%v", got, truncated)
	}
}

func TestClassifyDeliveryError_RejectedAddress(t *testing.T) {
	if kind, _ := classifyDeliveryError(&rejectedURLError{err: errPrivateAddress}); kind != failureBlocked {
		t.Errorf("private address kind=%q", kind)
	}
	if kind, text := classifyDeliveryError(&rejectedURLError{err: errors.New("the address must start with https:// or http://")}); kind != failureAddress || !strings.Contains(text, "cannot be used") {
		t.Errorf("bad address kind=%q text=%q", kind, text)
	}
	dns := &net.DNSError{Err: "no such host", Name: "x.invalid", IsNotFound: true}
	if kind, _ := classifyDeliveryError(&rejectedURLError{err: errors.Join(errors.New("lookup"), dns)}); kind != failureDNS {
		t.Errorf("dns kind=%q", kind)
	}
}

func TestGetWebhookLogs_TestSendsAreTheirOwnOutcome(t *testing.T) {
	repo := &stubWebhookRepo{getByEntity: map[string]map[string]map[string]any{
		webhookEntity: {"wh-1": {"id": "wh-1", "tenant_id": "t1", "company_id": "c1"}},
	}}
	svc := newStubbedService(repo, webhookTestDeps(repo, events.NewBus()))
	for outcome, want := range map[string]bool{"delivered": false, "failed": false, "test": true} {
		if _, err := svc.GetWebhookLogs(testSendCtx(), types.GetWebhookLogsRequest{WebhookID: "wh-1", Outcome: outcome}); err != nil {
			t.Fatalf("%s: %v", outcome, err)
		}
		if got, ok := repo.lastListFilters["is_test"]; !ok || got != want {
			t.Errorf("outcome %q filters is_test=%v (set=%v), want %v", outcome, got, ok, want)
		}
	}
}
