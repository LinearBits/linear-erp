package openapicontract

import (
	"net/http"
	"strings"
)

// AllowsNonJSONResponse reports whether a non-JSON response body is an
// expected shape for op (infra probes, Prometheus metrics, WebSocket
// handshake rejections, live event streams, the image and the page a mail
// program or a reader of a campaign email is answered with) rather than a
// contract regression.
func AllowsNonJSONResponse(op Operation) bool {
	return isInfraPath(op.PathTemplate) || isWebSocketPath(op.PathTemplate) ||
		strings.HasSuffix(op.PathTemplate, "/events/stream") || isCampaignMailPath(op.PathTemplate)
}

// isCampaignMailPath matches the open image and the link redirect of a campaign email.
func isCampaignMailPath(pathTemplate string) bool {
	return strings.Contains(strings.ToLower(pathTemplate), "/public/campaign-mail/")
}

// RequiresEmptyMutationProbeBody reports whether op is a high-blast-radius
// mutation that must be probed with an empty JSON object so handlers fail
// closed on missing required fields instead of executing irreversible work
// with synthesized placeholder IDs.
func RequiresEmptyMutationProbeBody(op Operation) bool {
	return op.Kind == KindFunction && MutationProbeFunctions[op.FunctionName]
}

// ProbeRequestBody returns the JSON body the runner should send for op, or nil
// when the method does not carry a body.
func ProbeRequestBody(op Operation) []byte {
	switch {
	case op.Method != http.MethodPost && op.Method != http.MethodPatch && op.Method != http.MethodPut:
		return nil
	case isBillingWebhookPath(op.PathTemplate):
		return []byte(BillingWebhookProbeBody)
	case op.PathTemplate == "/api/v1/public/pos/sessions/clock":
		return []byte(`{"action":"in"}`)
	case op.PathTemplate == savedTemplatesPath:
		return []byte(`{"surface_key":"customers","title":"Contract probe","visibility":"private","payload":{"name":"Sample customer"}}`)
	case op.PathTemplate == workflowPath:
		return []byte(`{"name":"Contract probe","trigger":"manual","kind":"workflow","runtime":"worker","nodes":[{"id":"start","type":"receive-scheduled-trigger","name":"Start","position":{"x":0,"y":0},"inputs":[{"name":"scheduleExpression","value":"manual-execution"}],"data":{"_studioKind":"trigger"}}],"edges":[]}`)
	case op.Kind == KindFunction && op.FunctionName == "deleteUser":
		// An empty deleteUser payload intentionally defaults to the current actor.
		// Target the guaranteed-missing probe UUID so the sweep cannot delete its
		// own authenticated identity.
		return []byte(`{"user_id":"` + fallbackPlaceholderID + `"}`)
	case RequiresEmptyMutationProbeBody(op):
		return []byte("{}")
	default:
		return nil
	}
}

// isGenericReadOnlyCreate identifies generic collection creates that must be
// rejected because writes are owned by a domain service.
func isGenericReadOnlyCreate(op Operation) bool {
	return isEntityCollectionCreate(op) && (op.ReadOnlyEntity || strings.EqualFold(op.EntityName, "tenant"))
}

func isEntityCollectionCreate(op Operation) bool {
	path := strings.TrimSuffix(op.PathTemplate, "/")
	return op.Kind == KindEntity && op.Method == http.MethodPost && strings.HasSuffix(path, "/entities/"+op.EntityName)
}

func isGenericTenantCreate(op Operation) bool {
	return strings.EqualFold(op.EntityName, "tenant") && isGenericReadOnlyCreate(op)
}

// ExtraRequestHeaders returns per-operation HTTP headers the transport should
// attach before dispatch (e.g. a minimal WebSocket upgrade probe).
func ExtraRequestHeaders(op Operation) map[string]string {
	if isWebSocketPath(op.PathTemplate) {
		return map[string]string{
			"Connection":            "Upgrade",
			"Upgrade":               "websocket",
			"Sec-WebSocket-Version": "13",
			"Sec-WebSocket-Key":     "dGhlIHNhbXBsZSBub25jZQ==",
		}
	}
	if isBillingWebhookPath(op.PathTemplate) {
		return map[string]string{
			"Stripe-Signature": "t=0,v1=openapi_contract_invalid_signature",
		}
	}
	return nil
}

// isWebSocketPath matches WebSocket upgrade routes in template or resolved form.
func isWebSocketPath(pathTemplate string) bool {
	lower := strings.ToLower(pathTemplate)
	return strings.HasSuffix(lower, "/ws") || strings.Contains(lower, "/ws/")
}

// isBillingWebhookPath matches Stripe billing webhook routes.
func isBillingWebhookPath(pathTemplate string) bool {
	lower := strings.ToLower(pathTemplate)
	return strings.Contains(lower, "/billing/webhooks/stripe")
}

// InvalidatesBearerToken reports whether exercising op will revoke the sweep
// bearer token and poison subsequent operations unless the runner refreshes
// credentials.
func InvalidatesBearerToken(op Operation) bool {
	if op.Method != http.MethodPost {
		return false
	}
	lower := strings.ToLower(op.PathTemplate)
	return strings.Contains(lower, "/auth/admin/jwt/rotate") ||
		strings.HasSuffix(lower, "/auth/logout")
}

// BillingWebhookProbeBody is a minimal Stripe event payload used by the contract
// harness to exercise webhook routes without a valid signature.
const BillingWebhookProbeBody = `{"id":"evt_openapi_contract_probe","type":"customer.created","data":{"object":{"id":"cus_probe"}}}`
