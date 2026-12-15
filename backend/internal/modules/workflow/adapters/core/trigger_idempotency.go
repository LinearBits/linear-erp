package core

import (
	"fmt"
	"maps"
	"net/http"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

const (
	// idempotencyKeyHeader is the request header a webhook caller sends so a
	// retried delivery does not start a second run.
	idempotencyKeyHeader = "Idempotency-Key"
	// maxIdempotencyKeyLength bounds a caller-supplied key.
	maxIdempotencyKeyLength = 255
)

// webhookIdempotencyKey returns the run key of a signed HTTP webhook call.
//
// A caller that sends an Idempotency-Key header names the delivery itself: a
// retry of it (signed again, with a new timestamp) is answered from the run
// the first attempt started. Without the header the key is the request's own
// signature: the very same signed request arriving twice (a sender's blind
// resend, or a captured request replayed inside the timestamp tolerance)
// starts one run, not two. Two deliveries that are meant to be different
// differ in their body or their timestamp, and so in their signature.
//
// Either way the key is scoped to the workflow: two webhooks of one company
// may be given the same key by unrelated senders, and a caller of one webhook
// must not be able to occupy the keys of another start path.
func webhookIdempotencyKey(header http.Header, workflowID string) (string, error) {
	key := strings.TrimSpace(header.Get(idempotencyKeyHeader))
	if key == "" {
		signature := strings.TrimSpace(header.Get("X-Hub-Signature-256"))
		if signature == "" {
			return "", nil
		}
		return "webhook:" + workflowID + ":sig:" + strings.TrimSpace(header.Get("X-Webhook-Timestamp")) + ":" + signature, nil
	}
	if len(key) > maxIdempotencyKeyLength {
		return "", apperr.BadRequest(fmt.Sprintf("%s must not exceed %d characters", idempotencyKeyHeader, maxIdempotencyKeyLength))
	}
	return "webhook:" + workflowID + ":key:" + key, nil
}

// manualIdempotencyKey returns the run key of a start through the execute
// API: the caller's Idempotency-Key header, else the _idempotency_key run
// parameter, scoped to the workflow and to this start path. Unscoped, the
// same key on two workflows of a company would collide, and a signed-in user
// could occupy the key of a webhook delivery or of an ERP event.
func manualIdempotencyKey(header http.Header, params map[string]any, workflowID string) (string, error) {
	key := strings.TrimSpace(header.Get(idempotencyKeyHeader))
	if key == "" {
		key, _ = params[wftypes.IdempotencyParam].(string)
		key = strings.TrimSpace(key)
	}
	if key == "" {
		return "", nil
	}
	if len(key) > maxIdempotencyKeyLength {
		return "", apperr.BadRequest(fmt.Sprintf("%s must not exceed %d characters", idempotencyKeyHeader, maxIdempotencyKeyLength))
	}
	return "manual:" + workflowID + ":" + key, nil
}

// withIdempotencyKey returns env with the run's idempotency key set. The
// parameters are copied: the env a trigger starts from is shared.
func withIdempotencyKey(env nodes.Env, key string) nodes.Env {
	if key == "" {
		return env
	}
	params := make(map[string]any, len(env.Parameters)+1)
	maps.Copy(params, env.Parameters)
	params[wftypes.IdempotencyParam] = key
	env.Parameters = params
	return env
}
