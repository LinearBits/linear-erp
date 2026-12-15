package fetch

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"golang.org/x/text/encoding/charmap"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// run executes the node against a local test server: the injected client can
// reach it, and ALLOW_PRIVATE_IPS lets the loopback URL pass validation.
func run(t *testing.T, client *http.Client, in map[string]any) nodes.NodeResult {
	t.Helper()
	t.Setenv("ALLOW_PRIVATE_IPS", "true")
	return runWith(t, nodes.Env{HTTP: client}, in)
}

func runWith(t *testing.T, env nodes.Env, in map[string]any) nodes.NodeResult {
	t.Helper()
	// A tenant per test keeps one test's failures out of another's breaker.
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: t.Name()})
	res, err := FetchNode{}.Execute(nodes.NodeContext{Ctx: ctx, Env: env, Inputs: in})
	if err != nil {
		t.Fatalf("go error: %v", err)
	}
	return res
}

func serve(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return srv
}

func TestFetchJSON(t *testing.T) {
	srv := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"hello":"world"}`))
	})

	res := run(t, srv.Client(), map[string]any{"url": srv.URL})
	if res.Error != "" {
		t.Fatalf("err: %s", res.Error)
	}
	body, ok := res.Outputs["body"].(map[string]any)
	if !ok || body["hello"] != "world" {
		t.Fatalf("expected JSON body: %v", res.Outputs["body"])
	}
	if res.Outputs["status"] != float64(200) || res.Outputs["ok"] != true || res.Outputs["bodyEncoding"] != "json" {
		t.Fatalf("outputs = %v", res.Outputs)
	}
	if res.Outputs["truncated"] != false || res.Outputs["error"] != "" {
		t.Fatalf("a clean response must not be flagged: %v", res.Outputs)
	}
	if problem := nodes.JSONShapeProblem(res.Outputs); problem != "" {
		t.Fatalf("outputs are not plain JSON values: %s", problem)
	}
}

func TestFetchTextBody(t *testing.T) {
	srv := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("hello text"))
	})

	res := run(t, srv.Client(), map[string]any{"url": srv.URL})
	if res.Outputs["body"] != "hello text" || res.Outputs["bodyEncoding"] != "text" {
		t.Fatalf("outputs = %v", res.Outputs)
	}
}

func TestFetchDecodesTheDeclaredCharset(t *testing.T) {
	arabic, err := charmap.Windows1256.NewEncoder().String("مرحبا")
	if err != nil {
		t.Fatalf("encode fixture: %v", err)
	}
	srv := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=windows-1256")
		_, _ = w.Write([]byte(arabic))
	})

	res := run(t, srv.Client(), map[string]any{"url": srv.URL})
	if res.Outputs["body"] != "مرحبا" {
		t.Fatalf("body = %q, want the UTF-8 text", res.Outputs["body"])
	}
}

func TestFetchBinaryBodyIsBase64(t *testing.T) {
	png := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0xff, 0x00}
	srv := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(png)
	})

	res := run(t, srv.Client(), map[string]any{"url": srv.URL})
	if res.Outputs["bodyEncoding"] != "base64" || res.Outputs["body"] != base64.StdEncoding.EncodeToString(png) {
		t.Fatalf("binary content must be base64: %v", res.Outputs)
	}
}

func TestFetchFlagsATruncatedBody(t *testing.T) {
	srv := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":"`))
		_, _ = io.Copy(w, io.LimitReader(zeroes{}, nodes.MaxHTTPResponseBytes))
		_, _ = w.Write([]byte(`"}`))
	})

	res := run(t, srv.Client(), map[string]any{"url": srv.URL})
	if res.Error != "" {
		t.Fatalf("err: %s", res.Error)
	}
	if res.Outputs["truncated"] != true {
		t.Fatal("a body over the cap must set truncated")
	}
	body, _ := res.Outputs["body"].(string)
	if len(body) != nodes.MaxHTTPResponseBytes || res.Outputs["bodyEncoding"] != "text" {
		t.Fatalf("cut JSON is returned as %d bytes of %v, want the capped text", len(body), res.Outputs["bodyEncoding"])
	}
}

type zeroes struct{}

func (zeroes) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = '0'
	}
	return len(p), nil
}

func TestFetchSendsBodyQueryAndHeaders(t *testing.T) {
	var gotBody, gotQuery, gotContentType, gotCustom, gotMethod string
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		gotBody, gotQuery, gotMethod = string(raw), r.URL.RawQuery, r.Method
		gotContentType, gotCustom = r.Header.Get("Content-Type"), r.Header.Get("X-Trace")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	})

	res := run(t, srv.Client(), map[string]any{
		"url":     srv.URL + "/items?page=1",
		"method":  "post",
		"body":    map[string]any{"name": "R&D <team>"},
		"query":   `{"q":"a b&c","tag":["x","y"],"limit":1000000}`,
		"headers": map[string]any{"X-Trace": 42},
	})
	if res.Error != "" {
		t.Fatalf("err: %s", res.Error)
	}
	if gotMethod != http.MethodPost || gotBody != `{"name":"R&D <team>"}` || gotContentType != "application/json" || gotCustom != "42" {
		t.Fatalf("request = %s body=%s content-type=%s x-trace=%s", gotMethod, gotBody, gotContentType, gotCustom)
	}
	if gotQuery != "limit=1000000&page=1&q=a+b%26c&tag=x&tag=y" {
		t.Fatalf("query = %q", gotQuery)
	}
}

func TestFetchRejectsBadInputs(t *testing.T) {
	t.Setenv("ALLOW_PRIVATE_IPS", "")
	tests := []struct {
		name    string
		in      map[string]any
		wantErr string
	}{
		{"missing url", map[string]any{}, "'url' is a required input"},
		{"unsupported method", map[string]any{"url": "https://93.184.216.34/", "method": "TRACE"}, `unsupported method "TRACE"`},
		{"non-http scheme", map[string]any{"url": "file:///etc/passwd"}, "invalid URL scheme"},
		{"loopback address", map[string]any{"url": "http://127.0.0.1:8080/admin"}, "private, loopback or internal"},
		{"cloud metadata address", map[string]any{"url": "http://169.254.169.254/latest/meta-data/"}, "private, loopback or internal"},
		{"name resolving to loopback", map[string]any{"url": "http://localhost:0/nonexistent"}, "private, loopback or internal"},
		{"unknown auth preset", map[string]any{"url": "https://93.184.216.34/", "auth": "digest"}, `unknown auth "digest"`},
		{"auth without credential", map[string]any{"url": "https://93.184.216.34/", "auth": "bearer"}, `no "token" field`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res := runWith(t, nodes.Env{}, tc.in)
			if !strings.Contains(res.Error, tc.wantErr) {
				t.Fatalf("error = %q, want it to contain %q", res.Error, tc.wantErr)
			}
		})
	}
}

// A header the transport cannot send is an input error. It used to be retried
// as a network failure and counted against the destination, so two such runs
// opened the breaker and the tenant's valid calls to the same host were
// refused for a minute.
// Query parameters and headers given as text that is not a JSON object (a
// value with a quote in it broke the JSON) must fail the step before anything
// is sent: without its query the call would ask for everything.
func TestFetchRefusesQueryAndHeadersThatAreNotObjects(t *testing.T) {
	t.Setenv("ALLOW_PRIVATE_IPS", "true")
	var hits atomic.Int64
	srv := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte("ok"))
	})
	for input, want := range map[string]string{"query": "query must be a JSON object", "headers": "headers must be a JSON object"} {
		for _, value := range []any{`{"customer": "Dan "The Man" Smith"}`, []any{"a"}} {
			res, err := FetchNode{}.Execute(nodes.NodeContext{Ctx: context.Background(), Env: nodes.Env{HTTP: srv.Client()}, Inputs: map[string]any{"url": srv.URL, input: value}})
			if err != nil || res.Error != want {
				t.Errorf("%s = %#v: error %q (err %v), want %q", input, value, res.Error, err, want)
			}
		}
	}
	if hits.Load() != 0 {
		t.Fatalf("%d requests were sent although their inputs were refused", hits.Load())
	}
}

func TestFetchRejectsHeadersThatCannotBeSent(t *testing.T) {
	t.Setenv("ALLOW_PRIVATE_IPS", "true")
	var hits atomic.Int64
	srv := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte("ok"))
	})
	secrets := map[string]string{"apiKey": "key-789", "token": "tok\nen-SECRET"}

	tests := []struct {
		name    string
		in      map[string]any
		wantErr string
	}{
		{"name with a space", map[string]any{"headers": map[string]any{"bad header": "x"}}, `invalid request header: header name "bad header" is not valid`},
		{"multi-line text templated into a value", map[string]any{"headers": map[string]any{"X-Note": "first line\nsecond line"}}, `invalid request header: the value of header "X-Note" contains a line break`},
		{"apiKeyHeader that is not a header name", map[string]any{"auth": "apiKey", "apiKeyHeader": "X Service Key"}, `header name "X Service Key" is not valid`},
		{"credential with a line break", map[string]any{"auth": "bearer"}, `the value of header "Authorization" contains a line break`},
	}
	// Every case runs for the same tenant against the same host, more often
	// than the breaker tolerates failures.
	for _, tc := range tests {
		tc.in["url"] = srv.URL
		for _, failOnError := range []bool{true, false, true} {
			tc.in["failOnError"] = failOnError
			res := runWith(t, nodes.Env{HTTP: srv.Client(), Secrets: secrets}, tc.in)
			if !strings.Contains(res.Error, tc.wantErr) {
				t.Fatalf("%s (failOnError=%v): error = %q, want it to contain %q", tc.name, failOnError, res.Error, tc.wantErr)
			}
			if strings.Contains(res.Error, "SECRET") || strings.Contains(res.Error, "second line") {
				t.Fatalf("%s: the error quotes the header value: %q", tc.name, res.Error)
			}
		}
	}
	if hits.Load() != 0 {
		t.Fatalf("%d requests with invalid headers reached the server", hits.Load())
	}

	res := runWith(t, nodes.Env{HTTP: srv.Client()}, map[string]any{"url": srv.URL, "headers": map[string]any{"X-Trace": "1"}})
	if res.Error != "" || res.Outputs["body"] != "ok" {
		t.Fatalf("a valid fetch after the rejected ones: error=%q outputs=%v", res.Error, res.Outputs)
	}
}

// A request that never got an answer must fail the node, not complete it with
// a hidden error output.
func TestFetchFailsTheNodeWhenTheRequestFails(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	target, client := srv.URL, srv.Client()
	srv.Close()

	res := run(t, client, map[string]any{"url": target + "/v1?api_key=SECRET", "retries": 0})
	if res.Error == "" {
		t.Fatalf("a refused connection must fail the node; outputs = %v", res.Outputs)
	}
	if strings.Contains(res.Error, "SECRET") {
		t.Fatalf("the error repeats the query string: %s", res.Error)
	}
}

func TestFetchFailsTheNodeOnAnErrorStatus(t *testing.T) {
	srv := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"no such order"}`))
	})

	res := run(t, srv.Client(), map[string]any{"url": srv.URL})
	if !strings.Contains(res.Error, "returned HTTP 404 Not Found") || !strings.Contains(res.Error, "no such order") {
		t.Fatalf("error = %q, want the status and the upstream message", res.Error)
	}
}

func TestFetchContinuesOnErrorWhenAsked(t *testing.T) {
	t.Run("error status", func(t *testing.T) {
		srv := serve(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(`{"field":"email"}`))
		})
		res := run(t, srv.Client(), map[string]any{"url": srv.URL, "failOnError": "false"})
		if res.Error != "" {
			t.Fatalf("failOnError=false must not fail the node: %s", res.Error)
		}
		body, _ := res.Outputs["body"].(map[string]any)
		if res.Outputs["status"] != float64(422) || res.Outputs["ok"] != false || body["field"] != "email" {
			t.Fatalf("outputs = %v", res.Outputs)
		}
		if message, _ := res.Outputs["error"].(string); !strings.Contains(message, "422") {
			t.Fatalf("error output = %q", message)
		}
	})

	t.Run("no response", func(t *testing.T) {
		srv := httptest.NewServer(http.NotFoundHandler())
		target, client := srv.URL, srv.Client()
		srv.Close()
		res := run(t, client, map[string]any{"url": target, "failOnError": false, "retries": 0})
		if res.Error != "" {
			t.Fatalf("failOnError=false must not fail the node: %s", res.Error)
		}
		if res.Outputs["status"] != float64(0) || res.Outputs["ok"] != false || res.Outputs["error"] == "" {
			t.Fatalf("outputs = %v", res.Outputs)
		}
		if problem := nodes.JSONShapeProblem(res.Outputs); problem != "" {
			t.Fatalf("outputs are not plain JSON values: %s", problem)
		}
	})
}

func TestFetchRetriesIdempotentRequests(t *testing.T) {
	var hits atomic.Int64
	srv := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		if hits.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ok"))
	})

	res := run(t, srv.Client(), map[string]any{"url": srv.URL})
	if res.Error != "" || hits.Load() != 2 {
		t.Fatalf("GET: error=%q hits=%d, want one retry then success", res.Error, hits.Load())
	}

	hits.Store(0)
	res = run(t, srv.Client(), map[string]any{"url": srv.URL, "method": "POST", "body": "x"})
	if res.Error == "" || hits.Load() != 1 {
		t.Fatalf("POST: error=%q hits=%d, want a single attempt and a failed node", res.Error, hits.Load())
	}
}

func TestFetchAuthPresets(t *testing.T) {
	var gotAuth, gotKey string
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotKey = r.Header.Get("Authorization"), r.Header.Get("X-Service-Key")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte("rejected credential " + gotAuth + gotKey))
	})
	t.Setenv("ALLOW_PRIVATE_IPS", "true")
	secrets := map[string]string{"token": "tok-123", "username": "ada", "password": "s3cret", "apiKey": "key-789"}

	tests := []struct {
		name     string
		in       map[string]any
		wantAuth string
		wantKey  string
		secret   string
	}{
		{"bearer", map[string]any{"auth": "bearer"}, "Bearer tok-123", "", "tok-123"},
		{"basic", map[string]any{"auth": "Basic"}, "Basic " + base64.StdEncoding.EncodeToString([]byte("ada:s3cret")), "", "YWRhOnMzY3JldA=="},
		{"api key", map[string]any{"auth": "apiKey", "apiKeyHeader": "X-Service-Key"}, "", "key-789", "key-789"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.in["url"] = srv.URL
			res := runWith(t, nodes.Env{HTTP: srv.Client(), Secrets: secrets}, tc.in)
			if gotAuth != tc.wantAuth || gotKey != tc.wantKey {
				t.Fatalf("Authorization=%q key=%q, want %q and %q", gotAuth, gotKey, tc.wantAuth, tc.wantKey)
			}
			if res.Error == "" || strings.Contains(res.Error, tc.secret) {
				t.Fatalf("error = %q, want a failure that does not repeat the credential", res.Error)
			}
		})
	}
}

func TestRegistered(t *testing.T) {
	if _, ok := nodes.Default.Create("fetch"); !ok {
		t.Fatal("fetch node not registered")
	}
	if problems := fetchType.Lint(); len(problems) > 0 {
		t.Fatalf("fetch metadata: %v", problems)
	}
}
