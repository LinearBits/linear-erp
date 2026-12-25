package systemhttp

import (
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/http/ratelimit"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/onlinepay"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/publicpage"
)

const (
	// paymentWebhooksPerMinute is per sender. A provider calls for every
	// company from the same few addresses, and repeats what it was refused.
	paymentWebhooksPerMinute = 600
	maxPaymentWebhookBody    = 1 << 20
	maxWebhookKeyLength      = 64
)

var errNoPaymentWebhook = apperr.NotFoundMsg("not found")

// MountPaymentWebhooks registers the address a company's payment provider
// calls, below /api/v1/public. The key in the address names the company and
// nothing more: every message is checked against that company's own signing
// secret, so a message signed for one company settles nothing of another.
func MountPaymentWebhooks(r chi.Router, deps pluginkit.ServiceDeps) {
	r.With(ratelimit.RateLimitMiddleware(paymentWebhooksPerMinute)).
		Post(onlinepay.WebhookPath+"/{provider}/{key}", func(w http.ResponseWriter, r *http.Request) {
			logging.SetRequestLogTarget(r.Context(), "system", "payment_webhook")
			w.Header().Set("Cache-Control", "no-store")
			key := chi.URLParam(r, "key")
			if deps.OnlinePay == nil || key == "" || len(key) > maxWebhookKeyLength {
				platformhttp.RespondError(w, r, errNoPaymentWebhook)
				return
			}
			body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxPaymentWebhookBody))
			if err != nil {
				platformhttp.RespondError(w, r, apperr.PayloadTooLarge("request body too large"))
				return
			}
			ctx, _, err := publicpage.Open(r.Context(), deps, "system", onlinepay.AccountByWebhookKeySQL, key, errNoPaymentWebhook)
			if err == nil {
				err = deps.OnlinePay.Webhook(ctx, chi.URLParam(r, "provider"), body, r.Header)
			}
			if err != nil {
				platformhttp.RespondError(w, r, err)
				return
			}
			platformhttp.RespondJSON(w, http.StatusOK, map[string]bool{"received": true})
		})
}
