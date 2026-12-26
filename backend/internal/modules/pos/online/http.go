package online

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/http/ratelimit"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/publicpage"
)

// maxBasket is the size of a request with a full basket: every line with its
// choices and a note.
const (
	maxBasket       = 64 << 10
	orderBurstLimit = 5
)

// Mount registers the ordering page's routes, below /api/v1/public.
func (s *Service) Mount(r chi.Router) {
	visit := func(do func(*http.Request, visitRequest) (any, error)) http.HandlerFunc {
		return publicpage.Handler(pluginID, "order_visit", do)
	}
	publicpage.Looks(r, func(r chi.Router) {
		r.Get("/order-pages/{link}", s.handleShow)
		r.Post("/order-pages/{link}/quote", publicpage.HandlerUpTo(maxBasket, pluginID, "order_page_quote", func(r *http.Request, req QuoteRequest) (any, error) {
			return s.Quote(r.Context(), chi.URLParam(r, "link"), req)
		}))
		r.Post("/order-visits/view", visit(func(r *http.Request, v visitRequest) (any, error) { return s.Visit(r.Context(), v.Token) }))
	})
	// Separate buckets so cancellations cannot consume order-submission quota,
	// with a per-minute burst cap to dampen automated floods.
	publicpage.Writes(r, s.deps, "order_page", func(r chi.Router) {
		r.With(ratelimit.PublicFormRateLimitMiddleware(s.deps.Redis, "order_page_burst", orderBurstLimit, time.Minute)).
			Post("/order-pages/{link}", publicpage.HandlerUpTo(maxBasket, pluginID, "order_page_send", func(r *http.Request, req Request) (any, error) {
				return s.send(r.Context(), chi.URLParam(r, "link"), req, platformhttp.ClientIPWithTrustedProxies(r, s.deps.Config.HTTPTrustedProxyCount))
			}))
	})
	publicpage.Writes(r, s.deps, "order_page_cancel", func(r chi.Router) {
		r.Post("/order-visits/cancel", visit(func(r *http.Request, v visitRequest) (any, error) { return s.Cancel(r.Context(), v.Token) }))
	})
	// Each of these asks the payment provider, so they have their own buckets.
	publicpage.Writes(r, s.deps, "order_page_pay", func(r chi.Router) {
		r.Post("/order-visits/pay", publicpage.Handler(pluginID, "order_visit_pay", func(r *http.Request, v visitRequest) (any, error) {
			return s.Pay(r.Context(), v.Token)
		}))
	})
	publicpage.Writes(r, s.deps, "order_page_paid", func(r chi.Router) {
		r.Post("/order-visits/paid", publicpage.Handler(pluginID, "order_visit_paid", func(r *http.Request, v visitRequest) (any, error) {
			return s.Paid(r.Context(), v.Token)
		}))
	})
}

type visitRequest struct {
	Token string `json:"token"`
}

func (s *Service) handleShow(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), pluginID, "order_page")
	page, err := s.Show(r.Context(), chi.URLParam(r, "link"))
	publicpage.Respond(w, r, page, err)
}
