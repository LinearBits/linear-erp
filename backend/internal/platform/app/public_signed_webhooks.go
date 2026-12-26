package app

import (
	"net/http"
	"slices"
	"strings"
)

// signedWebhookPathPrefixes are public endpoints called server-to-server and
// authenticated by a request signature, never by cookies. The workflow
// handlers verify HMAC (X-Hub-Signature-256 + X-Webhook-Timestamp), Slack,
// Telegram secret-token or Discord Ed25519 signatures before running anything.
var signedWebhookPathPrefixes = []string{
	"/api/v1/public/workflow/trigger/",
	"/api/v1/public/workflow/bot/",
	"/api/v1/public/workflow/email/",
	// A company's own payment provider: the handler checks the provider's
	// signature against that company's signing secret.
	"/api/v1/public/payment-webhooks/",
	stopEmailsPath,
	textRepliesPath,
}

// textRepliesPath is where Twilio posts what a customer answered to a
// company's text (X-Twilio-Signature, made with that company's auth token).
const textRepliesPath = "/api/v1/public/text-replies/"

// stopEmailsPath is where the mail program of a campaign's reader posts for
// them (List-Unsubscribe-Post). The secret in the path is the check.
const stopEmailsPath = "/api/v1/public/stop-emails/"

// signedWebhookPaths lists single public endpoints that providers call server
// to server and that authenticate every request with a signature header.
// Exact paths only, so a route added beside one later is not exempt by accident.
var signedWebhookPaths = []string{
	"/api/v1/public/billing/webhooks/stripe", // billing: Stripe-Signature
}

// isSignedWebhookRequest exempts signed webhooks from the browser Origin check:
// their senders (providers, bots, mail relays) send no Origin header, and a
// forged cross-site request still fails the handler's signature check.
func isSignedWebhookRequest(r *http.Request) bool {
	if r.Method != http.MethodPost {
		return false
	}
	for _, prefix := range signedWebhookPathPrefixes {
		if strings.HasPrefix(r.URL.Path, prefix) {
			return true
		}
	}
	// chi routes on RawPath when one is set, so only the canonical (unencoded)
	// spelling of an exact path matches the route the check is meant for.
	return r.URL.RawPath == "" && slices.Contains(signedWebhookPaths, r.URL.Path)
}
