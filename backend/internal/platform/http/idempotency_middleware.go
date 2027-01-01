package http

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/redis/go-redis/v9"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	// IdempotencyKeyHeader is the request header that opts a write into replay protection.
	IdempotencyKeyHeader = "Idempotency-Key"
	// IdempotentReplayedHeader marks a response replayed from a stored first result.
	IdempotentReplayedHeader = "Idempotent-Replayed"

	idempotencyKeyMaxLen = 255
	// idempotencyInFlightTTL outlives the longest route budget (AI/export, 120s)
	// so a crashed instance frees the key within minutes.
	idempotencyInFlightTTL = 5 * time.Minute
	idempotencyResultTTL   = 24 * time.Hour
	// Larger responses are not stored; a retry re-executes.
	idempotencyMaxStoredBody = 1 << 20

	idempotencyStatePending = "pending"
	idempotencyStateDone    = "done"
)

type idempotencyRecord struct {
	State    string            `json:"state"`
	Owner    string            `json:"owner,omitempty"`
	BodyHash string            `json:"body_hash"`
	Status   int               `json:"status,omitempty"`
	Headers  map[string]string `json:"headers,omitempty"`
	Body     []byte            `json:"body,omitempty"`
}

// replayedHeaders are the response headers a replay repeats.
var replayedHeaders = []string{"Content-Type", "Content-Disposition", "Location", "ETag"}

// IdempotencyMiddleware makes writes carrying an Idempotency-Key header safe to
// retry: the first request runs and its response (status < 500) is kept for 24h;
// a repeat with the same key and body replays it with Idempotent-Replayed: true,
// a repeat while the first is still running gets 409
// idempotency_request_in_progress, and a repeat with a different body gets 422
// idempotency_key_reused. Keys are scoped by tenant, company, user, method and
// path. Requests without the header, and safe methods, pass through unchanged.
// When the store is unavailable a keyed write is refused (503) instead of
// running unprotected, since the client asked for exactly-once.
// Records live in Redis when it is configured and in Postgres otherwise, so they
// outlive a restart either way. The in-process store serves only a router built
// without a database (tests, the OpenAPI export).
func IdempotencyMiddleware(rdb *redis.Client, db dbpkg.Pool) func(http.Handler) http.Handler {
	switch {
	case rdb != nil:
		return newIdempotencyMiddleware(redisIdempotencyStore{rdb: rdb})
	case db != nil:
		return newIdempotencyMiddleware(postgresIdempotencyStore{db: db})
	default:
		return newIdempotencyMiddleware(newMemoryIdempotencyStore())
	}
}

// SkipIdempotencyForReadOnlyFunctions bypasses idempotency for /functions/{fn}
// calls to a read-only function, so a client-sent key never stores a read's
// response. Mount it after routing (chi With) so {fn} is resolved.
func SkipIdempotencyForReadOnlyFunctions(
	isReadOnly func(fn string) bool,
	idempotency func(http.Handler) http.Handler,
) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		guarded := idempotency(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isReadOnly(chi.URLParam(r, "fn")) {
				next.ServeHTTP(w, r)
				return
			}
			guarded.ServeHTTP(w, r)
		})
	}
}

func newIdempotencyMiddleware(store idempotencyStore) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := strings.TrimSpace(r.Header.Get(IdempotencyKeyHeader))
			if key == "" || !isIdempotencyGuardedMethod(r.Method) {
				next.ServeHTTP(w, r)
				return
			}
			if !validIdempotencyKey(key) {
				RespondError(w, r, apperr.BadRequest("Idempotency-Key must be 1-255 printable ASCII characters"))
				return
			}
			body, err := readIdempotentRequestBody(r)
			if err != nil {
				RespondError(w, r, err)
				return
			}

			ctx := r.Context()
			storeKey := idempotencyStoreKey(tenant.FromContext(ctx), r.Method, r.URL.Path, r.URL.RawQuery, key)
			bodyHash := hashIdempotentBody(body)
			pending, err := json.Marshal(idempotencyRecord{State: idempotencyStatePending, Owner: newIdempotencyOwner(), BodyHash: bodyHash})
			if err != nil {
				RespondError(w, r, apperr.Internal("encode idempotency record", err))
				return
			}

			existing, claimed, err := store.claim(ctx, storeKey, pending, idempotencyInFlightTTL)
			if err != nil {
				if errors.Is(err, context.Canceled) {
					logging.InfraEvent(
						ctx, slog.LevelInfo, "http.idempotency.claim_canceled",
						logging.ErrorAttr(err),
						slog.String(logging.FieldFailureStep, "claim"),
					)
					RespondError(w, r, err)
					return
				}
				if errors.Is(err, context.DeadlineExceeded) {
					logging.InfraEvent(
						ctx, slog.LevelWarn, "http.idempotency.claim_timeout",
						logging.ErrorAttr(err),
						slog.String(logging.FieldFailureStep, "claim"),
					)
					RespondError(w, r, err)
					return
				}
				logging.InfraEvent(
					ctx, slog.LevelWarn, "http.idempotency.store_unavailable",
					logging.ErrorAttr(err),
					slog.String(logging.FieldFailureStep, "claim"),
				)
				w.Header().Set("Retry-After", "5")
				RespondError(w, r, apperr.ServiceUnavailable("idempotency store unavailable; retry the request"))
				return
			}
			if !claimed {
				respondIdempotentRepeat(w, r, existing, bodyHash)
				return
			}

			completed := false
			defer func() {
				if !completed {
					if relErr := store.release(context.WithoutCancel(ctx), storeKey, pending); relErr != nil {
						logging.InfraEvent(
							ctx, slog.LevelWarn, "http.idempotency.store_unavailable",
							logging.ErrorAttr(relErr),
							slog.String(logging.FieldFailureStep, "release"),
						)
					}
				}
			}()

			rec := &idempotencyRecorder{ResponseWriter: w}
			next.ServeHTTP(rec, r)

			status := rec.statusCode()
			if rec.overflow || !isStorableIdempotentResponse(status, rec.body.Bytes()) {
				return
			}
			headers := map[string]string{}
			for _, name := range replayedHeaders {
				if v := rec.Header().Get(name); v != "" {
					headers[name] = v
				}
			}
			done, err := json.Marshal(idempotencyRecord{
				State:    idempotencyStateDone,
				BodyHash: bodyHash,
				Status:   status,
				Headers:  headers,
				Body:     redactStoredSecrets(rec.body.Bytes()),
			})
			if err != nil {
				logging.InfraEvent(
					ctx, slog.LevelWarn, "http.idempotency.encode_done_failed",
					logging.ErrorAttr(err),
					slog.String(logging.FieldFailureStep, "encode_done"),
				)
				return
			}
			if err := store.complete(context.WithoutCancel(ctx), storeKey, pending, done, idempotencyResultTTL); err != nil {
				level := slog.LevelWarn
				if status >= 200 && status < 300 {
					level = slog.LevelError
				}
				logging.InfraEvent(
					ctx, level, "http.idempotency.store_unavailable",
					logging.ErrorAttr(err),
					slog.String(logging.FieldFailureStep, "complete"),
					slog.Int("status", status),
				)
				return
			}
			completed = true
		})
	}
}

func respondIdempotentRepeat(w http.ResponseWriter, r *http.Request, raw []byte, bodyHash string) {
	var stored idempotencyRecord
	if err := json.Unmarshal(raw, &stored); err != nil {
		logging.InfraEvent(
			r.Context(), slog.LevelWarn, "http.idempotency.corrupt_record",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureStep, "decode_repeat"),
		)
		RespondError(w, r, apperr.IdempotencyInProgress())
		return
	}
	if stored.BodyHash != bodyHash {
		RespondError(w, r, apperr.IdempotencyKeyReused())
		return
	}
	if stored.State != idempotencyStateDone {
		RespondError(w, r, apperr.IdempotencyInProgress())
		return
	}
	h := w.Header()
	for name, v := range stored.Headers {
		h.Set(name, v)
	}
	h.Set(IdempotentReplayedHeader, "true")
	w.WriteHeader(stored.Status)
	if len(stored.Body) > 0 {
		_, _ = w.Write(stored.Body)
	}
}

func isIdempotencyGuardedMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func validIdempotencyKey(key string) bool {
	if len(key) > idempotencyKeyMaxLen {
		return false
	}
	for i := 0; i < len(key); i++ {
		if key[i] < 0x21 || key[i] > 0x7e {
			return false
		}
	}
	return true
}

func readIdempotentRequestBody(r *http.Request) ([]byte, error) {
	if r.Body == nil || r.Body == http.NoBody {
		return nil, nil
	}
	body, err := DrainBody(r)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return nil, apperr.PayloadTooLarge("request body too large")
		}
		return nil, apperr.BadRequest("failed to read request body")
	}
	return body, nil
}

func idempotencyStoreKey(scope tenant.Scope, method, path, rawQuery, key string) string {
	h := sha256.New()
	parts := []string{scope.TenantID, scope.CompanyID, scope.UserID, method, path}
	if rawQuery != "" {
		parts = append(parts, rawQuery)
	}
	parts = append(parts, key)
	for _, part := range parts {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}
	return "idem:http:" + hex.EncodeToString(h.Sum(nil))
}

// hashIdempotentBody hashes a canonical form of a JSON body (sorted keys, no
// insignificant whitespace, number literals kept) so a client re-serializing the
// same payload is not treated as a different request.
func hashIdempotentBody(body []byte) string {
	canonical := body
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err == nil && !dec.More() {
		if b, mErr := json.Marshal(v); mErr == nil {
			canonical = b
		}
	}
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:])
}

func newIdempotencyOwner() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// isStorableIdempotentStatus: a completed outcome. 5xx and outcomes where the
// write did not run and a same-key retry must run it again are not stored:
// 401 (the client refreshes its token and resends the same key), 409/423
// (lock or version conflict) and the transient 408/425/429/499.
// A 403 is not kept either: nothing ran, and the caller retries the same
// write once a supervisor approves it (the retry carries the approval token,
// so its body differs and a stored 403 would turn it into a 422).
func isStorableIdempotentStatus(status int) bool {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusConflict, http.StatusLocked,
		http.StatusRequestTimeout, http.StatusTooEarly, http.StatusTooManyRequests, 499:
		return false
	}
	return status < http.StatusInternalServerError
}

// isStorableIdempotentResponse avoids caching 422 refusals that can succeed on
// a prompt retry with renewed verification or a supervisor override (e.g.
// gift_card_verification_expired, return_window_expired, or approval_action).
func isStorableIdempotentResponse(status int, body []byte) bool {
	if !isStorableIdempotentStatus(status) {
		return false
	}
	if status != http.StatusUnprocessableEntity || len(body) == 0 {
		return true
	}
	var env struct {
		Reason  string `json:"reason"`
		Details *struct {
			Reason         string `json:"reason"`
			ApprovalAction string `json:"approval_action"`
		} `json:"details"`
	}
	if json.Unmarshal(body, &env) != nil {
		return true
	}
	reason := strings.TrimSpace(env.Reason)
	if env.Details != nil {
		if r := strings.TrimSpace(env.Details.Reason); r != "" {
			reason = r
		}
		if strings.TrimSpace(env.Details.ApprovalAction) != "" {
			return false
		}
	}
	switch reason {
	case "gift_card_verification_expired", "return_window_expired":
		return false
	}
	return true
}

// idempotencyRecorder passes the response through while keeping a copy.
type idempotencyRecorder struct {
	http.ResponseWriter
	status   int
	body     bytes.Buffer
	overflow bool
}

func (rw *idempotencyRecorder) WriteHeader(code int) {
	if rw.status == 0 {
		rw.status = code
	}
	rw.ResponseWriter.WriteHeader(code)
}

func (rw *idempotencyRecorder) Write(b []byte) (int, error) {
	if rw.status == 0 {
		rw.status = http.StatusOK
	}
	if !rw.overflow {
		if rw.body.Len()+len(b) > idempotencyMaxStoredBody {
			rw.overflow = true
			rw.body = bytes.Buffer{}
		} else {
			rw.body.Write(b)
		}
	}
	return rw.ResponseWriter.Write(b)
}

func (rw *idempotencyRecorder) statusCode() int {
	if rw.status == 0 {
		return http.StatusOK
	}
	return rw.status
}

func (rw *idempotencyRecorder) Flush() {
	if f, ok := rw.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (rw *idempotencyRecorder) Unwrap() http.ResponseWriter { return rw.ResponseWriter }

// storedSecretKeys are response fields shown once (a new gift card's PIN) that
// must not sit in the replay store: a replay returns the response without them.
var storedSecretKeys = map[string]bool{"pin": true}

// redactStoredSecrets drops storedSecretKeys from a JSON response body before
// it is kept for replay. A body that is not JSON is kept as it is.
func redactStoredSecrets(body []byte) []byte {
	if !bytes.Contains(body, []byte(`"pin"`)) {
		return body
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var doc any
	if err := dec.Decode(&doc); err != nil {
		return body
	}
	if !dropSecretKeys(doc) {
		return body
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(doc); err != nil {
		return body
	}
	return bytes.TrimRight(out.Bytes(), "\n")
}

func dropSecretKeys(v any) bool {
	dropped := false
	switch t := v.(type) {
	case map[string]any:
		for k, child := range t {
			if storedSecretKeys[k] {
				delete(t, k)
				dropped = true
				continue
			}
			dropped = dropSecretKeys(child) || dropped
		}
	case []any:
		for _, child := range t {
			dropped = dropSecretKeys(child) || dropped
		}
	}
	return dropped
}
