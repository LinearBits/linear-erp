package http

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/go-chi/chi/v5"
	"github.com/redis/go-redis/v9"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type idemCall struct {
	method string
	userID string
	key    string
	body   string
}

func (c idemCall) request() *http.Request {
	method := c.method
	if method == "" {
		method = http.MethodPost
	}
	req := httptest.NewRequest(method, "/api/v1/functions/createThing", strings.NewReader(c.body))
	req.Header.Set("Content-Type", "application/json")
	if c.key != "" {
		req.Header.Set(IdempotencyKeyHeader, c.key)
	}
	user := c.userID
	if user == "" {
		user = "u1"
	}
	return req.WithContext(tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: user}))
}

func idempotencyStores(t *testing.T) map[string]func() idempotencyStore {
	return map[string]func() idempotencyStore{
		"memory": func() idempotencyStore { return newMemoryIdempotencyStore() },
		"redis": func() idempotencyStore {
			mr := miniredis.RunT(t)
			rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
			t.Cleanup(func() { _ = rdb.Close() })
			return redisIdempotencyStore{rdb: rdb}
		},
	}
}

func TestIdempotencyMiddleware(t *testing.T) {
	type step struct {
		call         idemCall
		wantStatus   int
		wantCode     string
		wantReplayed bool
		wantRuns     int32
	}
	cases := []struct {
		name          string
		handlerStatus func(run int32) int
		steps         []step
	}{
		{
			name: "first runs, repeat replays stored response",
			steps: []step{
				{call: idemCall{key: "k1", body: `{"a":1}`}, wantStatus: http.StatusCreated, wantRuns: 1},
				{call: idemCall{key: "k1", body: `{"a":1}`}, wantStatus: http.StatusCreated, wantReplayed: true, wantRuns: 1},
			},
		},
		{
			name: "re-serialized identical JSON body still replays",
			steps: []step{
				{call: idemCall{key: "k1", body: `{"a":1,"b":"x"}`}, wantStatus: http.StatusCreated, wantRuns: 1},
				{call: idemCall{key: "k1", body: "{ \"b\": \"x\",\n \"a\": 1 }"}, wantStatus: http.StatusCreated, wantReplayed: true, wantRuns: 1},
			},
		},
		{
			name: "same key with a different body is rejected",
			steps: []step{
				{call: idemCall{key: "k1", body: `{"a":1}`}, wantStatus: http.StatusCreated, wantRuns: 1},
				{call: idemCall{key: "k1", body: `{"a":2}`}, wantStatus: http.StatusUnprocessableEntity, wantCode: "idempotency_key_reused", wantRuns: 1},
			},
		},
		{
			name: "5xx is not stored so a retry re-executes",
			handlerStatus: func(run int32) int {
				return map[bool]int{true: http.StatusInternalServerError, false: http.StatusCreated}[run == 1]
			},
			steps: []step{
				{call: idemCall{key: "k1", body: `{"a":1}`}, wantStatus: http.StatusInternalServerError, wantRuns: 1},
				{call: idemCall{key: "k1", body: `{"a":1}`}, wantStatus: http.StatusCreated, wantRuns: 2},
				{call: idemCall{key: "k1", body: `{"a":1}`}, wantStatus: http.StatusCreated, wantReplayed: true, wantRuns: 2},
			},
		},
		{
			name:          "4xx outcome is stored and replayed",
			handlerStatus: func(int32) int { return http.StatusUnprocessableEntity },
			steps: []step{
				{call: idemCall{key: "k1", body: `{"a":1}`}, wantStatus: http.StatusUnprocessableEntity, wantRuns: 1},
				{call: idemCall{key: "k1", body: `{"a":1}`}, wantStatus: http.StatusUnprocessableEntity, wantReplayed: true, wantRuns: 1},
			},
		},
		{
			name: "429 is not stored",
			handlerStatus: func(run int32) int {
				return map[bool]int{true: http.StatusTooManyRequests, false: http.StatusCreated}[run == 1]
			},
			steps: []step{
				{call: idemCall{key: "k1", body: `{"a":1}`}, wantStatus: http.StatusTooManyRequests, wantRuns: 1},
				{call: idemCall{key: "k1", body: `{"a":1}`}, wantStatus: http.StatusCreated, wantRuns: 2},
			},
		},
		{
			name: "401 and 409 are not stored so a same-key retry re-executes",
			handlerStatus: func(run int32) int {
				switch run {
				case 1:
					return http.StatusUnauthorized
				case 2:
					return http.StatusConflict
				}
				return http.StatusCreated
			},
			steps: []step{
				{call: idemCall{key: "k1", body: `{"a":1}`}, wantStatus: http.StatusUnauthorized, wantRuns: 1},
				{call: idemCall{key: "k1", body: `{"a":1}`}, wantStatus: http.StatusConflict, wantRuns: 2},
				{call: idemCall{key: "k1", body: `{"a":1}`}, wantStatus: http.StatusCreated, wantRuns: 3},
				{call: idemCall{key: "k1", body: `{"a":1}`}, wantStatus: http.StatusCreated, wantReplayed: true, wantRuns: 3},
			},
		},
		{
			name: "403 is not stored so an approved retry with a new body runs",
			handlerStatus: func(run int32) int {
				return map[bool]int{true: http.StatusForbidden, false: http.StatusCreated}[run == 1]
			},
			steps: []step{
				{call: idemCall{key: "k1", body: `{"a":1}`}, wantStatus: http.StatusForbidden, wantRuns: 1},
				{call: idemCall{key: "k1", body: `{"a":1,"approval_token":"t"}`}, wantStatus: http.StatusCreated, wantRuns: 2},
				{call: idemCall{key: "k1", body: `{"a":1,"approval_token":"t"}`}, wantStatus: http.StatusCreated, wantReplayed: true, wantRuns: 2},
			},
		},
		{
			name: "no header passes through every time",
			steps: []step{
				{call: idemCall{body: `{"a":1}`}, wantStatus: http.StatusCreated, wantRuns: 1},
				{call: idemCall{body: `{"a":1}`}, wantStatus: http.StatusCreated, wantRuns: 2},
			},
		},
		{
			name: "safe methods are never guarded",
			steps: []step{
				{call: idemCall{method: http.MethodGet, key: "k1"}, wantStatus: http.StatusCreated, wantRuns: 1},
				{call: idemCall{method: http.MethodGet, key: "k1"}, wantStatus: http.StatusCreated, wantRuns: 2},
			},
		},
		{
			name: "different users with the same key do not collide",
			steps: []step{
				{call: idemCall{userID: "u1", key: "k1", body: `{"a":1}`}, wantStatus: http.StatusCreated, wantRuns: 1},
				{call: idemCall{userID: "u2", key: "k1", body: `{"a":2}`}, wantStatus: http.StatusCreated, wantRuns: 2},
				{call: idemCall{userID: "u2", key: "k1", body: `{"a":2}`}, wantStatus: http.StatusCreated, wantReplayed: true, wantRuns: 2},
			},
		},
		{
			name: "invalid key is a bad request",
			steps: []step{
				{call: idemCall{key: "has space", body: `{}`}, wantStatus: http.StatusBadRequest, wantCode: "bad_request", wantRuns: 0},
			},
		},
	}

	for storeName, newStore := range idempotencyStores(t) {
		for _, tc := range cases {
			t.Run(storeName+"/"+tc.name, func(t *testing.T) {
				var runs atomic.Int32
				handler := newIdempotencyMiddleware(newStore())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					run := runs.Add(1)
					status := http.StatusCreated
					if tc.handlerStatus != nil {
						status = tc.handlerStatus(run)
					}
					var in map[string]any
					_ = json.NewDecoder(r.Body).Decode(&in)
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(status)
					_ = json.NewEncoder(w).Encode(map[string]any{"run": run, "input": in})
				}))

				var lastExecutedBody string
				for i, st := range tc.steps {
					rr := httptest.NewRecorder()
					handler.ServeHTTP(rr, st.call.request())
					if rr.Code != st.wantStatus {
						t.Fatalf("step %d: status = %d, want %d (%s)", i, rr.Code, st.wantStatus, rr.Body.String())
					}
					if got := runs.Load(); got != st.wantRuns {
						t.Fatalf("step %d: handler runs = %d, want %d", i, got, st.wantRuns)
					}
					replayed := rr.Header().Get(IdempotentReplayedHeader) == "true"
					if replayed != st.wantReplayed {
						t.Fatalf("step %d: replayed = %v, want %v", i, replayed, st.wantReplayed)
					}
					if st.wantCode != "" {
						if code := errorCodeOf(t, rr); code != st.wantCode {
							t.Fatalf("step %d: code = %q, want %q", i, code, st.wantCode)
						}
					}
					if !st.wantReplayed {
						lastExecutedBody = rr.Body.String()
					} else {
						if rr.Body.String() != lastExecutedBody {
							t.Fatalf("step %d: replayed body %q differs from original %q", i, rr.Body.String(), lastExecutedBody)
						}
						if ct := rr.Header().Get("Content-Type"); ct != "application/json" {
							t.Fatalf("step %d: replayed content-type = %q", i, ct)
						}
					}
				}
			})
		}
	}
}

func TestIdempotencyMiddlewareInFlightRepeat(t *testing.T) {
	for storeName, newStore := range idempotencyStores(t) {
		t.Run(storeName, func(t *testing.T) {
			entered := make(chan struct{})
			release := make(chan struct{})
			var runs atomic.Int32
			handler := newIdempotencyMiddleware(newStore())(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if runs.Add(1) == 1 {
					close(entered)
					<-release
				}
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"ok":true}`))
			}))
			call := idemCall{key: "k-inflight", body: `{"a":1}`}

			first := httptest.NewRecorder()
			done := make(chan struct{})
			go func() {
				handler.ServeHTTP(first, call.request())
				close(done)
			}()
			<-entered

			repeat := httptest.NewRecorder()
			handler.ServeHTTP(repeat, call.request())
			if repeat.Code != http.StatusConflict {
				t.Fatalf("in-flight repeat status = %d, want 409 (%s)", repeat.Code, repeat.Body.String())
			}
			if code := errorCodeOf(t, repeat); code != "idempotency_request_in_progress" {
				t.Fatalf("in-flight repeat code = %q", code)
			}

			close(release)
			<-done
			after := httptest.NewRecorder()
			handler.ServeHTTP(after, call.request())
			if after.Code != http.StatusOK || after.Header().Get(IdempotentReplayedHeader) != "true" || after.Body.String() != `{"ok":true}` {
				t.Fatalf("after completion: status=%d replayed=%q body=%q", after.Code, after.Header().Get(IdempotentReplayedHeader), after.Body.String())
			}
			if runs.Load() != 1 {
				t.Fatalf("handler runs = %d, want 1", runs.Load())
			}
		})
	}
}

func TestIdempotencyMiddlewareReleasesKeyOnPanic(t *testing.T) {
	var runs atomic.Int32
	handler := newIdempotencyMiddleware(newMemoryIdempotencyStore())(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if runs.Add(1) == 1 {
			panic("boom")
		}
		w.WriteHeader(http.StatusOK)
	}))
	call := idemCall{key: "k-panic", body: `{}`}
	func() {
		defer func() { _ = recover() }()
		handler.ServeHTTP(httptest.NewRecorder(), call.request())
	}()
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, call.request())
	if rr.Code != http.StatusOK || runs.Load() != 2 {
		t.Fatalf("retry after panic: status=%d runs=%d, want 200 and 2", rr.Code, runs.Load())
	}
}

func TestIdempotencyMiddlewareSkipsOversizedResponses(t *testing.T) {
	var runs atomic.Int32
	big := strings.Repeat("x", idempotencyMaxStoredBody+1)
	handler := newIdempotencyMiddleware(newMemoryIdempotencyStore())(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		runs.Add(1)
		_, _ = fmt.Fprint(w, big)
	}))
	call := idemCall{key: "k-big", body: `{}`}
	for i := 0; i < 2; i++ {
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, call.request())
		if rr.Body.Len() != len(big) {
			t.Fatalf("call %d: body truncated to %d", i, rr.Body.Len())
		}
	}
	if runs.Load() != 2 {
		t.Fatalf("oversized response must not be stored; runs = %d", runs.Load())
	}
}

// TestIdempotencyFunctionRoute mounts the middlewares the way app/routes.go
// does (chi With after routing) and checks that read-only functions are never
// stored, writes still replay, and {fn} reaches the per-function timeout.
func TestIdempotencyFunctionRoute(t *testing.T) {
	readOnly := map[string]bool{"getThing": true}
	var runs atomic.Int32
	var budget time.Duration
	r := chi.NewRouter()
	r.Route("/api/v1/functions", func(r chi.Router) {
		r.With(
			SkipIdempotencyForReadOnlyFunctions(func(fn string) bool { return readOnly[fn] },
				newIdempotencyMiddleware(newMemoryIdempotencyStore())),
			FunctionRouteTimeout,
		).Post("/{fn}", func(w http.ResponseWriter, req *http.Request) {
			runs.Add(1)
			if deadline, ok := req.Context().Deadline(); ok {
				budget = time.Until(deadline)
			}
			_, _ = fmt.Fprint(w, `{"ok":true}`)
		})
	})
	call := func(fn string) *httptest.ResponseRecorder {
		req := idemCall{key: "same-key", body: `{}`}.request()
		req.URL.Path = "/api/v1/functions/" + fn
		rr := httptest.NewRecorder()
		r.ServeHTTP(rr, req)
		return rr
	}

	tests := []struct {
		fn           string
		wantRuns     int32
		wantReplayed bool
		wantBudget   time.Duration
	}{
		{fn: "getThing", wantRuns: 2, wantReplayed: false, wantBudget: 60 * time.Second},
		{fn: "createThing", wantRuns: 1, wantReplayed: true, wantBudget: 60 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.fn, func(t *testing.T) {
			runs.Store(0)
			first, second := call(tt.fn), call(tt.fn)
			if first.Code != http.StatusOK || second.Code != http.StatusOK {
				t.Fatalf("status = %d, %d; want 200, 200", first.Code, second.Code)
			}
			if got := runs.Load(); got != tt.wantRuns {
				t.Errorf("handler runs = %d; want %d", got, tt.wantRuns)
			}
			if got := second.Header().Get(IdempotentReplayedHeader) == "true"; got != tt.wantReplayed {
				t.Errorf("replayed = %v; want %v", got, tt.wantReplayed)
			}
			if budget > tt.wantBudget || budget < tt.wantBudget-10*time.Second {
				t.Errorf("route budget = %v; want about %v", budget, tt.wantBudget)
			}
		})
	}
}

type failingIdempotencyStore struct{}

func (failingIdempotencyStore) claim(context.Context, string, []byte, time.Duration) ([]byte, bool, error) {
	return nil, false, fmt.Errorf("store down")
}
func (failingIdempotencyStore) complete(context.Context, string, []byte, []byte, time.Duration) error {
	return fmt.Errorf("store down")
}
func (failingIdempotencyStore) release(context.Context, string, []byte) error { return nil }

func TestIdempotencyMiddlewareRefusesWritesWhenStoreIsDown(t *testing.T) {
	var ran atomic.Int32
	h := newIdempotencyMiddleware(failingIdempotencyStore{})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		ran.Add(1)
		w.WriteHeader(http.StatusCreated)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, idemCall{key: "k1", body: `{"a":1}`}.request())
	if rec.Code != http.StatusServiceUnavailable || ran.Load() != 0 {
		t.Fatalf("status=%d ran=%d, want 503 and the handler not run", rec.Code, ran.Load())
	}
}

func TestIdempotencyMiddleware_RejectsOversizedBody(t *testing.T) {
	var ran atomic.Int32
	h := newIdempotencyMiddleware(failingIdempotencyStore{})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		ran.Add(1)
		w.WriteHeader(http.StatusCreated)
	}))
	rec := httptest.NewRecorder()
	oversized := `{"a":"` + strings.Repeat("x", MaxRequestBodyBytes) + `"}`
	h.ServeHTTP(rec, idemCall{key: "k1", body: oversized}.request())
	if rec.Code != http.StatusRequestEntityTooLarge || ran.Load() != 0 {
		t.Fatalf("status=%d ran=%d, want 413 and the handler not run", rec.Code, ran.Load())
	}
}

// A one-time PIN is never kept for replay: the first response carries it, a
// replay returns the same response without it.
func TestIdempotencyMiddlewareKeepsNoPINForReplay(t *testing.T) {
	var runs atomic.Int32
	handler := newIdempotencyMiddleware(newMemoryIdempotencyStore())(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		runs.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"data":{"sale_id":"s1","gift_cards":[{"card_number":"GC1","pin":"123456","amount":25}]}}`)
	}))
	call := idemCall{key: "k-pin", body: `{}`}
	first := httptest.NewRecorder()
	handler.ServeHTTP(first, call.request())
	if !strings.Contains(first.Body.String(), `"pin":"123456"`) {
		t.Fatalf("first response lost the PIN: %s", first.Body.String())
	}
	replay := httptest.NewRecorder()
	handler.ServeHTTP(replay, call.request())
	if runs.Load() != 1 || strings.Contains(replay.Body.String(), "123456") || !strings.Contains(replay.Body.String(), `"card_number":"GC1"`) {
		t.Fatalf("runs %d, replay %s", runs.Load(), replay.Body.String())
	}
}

func TestIdempotencyMiddleware_DoesNotCacheVerificationAndReturnWindowRefusals(t *testing.T) {
	for _, reason := range []string{"gift_card_verification_expired", "return_window_expired"} {
		t.Run(reason, func(t *testing.T) {
			var runs atomic.Int32
			handler := newIdempotencyMiddleware(newMemoryIdempotencyStore())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if runs.Add(1) == 1 {
					RespondError(w, r, apperr.Validation("expired").WithDetails(map[string]any{"reason": reason}))
					return
				}
				w.WriteHeader(http.StatusOK)
				_, _ = fmt.Fprint(w, `{"ok":true}`)
			}))
			first := httptest.NewRecorder()
			handler.ServeHTTP(first, idemCall{key: "k-" + reason, body: `{"pin":"1234"}`}.request())
			if first.Code != http.StatusUnprocessableEntity {
				t.Fatalf("first status = %d, want 422", first.Code)
			}
			// A prompt retry after re-verifying (different payload) runs cleanly instead of replaying the 422 for 24h.
			retry := httptest.NewRecorder()
			handler.ServeHTTP(retry, idemCall{key: "k-" + reason, body: `{"pin":"5678"}`}.request())
			if retry.Code != http.StatusOK || retry.Header().Get(IdempotentReplayedHeader) == "true" || runs.Load() != 2 {
				t.Fatalf("retry status=%d replayed=%q runs=%d, want 200 and 2 runs", retry.Code, retry.Header().Get(IdempotentReplayedHeader), runs.Load())
			}
		})
	}
}

type failingClaimIdempotencyStore struct {
	err error
}

func (s failingClaimIdempotencyStore) claim(context.Context, string, []byte, time.Duration) ([]byte, bool, error) {
	return nil, false, s.err
}
func (s failingClaimIdempotencyStore) complete(context.Context, string, []byte, []byte, time.Duration) error {
	return nil
}
func (s failingClaimIdempotencyStore) release(context.Context, string, []byte) error {
	return nil
}

func TestIdempotencyMiddleware_ClaimCancellationReturns499(t *testing.T) {
	handler := newIdempotencyMiddleware(failingClaimIdempotencyStore{err: context.Canceled})(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}),
	)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, idemCall{key: "k-cancel", body: `{}`}.request())
	if rr.Code != 499 {
		t.Fatalf("status = %d, want 499 (%s)", rr.Code, rr.Body.String())
	}
	if rr.Header().Get("Retry-After") != "" {
		t.Fatalf("unexpected Retry-After header on canceled request: %q", rr.Header().Get("Retry-After"))
	}
}

func TestIdempotencyMiddleware_DistinctQueryStringsDoNotCollide(t *testing.T) {
	var runs atomic.Int32
	handler := newIdempotencyMiddleware(newMemoryIdempotencyStore())(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			run := runs.Add(1)
			w.WriteHeader(http.StatusOK)
			_, _ = fmt.Fprintf(w, `{"run":%d,"q":%q}`, run, r.URL.RawQuery)
		}),
	)
	reqA := idemCall{key: "k-query", body: `{}`}.request()
	reqA.URL.RawQuery = "a=1"
	reqB := idemCall{key: "k-query", body: `{}`}.request()
	reqB.URL.RawQuery = "a=2"
	rrA := httptest.NewRecorder()
	handler.ServeHTTP(rrA, reqA)
	rrB := httptest.NewRecorder()
	handler.ServeHTTP(rrB, reqB)
	if rrA.Code != http.StatusOK || rrB.Code != http.StatusOK {
		t.Fatalf("codes = %d, %d", rrA.Code, rrB.Code)
	}
	if runs.Load() != 2 || rrB.Header().Get(IdempotentReplayedHeader) == "true" {
		t.Fatalf("runs=%d replayed=%q; distinct query strings collided", runs.Load(), rrB.Header().Get(IdempotentReplayedHeader))
	}
}
